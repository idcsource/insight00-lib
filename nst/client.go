// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

var (
	// ErrTooManyConnect 连接数已达上限
	ErrTooManyConnect = errors.New("nst[Client]: 连接数超过上限")
	// ErrClientClosed 客户端已关闭
	ErrClientClosed = errors.New("nst[Client]: 客户端已关闭")
	// ErrConnectNotOK 服务端握手返回了非 OK
	ErrConnectNotOK = errors.New("nst[Client]: 服务端拒绝了连接")
)

const (
	defaultDialTimeout      = 10 * time.Second
	defaultHandshakeTimeout = 10 * time.Second
)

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

	lock      sync.Mutex // 保护 closed / now_count / connect_pool / inuse
	closed    bool
	closeonce sync.Once

	dial_timeout      time.Duration
	handshake_timeout time.Duration
}

// CConnect 客户端的一条连接
type CConnect struct {
	conn_exec   *ConnExec // the tcp data transmission
	addr        string    // address
	iftls       bool      // if use tls
	lconnection bool      // if use long connection
	closed      bool      // 是否已销毁（只在 client.lock 下读写）
	inuse       bool      // 是否被占用（只在 client.lock 下读写）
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

// NowCount 当前连接数
func (c *Client) NowCount() int {
	c.lock.Lock()
	defer c.lock.Unlock()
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
		c.lock.Unlock()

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
	if c.lconnection == true {
		return c.openLong()
	}
	return c.openShort()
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
	if cc == nil || cc.conn_exec == nil {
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
	if cc == nil || cc.conn_exec == nil {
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
	if cc == nil || cc.conn_exec == nil {
		return nil
	}
	return cc.conn_exec.SetTimeOut(d)
}

// RemoteAddr 对端地址
func (cc *CConnect) RemoteAddr() net.Addr {
	if cc == nil || cc.conn_exec == nil {
		return nil
	}
	return cc.conn_exec.RemoteAddr()
}

// SendStruct 发送一个结构体并等待对端返回的结构体。
// 发送用 gob 编码，对端要用 ConnExec.GetStruct 接收同样的类型。
func (cc *CConnect) SendStruct(stru interface{}) (err error) {
	if cc == nil || cc.conn_exec == nil {
		return errors.New("nst[CConnect]SendStruct: 连接为空")
	}
	return cc.conn_exec.SendStruct(stru)
}

// GetStruct 从连接上读一个结构体，必须传指针。
func (cc *CConnect) GetStruct(stru interface{}) (err error) {
	if cc == nil || cc.conn_exec == nil {
		return errors.New("nst[CConnect]GetStruct: 连接为空")
	}
	return cc.conn_exec.GetStruct(stru)
}

// 发送一个数据体，并接受返回数据体
func (cc *CConnect) SendAndReturn(data []byte) (returndata []byte, err error) {
	if cc == nil || cc.conn_exec == nil {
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
