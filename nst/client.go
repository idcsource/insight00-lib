// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/idcsource/insight00-lib/iendecode"
)

var (
	// ErrTooManyConnect 连接数已达上限
	ErrTooManyConnect = errors.New("nst[Client]: 连接数超过上限")
	// ErrClientClosed 客户端已关闭
	ErrClientClosed = errors.New("nst[Client]: 客户端已关闭")
	// ErrConnectNotOK 服务端握手返回了非 OK
	ErrConnectNotOK = errors.New("nst[Client]: 服务端拒绝了连接")
	// ErrMuxNeedLong mux 只能用在长连接客户端上
	ErrMuxNeedLong = errors.New("nst[Client]: 开了 mux 就只能是 NewClientL 的长连接客户端")
	// ErrMuxNoPending mux 后端上没有待取的应答
	ErrMuxNoPending = errors.New("nst[CConnect]: 没有待取的应答，Get 之前必须有一次 Send")
)

const (
	defaultDialTimeout      = 10 * time.Second
	defaultHandshakeTimeout = 10 * time.Second
)

// muxFuture 已由 MuxStream 取代：每次 Send 直接拿到一个可逐帧读的句柄

// Client 客户端
//
// 短连接：每次 OpenConnect 都新建一条连接，Close 时真正断开。
// 长连接：连接会进池复用，Close 只是把连接还给池，Client.Close 才会真正断开。
type Client struct {
	addr        string      // ip address and port
	iftls       bool        // if use tls
	tls_config  *tls.Config // tls 配置
	max_count   int         // the max connect count
	now_count   int         // now the connect count
	lconnection bool        // if use long connection

	connect_pool []*CConnect // the connect pool

	mux_on    bool         // 是否用 mux 承载连接
	mux_pool  []*MuxClient // mux 模式下真正复用的那几条多路复用连接
	mux_build sync.Mutex   // 串行化"没有现成连接就拨一条"这段，避免并发首连各建一条

	lock      sync.Mutex // 保护 closed / now_count / connect_pool / inuse
	closed    bool
	closeonce sync.Once

	dial_timeout      time.Duration
	handshake_timeout time.Duration
}

// CConnect 客户端的一条连接
type CConnect struct {
	conn_exec   *ConnExec     // the tcp data transmission
	mux         *MuxClient    // 非 nil 表示这条连接走 mux，此时 conn_exec 为空
	mux_mutex   sync.Mutex    // 保护 mux_pending
	mux_pending []*MuxStream  // 已发出、还没读完的请求，先进先出
	mux_timeout time.Duration // 单个 mux 请求的超时，0 表示不限
	addr        string        // address
	iftls       bool          // if use tls
	lconnection bool          // if use long connection
	closed      bool          // 是否已销毁（只在 client.lock 下读写）
	inuse       bool          // 是否被占用（只在 client.lock 下读写）
	client      *Client
}

// 新建一个客户端
func NewClient(addr string, max_count int, iftls bool) (c *Client, err error) {
	if addr == "" {
		return nil, errors.New("nst[NewClient]: 地址不能为空")
	}
	if _, _, err = net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("nst[NewClient]: 地址 %q 不合法: %v", addr, err)
	}
	if max_count <= 0 {
		max_count = 1
	}
	c = &Client{
		iftls:             iftls,
		addr:              addr,
		max_count:         max_count,
		lconnection:       false,
		connect_pool:      make([]*CConnect, 0),
		dial_timeout:      defaultDialTimeout,
		handshake_timeout: defaultHandshakeTimeout,
	}
	return c, nil
}

// 新建一个长连接客户端
func NewClientL(addr string, max_count int, iftls bool) (c *Client, err error) {
	c, err = NewClient(addr, max_count, iftls)
	if err != nil {
		return nil, err
	}
	c.lconnection = true
	return c, nil
}

// SetTLSConfig 设置 TLS 配置。
// 不设置时按服务端证书校验（ServerName 取地址里的主机名）；
// 自签证书需要自己传 InsecureSkipVerify: true。
func (c *Client) SetTLSConfig(conf *tls.Config) {
	if conf == nil {
		return
	}
	c.tls_config = conf.Clone()
}

// SetTimeout 设置拨号和握手超时
func (c *Client) SetTimeout(dial, handshake time.Duration) {
	if dial > 0 {
		c.dial_timeout = dial
	}
	if handshake > 0 {
		c.handshake_timeout = handshake
	}
}

// SetMux 打开/关闭 mux 承载。默认关闭，行为和以前完全一样。
//
// 打开后 OpenConnect 拿到的 CConnect 背后是一条（或几条）mux 连接，
// 而 SendStruct/GetStruct/SendData/GetData/SendAndReturn 的用法一个字都不用改：
// 每次发送都会立刻在 mux 上发出并挂进队列，每次接收按先进先出取回自己那一包。
// 也就是说老的"一问一答"写法原样可用，连续发多个再连续收多个（流水线）也成立。
//
// 限制：
//   - 只能配合 NewClientL（长连接）；短连接客户端开 mux 会报 ErrMuxNeedLong。
//   - 服务端也要开着 mux（Server.SetMux(true)），否则握手时会被回 NOT_OK。
//   - 一次请求只能期待一包应答；一问多答（流式）请继续用普通长连接。
//
// max_count 在 mux 模式下的含义不变，还是"最多存在几条 TCP"：设 1 就是所有请求
// 共用一条 TCP（请求多、包小最合适），设大一点可以让几个大包并行、避免互相堵。
func (c *Client) SetMux(on bool) {
	c.lock.Lock()
	c.mux_on = on
	c.lock.Unlock()
}

// Mux 当前是否走 mux
func (c *Client) Mux() bool {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.mux_on
}

// NowCount 当前连接数
func (c *Client) NowCount() int {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.mux_on {
		return len(c.mux_pool)
	}
	return c.now_count
}

// 关闭客户端
func (c *Client) Close() (err error) {
	c.closeonce.Do(func() {
		c.lock.Lock()
		c.closed = true
		pool := c.connect_pool
		c.connect_pool = nil
		c.now_count = 0
		muxpool := c.mux_pool
		c.mux_pool = nil
		c.lock.Unlock()

		for _, m := range muxpool {
			_ = m.Close()
		}

		for _, one := range pool {
			one.closed = true
			one.inuse = false
			if c.lconnection == true && one.conn_exec != nil {
				// 先打个招呼再关，失败也无所谓（对端可能已经断了）
				_ = one.conn_exec.Transmission.SetTimeOut(2 * time.Second)
				if e := one.conn_exec.Transmission.SendStat(uint8(SEND_STAT_CONN_CLOSE)); e == nil {
					_, _ = one.conn_exec.Transmission.GetStat()
				}
			}
			if one.conn_exec != nil {
				_ = one.conn_exec.Transmission.Close()
			}
		}
	})
	return nil
}

// 开始处理，也就是真正去做这个连接，与OpenConnect一样
func (c *Client) OpenProgress() (cc *CConnect, err error) {
	return c.OpenConnect()
}

// 开始处理，也就是真正去做这个连接
func (c *Client) OpenConnect() (cc *CConnect, err error) {
	if c.Mux() {
		if c.lconnection == false {
			return nil, ErrMuxNeedLong
		}
		return c.openMux()
	}
	if c.lconnection == true {
		return c.openLong()
	}
	return c.openShort()
}

// openMux 在 mux 模式下拿一条连接：优先挑在途最少的现存 mux 连接，
// 都不在或者已经全断了就新拨一条（受 max_count 限制）。
// 注意这里不建任何"新 TCP"给调用方，一条 mux 连接可以被任意多个 CConnect 同时用。
func (c *Client) openMux() (*CConnect, error) {
	// 先看有没有现成的，有就直接用，不进慢路径的锁
	if cc, ok, err := c.tryPickMux(); err != nil || ok {
		return cc, err
	}

	// 慢路径：可能真的要拨号。串行化，否则并发的第一批请求会各建一条 TCP。
	c.mux_build.Lock()
	defer c.mux_build.Unlock()
	// 等锁期间别人可能已经建好了
	if cc, ok, err := c.tryPickMux(); err != nil || ok {
		return cc, err
	}

	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		return nil, ErrClientClosed
	}
	// 顺手把已经断了的清掉
	alive := c.mux_pool[:0]
	for _, m := range c.mux_pool {
		if m.Alive() {
			alive = append(alive, m)
		}
	}
	c.mux_pool = alive

	if len(c.mux_pool) >= c.max_count {
		c.lock.Unlock()
		return nil, ErrTooManyConnect
	}
	addr, iftls, conf := c.addr, c.iftls, c.tls_config
	dialTimeout, handshakeTimeout := c.dial_timeout, c.handshake_timeout
	c.lock.Unlock()

	m, err := dialMux(addr, iftls, conf, dialTimeout, handshakeTimeout)
	if err != nil {
		return nil, err
	}

	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		_ = m.Close()
		return nil, ErrClientClosed
	}
	c.mux_pool = append(c.mux_pool, m)
	c.lock.Unlock()
	return c.newMuxConnect(m), nil
}

// tryPickMux 从现存 mux 连接里挑在途最少的一条。
// ok=false 表示当前没有可用连接，err 非空表示客户端已关闭之类不该继续的错误。
func (c *Client) tryPickMux() (cc *CConnect, ok bool, err error) {
	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		return nil, false, ErrClientClosed
	}
	// 顺手把已经断了的清掉
	alive := c.mux_pool[:0]
	for _, m := range c.mux_pool {
		if m.Alive() {
			alive = append(alive, m)
		}
	}
	c.mux_pool = alive

	var pick *MuxClient
	least := -1
	for _, m := range c.mux_pool {
		n := m.Inflight()
		if least < 0 || n < least {
			pick, least = m, n
		}
	}
	if pick == nil {
		c.lock.Unlock()
		return nil, false, nil
	}
	cc = c.newMuxConnect(pick)
	c.lock.Unlock()
	return cc, true, nil
}

// newMuxConnect 造一个挂在这条 mux 连接上的会话句柄。不发任何网络动作。
func (c *Client) newMuxConnect(m *MuxClient) *CConnect {
	return &CConnect{
		mux:         m,
		addr:        c.addr,
		iftls:       c.iftls,
		lconnection: true,
		inuse:       true,
		closed:      false,
		client:      c,
	}
}

// 短连接：每次都新建
func (c *Client) openShort() (*CConnect, error) {
	c.lock.Lock()
	if c.closed {
		c.lock.Unlock()
		return nil, ErrClientClosed
	}
	if c.now_count >= c.max_count {
		c.lock.Unlock()
		return nil, ErrTooManyConnect
	}
	c.now_count++
	c.lock.Unlock()

	cc, err := c.dial(false)
	if err != nil {
		c.lock.Lock()
		c.now_count--
		c.lock.Unlock()
		return nil, err
	}
	cc.client = c
	return cc, nil
}

// 长连接：优先复用池里的空闲连接
func (c *Client) openLong() (*CConnect, error) {
	for attempt := 0; attempt < 3; attempt++ {
		c.lock.Lock()
		if c.closed {
			c.lock.Unlock()
			return nil, ErrClientClosed
		}
		var reuse *CConnect
		for _, one := range c.connect_pool {
			if one.inuse == false && one.closed == false {
				reuse = one
				reuse.inuse = true
				break
			}
		}
		if reuse != nil {
			c.lock.Unlock()
			if err := c.activate(reuse); err != nil {
				c.drop(reuse)
				continue // 这条连接坏了，换一条或新建
			}
			return reuse, nil
		}
		if c.now_count >= c.max_count {
			c.lock.Unlock()
			return nil, ErrTooManyConnect
		}
		// 先占一个名额，拨号失败再还回去
		c.now_count++
		c.lock.Unlock()

		nc, err := c.dial(true)
		if err != nil {
			c.lock.Lock()
			c.now_count--
			c.lock.Unlock()
			return nil, err
		}
		nc.client = c
		nc.inuse = true
		if err := c.activate(nc); err != nil {
			_ = nc.conn_exec.Transmission.Close()
			c.lock.Lock()
			c.now_count--
			c.lock.Unlock()
			return nil, err
		}
		c.lock.Lock()
		if c.closed {
			c.lock.Unlock()
			_ = nc.conn_exec.Transmission.Close()
			return nil, ErrClientClosed
		}
		c.connect_pool = append(c.connect_pool, nc)
		c.lock.Unlock()
		return nc, nil
	}
	return nil, errors.New("nst[Client]: 连接池里的连接都不可用，且无法新建连接")
}

// activate 告知服务端"这次要用这条连接发数据"
func (c *Client) activate(cc *CConnect) error {
	if err := cc.conn_exec.Transmission.SetTimeOut(c.handshake_timeout); err != nil {
		return err
	}
	if err := cc.conn_exec.Transmission.SendStat(uint8(SEND_STAT_DATA_GOON)); err != nil {
		return fmt.Errorf("nst[Client]: 激活连接失败: %v", err)
	}
	stat, err := cc.conn_exec.Transmission.GetStat()
	if err != nil {
		return fmt.Errorf("nst[Client]: 激活连接失败: %v", err)
	}
	// 取消超时，长连接交给使用方自己控制
	if err := cc.conn_exec.Transmission.SetTimeOut(0); err != nil {
		return err
	}
	if SendStat(stat) == SEND_STAT_CONN_CLOSE {
		return errors.New("nst[Client]: 服务端已关闭该连接")
	}
	return nil
}

// drop 丢掉一条坏连接（长连接池用）
func (c *Client) drop(cc *CConnect) {
	if cc.conn_exec != nil {
		_ = cc.conn_exec.Transmission.Close()
	}
	c.lock.Lock()
	defer c.lock.Unlock()
	if cc.closed == true {
		return
	}
	cc.closed = true
	cc.inuse = false
	newpool := make([]*CConnect, 0, len(c.connect_pool))
	for _, one := range c.connect_pool {
		if one != cc {
			newpool = append(newpool, one)
		}
	}
	c.connect_pool = newpool
	if c.now_count > 0 {
		c.now_count--
	}
}

// releaseShort 短连接归还名额
func (c *Client) releaseShort(cc *CConnect) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if cc.closed == true {
		return
	}
	cc.closed = true
	if c.now_count > 0 {
		c.now_count--
	}
}

// releaseLong 长连接还给池子
func (c *Client) releaseLong(cc *CConnect) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if cc.closed == true {
		return
	}
	cc.inuse = false
}

func (c *Client) dial(long bool) (cc *CConnect, err error) {
	connecter, err := net.DialTimeout("tcp", c.addr, c.dial_timeout)
	if err != nil {
		return nil, fmt.Errorf("nst[Client]拨号 %s 失败: %v", c.addr, err)
	}
	if err := connecter.SetDeadline(time.Now().Add(c.handshake_timeout)); err != nil {
		connecter.Close()
		return nil, err
	}

	var transmission *Transmission
	if c.iftls == true {
		conf := c.tls_config
		if conf == nil {
			host, _, _ := net.SplitHostPort(c.addr)
			conf = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		} else {
			conf = conf.Clone()
			if conf.MinVersion == 0 {
				conf.MinVersion = tls.VersionTLS12
			}
		}
		tls_conn := tls.Client(connecter, conf)
		if err := tls_conn.Handshake(); err != nil {
			connecter.Close()
			return nil, fmt.Errorf("nst[Client]TLS 握手失败: %v", err)
		}
		transmission = NewTransmissionTLS(tls_conn)
	} else {
		transmission = NewTransmission(connecter)
	}

	ce := NewConnExec(transmission)
	if long == true {
		ce.SetLong()
		if err := ce.Transmission.SendStat(uint8(SEND_STAT_CONN_LONG)); err != nil {
			transmission.Close()
			return nil, fmt.Errorf("nst[Client]握手失败: %v", err)
		}
	} else {
		ce.SetShort()
		if err := ce.Transmission.SendStat(uint8(SEND_STAT_CONN_SHORT)); err != nil {
			transmission.Close()
			return nil, fmt.Errorf("nst[Client]握手失败: %v", err)
		}
	}
	stat, err := ce.Transmission.GetStat()
	if err != nil {
		transmission.Close()
		return nil, fmt.Errorf("nst[Client]握手失败: %v", err)
	}
	if SendStat(stat) != SEND_STAT_OK {
		transmission.Close()
		return nil, ErrConnectNotOK
	}
	// 握手完成，取消超时
	if err := ce.Transmission.SetTimeOut(0); err != nil {
		transmission.Close()
		return nil, err
	}

	return &CConnect{
		conn_exec:   ce,
		addr:        c.addr,
		iftls:       c.iftls,
		lconnection: c.lconnection,
		closed:      false,
		inuse:       true,
	}, nil
}

// 关闭已经发起的连接。
// 短连接会真正断开；长连接只是还给池子，下次还能接着用。
func (cc *CConnect) Close() (err error) {
	if cc == nil {
		return nil
	}
	if cc.mux != nil {
		// mux 的 Close 只是把会话句柄还掉，底层那条 TCP 还要给别的句柄用
		if cc.client != nil {
			cc.client.releaseLong(cc)
		}
		return nil
	}
	if cc.conn_exec == nil {
		return nil
	}
	if cc.lconnection == false {
		err = cc.conn_exec.SendClose()
		if cc.client != nil {
			cc.client.releaseShort(cc)
		} else {
			cc.closed = true
		}
		return
	}
	if cc.client != nil {
		cc.client.releaseLong(cc)
	}
	return nil
}

// Destroy 真正销毁一条长连接（不再还给池子）
func (cc *CConnect) Destroy() error {
	if cc == nil {
		return nil
	}
	if cc.mux != nil {
		// 不能替别人把共享的那条 mux 连接拆掉，只销毁自己这个句柄
		if cc.client != nil {
			cc.client.drop(cc)
			return nil
		}
		cc.closed = true
		return nil
	}
	if cc.conn_exec == nil {
		return nil
	}
	if cc.client != nil {
		cc.client.drop(cc)
		return nil
	}
	cc.closed = true
	return cc.conn_exec.SendClose()
}

// SetTimeOut 设置这条连接的读写超时
func (cc *CConnect) SetTimeOut(d time.Duration) error {
	if cc == nil {
		return nil
	}
	if cc.mux != nil {
		cc.mux_timeout = d
		return nil
	}
	if cc.conn_exec == nil {
		return nil
	}
	return cc.conn_exec.SetTimeOut(d)
}

// RemoteAddr 对端地址
func (cc *CConnect) RemoteAddr() net.Addr {
	if cc == nil {
		return nil
	}
	if cc.mux != nil {
		return cc.mux.RemoteAddr()
	}
	if cc.conn_exec == nil {
		return nil
	}
	return cc.conn_exec.RemoteAddr()
}

// SendStruct 发送一个结构体并等待对端返回的结构体。
// 发送用 gob 编码，对端要用 ConnExec.GetStruct 接收同样的类型。
func (cc *CConnect) SendStruct(stru interface{}) (err error) {
	if cc == nil {
		return errors.New("nst[CConnect]SendStruct: 连接为空")
	}
	if cc.mux != nil {
		data, e := iendecode.StructGobBytes(stru)
		if e != nil {
			return fmt.Errorf("nst[CConnect]SendStruct: %v", e)
		}
		return cc.muxSend(data)
	}
	if cc.conn_exec == nil {
		return errors.New("nst[CConnect]SendStruct: 连接为空")
	}
	return cc.conn_exec.SendStruct(stru)
}

// GetStruct 从连接上读一个结构体，必须传指针。
func (cc *CConnect) GetStruct(stru interface{}) (err error) {
	if cc == nil {
		return errors.New("nst[CConnect]GetStruct: 连接为空")
	}
	if cc.mux != nil {
		data, e := cc.muxGet()
		if e != nil {
			return e
		}
		if e = iendecode.BytesGobStruct(data, stru); e != nil {
			return fmt.Errorf("nst[CConnect]GetStruct: %v", e)
		}
		return nil
	}
	if cc.conn_exec == nil {
		return errors.New("nst[CConnect]GetStruct: 连接为空")
	}
	return cc.conn_exec.GetStruct(stru)
}

// 发送一个数据体，并接受返回数据体
func (cc *CConnect) SendAndReturn(data []byte) (returndata []byte, err error) {
	if cc == nil {
		return nil, errors.New("nst[CConnect]SendAndReturn: 连接为空")
	}
	if cc.mux != nil {
		if err = cc.muxSend(data); err != nil {
			return nil, fmt.Errorf("nst[CConnect]SendAndReturn: %v", err)
		}
		returndata, err = cc.muxGet()
		if err != nil {
			return nil, fmt.Errorf("nst[CConnect]SendAndReturn: %v", err)
		}
		return returndata, nil
	}
	if cc.conn_exec == nil {
		return nil, errors.New("nst[CConnect]SendAndReturn: 连接为空")
	}
	if err = cc.conn_exec.SendData(data); err != nil {
		return nil, fmt.Errorf("nst[CConnect]SendAndReturn: %v", err)
	}
	returndata, err = cc.conn_exec.GetData()
	if err != nil {
		return nil, fmt.Errorf("nst[CConnect]SendAndReturn: %v", err)
	}
	return returndata, nil
}

// muxSend 在 mux 后端发出一包，并把这次请求挂进队列。
// 请求立刻就在飞，不等结果——所以连着发三包再连着收三包是成立的（流水线）。
func (cc *CConnect) muxSend(data []byte) error {
	if cc.mux == nil {
		return errors.New("nst[CConnect]muxSend: 不是 mux 连接")
	}
	if !cc.mux.Alive() {
		return errors.New("nst[CConnect]muxSend: mux 连接已关闭")
	}
	st, err := cc.mux.Send(data)
	if err != nil {
		return fmt.Errorf("nst[CConnect]muxSend: %v", err)
	}
	cc.mux_mutex.Lock()
	cc.mux_pending = append(cc.mux_pending, st)
	cc.mux_mutex.Unlock()
	return nil
}

// muxGet 取最早发出去的那个请求的应答（先进先出，和老连接上一个包接一个包读一样）。
// 服务端分多次回时，这里一次给一帧；一轮读完（最后那帧）之后，下一次取的就是下一个请求的。
func (cc *CConnect) muxGet() ([]byte, error) {
	if cc.mux == nil {
		return nil, errors.New("nst[CConnect]muxGet: 不是 mux 连接")
	}
	timeout := cc.mux_timeout
	for {
		cc.mux_mutex.Lock()
		if len(cc.mux_pending) == 0 {
			cc.mux_mutex.Unlock()
			return nil, ErrMuxNoPending
		}
		st := cc.mux_pending[0]
		cc.mux_mutex.Unlock()

		ctx := context.Background()
		cancel := context.CancelFunc(func() {})
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, timeout)
		}
		data, ok, err := st.Next(ctx)
		cancel()

		if err != nil {
			cc.muxPop(st)
			st.Close()
			if timeout > 0 && ctx.Err() != nil {
				return nil, fmt.Errorf("nst[CConnect]muxGet: 请求 %d 超时: %v", st.ID(), err)
			}
			return nil, err
		}
		if !ok {
			// 这一轮读完了，换下一个请求
			cc.muxPop(st)
			st.Close()
			continue
		}
		return data, nil
	}
}

// muxPop 把队头的那次请求摘掉（并发下可能已经被别处摘掉，所以要认一下）
func (cc *CConnect) muxPop(st *MuxStream) {
	cc.mux_mutex.Lock()
	defer cc.mux_mutex.Unlock()
	if len(cc.mux_pending) > 0 && cc.mux_pending[0] == st {
		cc.mux_pending = cc.mux_pending[1:]
	}
}

// SendData 发一包原始数据；mux 后端上等同发起一次请求
func (cc *CConnect) SendData(data []byte) error {
	if cc == nil {
		return errors.New("nst[CConnect]SendData: 连接为空")
	}
	if cc.mux != nil {
		return cc.muxSend(data)
	}
	if cc.conn_exec == nil {
		return errors.New("nst[CConnect]SendData: 连接为空")
	}
	return cc.conn_exec.SendData(data)
}

// GetData 收一包原始数据；mux 后端上取最早那个请求的应答
func (cc *CConnect) GetData() ([]byte, error) {
	if cc == nil {
		return nil, errors.New("nst[CConnect]GetData: 连接为空")
	}
	if cc.mux != nil {
		return cc.muxGet()
	}
	if cc.conn_exec == nil {
		return nil, errors.New("nst[CConnect]GetData: 连接为空")
	}
	return cc.conn_exec.GetData()
}
