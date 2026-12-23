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
	"io"
	"net"
	"runtime/debug"
	"sync"
	"time"
)

// 多路复用（mux）模式
//
// 老的短连接/长连接协议是"一问一答"：一条连接上同一时刻只能有一个请求，
// 客户端并发调用时只能靠连接池摊开。mux 模式在帧头加了 msgID，
// 一条 TCP 连接上可以同时挂多个请求，响应按 msgID 派发回各自的调用方。
//
// 帧格式（客户端与服务端一致）：
//
//	msgID  uint32  请求编号，由客户端分配，同一连接内唯一
//	status uint8   按位解释：bit0=1 出错（payload 是错误文本），bit1=1 表示后面还有帧
//	length uint64  payload 长度
//	payload []byte
//
// 握手有两个版本，靠连接类型区分：
//
//	SEND_STAT_CONN_MUX   老版（v1）：一个请求只允许回一帧，status 只可能是 0 或 1
//	SEND_STAT_CONN_MUX2  新版（v2）：一个请求可以分多次回，多出来的帧带 bit1
//
// 客户端优先用 v2 握手，服务端不认识时会回 NOT_OK，客户端自动退回 v1，
// 所以新版客户端连老服务端、老客户端连新服务端都能跑。
const (
	muxStatusOK    uint8 = 0 // 成功，且是这一轮最后一帧
	muxStatusError uint8 = 1 // 出错，payload 是错误文本

	// status 的位掩码
	muxFlagError uint8 = 0x01 // bit0：这是一帧错误
	muxFlagMore  uint8 = 0x02 // bit1：后面还有帧
)

const (
	defaultMuxMaxConcurrent = 64
	// 单条 mux 请求的默认处理超时
	defaultMuxTimeout = 30 * time.Second
	// 默认的最大并发连接数
	defaultMaxConn = 512
)

var (
	// ErrMuxNotStream 对端没走 mux2 握手，这条连接上不能分多次回
	ErrMuxNotStream = errors.New("nst[MuxOut]: 这条连接不支持分多次回（对端没走 mux2 握手）")
	// ErrMuxEmptyReply 处理器一帧都没回
	ErrMuxEmptyReply = errors.New("nst[MuxHandlerFromExec]: 处理器既没回数据也没报错")
)

// MuxHandler 服务端处理一个 mux 请求，一次回完。
// data 是客户端发来的原始负载，返回的内容会作为响应回给客户端；
// 返回 error 时会把错误文本回给客户端，客户端的 Call 会拿到这个 error。
type MuxHandler func(ctx context.Context, data []byte) ([]byte, error)

// MuxStreamHandler 服务端处理一个 mux 请求，可以分多次回。
//
// 每次 out.Send 都会立刻作为一帧发出去（带"还有后续"标记），处理器返回后
// 引擎再补一个结束帧。对端必须是走 mux2 握手的客户端，否则 out.Stream() 为 false，
// 只能回一帧。
type MuxStreamHandler func(ctx context.Context, data []byte, out *MuxOut) error

// MuxOut 是流式处理器往外写数据的出口
type MuxOut struct {
	r *muxResponder
}

// Stream 这条连接能不能分多次回
func (o *MuxOut) Stream() bool {
	return o != nil && o.r != nil && o.r.stream
}

// Send 立刻发一帧，后面还会继续发。空数据会被忽略——空帧留给"结束"用。
func (o *MuxOut) Send(data []byte) error {
	if o == nil || o.r == nil {
		return errors.New("nst[MuxOut]Send: 出口为空")
	}
	if len(data) == 0 {
		return nil
	}
	if !o.r.stream {
		return ErrMuxNotStream
	}
	return o.r.send(data, muxFlagMore)
}

// SendLast 发最后一帧并结束这一轮
func (o *MuxOut) SendLast(data []byte) error {
	if o == nil || o.r == nil {
		return errors.New("nst[MuxOut]SendLast: 出口为空")
	}
	return o.r.send(data, 0)
}

// SetMux 打开/关闭 mux 支持。默认关闭，老客户端照常工作。
//
// 打开之后不用再写一套 mux 处理器：服务端会自动把创建时给的那个 ConnExecer
// 通过 MuxHandlerFromExec 适配过去，业务代码保持一份。
// 显式 SetMuxHandler / SetMuxStreamHandler 过的处理器优先级更高，不会被覆盖。
//
// 适配的两条限制（见 MuxHandlerFromExec）：连接级共享状态不成立、
// 对端没走 mux2 握手时一次请求只能回一帧。
func (s *Server) SetMux(on bool) {
	s.mu.Lock()
	s.mux_on = on
	s.mu.Unlock()
}

// MuxEnabled 当前是否允许 mux 连接
func (s *Server) MuxEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mux_on || s.muxHandler != nil || s.mux_stream_handler != nil
}

// SetMuxHandler 设置一次回完的 mux 处理器。
func (s *Server) SetMuxHandler(h MuxHandler) {
	s.mu.Lock()
	s.muxHandler = h
	s.mu.Unlock()
}

// SetMuxStreamHandler 设置可以分多次回的 mux 处理器。
// 只对走 mux2 握手的客户端生效；老客户端连上来时，处理器里的 out.Send 会报 ErrMuxNotStream。
func (s *Server) SetMuxStreamHandler(h MuxStreamHandler) {
	s.mu.Lock()
	s.mux_stream_handler = h
	s.mu.Unlock()
}

// SetMuxMaxConcurrent 设置单条 mux 连接上同时处理的最大请求数，默认 64。
// 设成 1 就是"同一条连接同一时刻只处理一个请求"，语义和老长连接完全一致。
func (s *Server) SetMuxMaxConcurrent(n int) {
	if n <= 0 {
		n = defaultMuxMaxConcurrent
	}
	s.mu.Lock()
	s.muxMaxConcurrent = n
	s.mu.Unlock()
}

// muxConfig 取出当前生效的处理器。
// 只开了 SetMux(true)、没显式设处理器时，把老的 ConnExecer 自动适配成流式处理器。
func (s *Server) muxConfig() (handler MuxHandler, stream MuxStreamHandler, maxc int) {
	s.mu.Lock()
	handler = s.muxHandler
	stream = s.mux_stream_handler
	on := s.mux_on
	execer := s.execer
	maxc = s.muxMaxConcurrent
	s.mu.Unlock()
	if maxc <= 0 {
		maxc = defaultMuxMaxConcurrent
	}
	if handler == nil && stream == nil && on {
		stream = MuxHandlerFromExec(execer)
	}
	return handler, stream, maxc
}

// muxWriter 保证一帧数据连续写入，不会被其它协程插进来
type muxWriter struct {
	trans *Transmission
	mu    sync.Mutex
}

func writeMuxFrame(w *muxWriter, id uint32, status uint8, data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.trans.SendBytes(Uint32ToBytes(id)); err != nil {
		return err
	}
	if err := w.trans.SendBytes(Uint8ToBytes(status)); err != nil {
		return err
	}
	if err := w.trans.SendLen(uint64(len(data))); err != nil {
		return err
	}
	return w.trans.SendBytes(data)
}

func readMuxFrame(t *Transmission) (id uint32, status uint8, data []byte, err error) {
	b, err := t.GetBytes(4)
	if err != nil {
		return 0, 0, nil, err
	}
	id = BytesToUint32(b)
	if status, err = t.GetStat(); err != nil {
		return 0, 0, nil, err
	}
	if data, err = t.GetData(); err != nil {
		return 0, 0, nil, err
	}
	return id, status, data, nil
}

func (s *Server) muxTimeoutValue() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.muxTimeout
}

// muxResponder 负责一个请求的回写：保证一轮只结束一次，流式下可以连发多帧
type muxResponder struct {
	w      *muxWriter
	id     uint32
	stream bool

	mu     sync.Mutex
	frames int  // 已经发出去的数据帧数
	done   bool // 这一轮已经发了终止帧
}

func (r *muxResponder) send(data []byte, status uint8) error {
	r.mu.Lock()
	if r.done {
		// 已经结束（比如超时先回了错误帧），handler 后来的输出直接丢弃
		r.mu.Unlock()
		return nil
	}
	if status&muxFlagError == 0 {
		r.frames++
	}
	if status&muxFlagMore == 0 {
		r.done = true
	}
	r.mu.Unlock()
	return writeMuxFrame(r.w, r.id, status, data)
}

// reply 一次性回完（单帧）
func (r *muxResponder) reply(data []byte) error {
	return r.send(data, 0)
}

// fail 回一帧错误并终止这一轮
func (r *muxResponder) fail(err error) error {
	if err == nil {
		err = errors.New("未知错误")
	}
	return r.send([]byte(err.Error()), muxFlagError)
}

// end 流式处理器返回后补一个结束帧
func (r *muxResponder) end() error {
	r.mu.Lock()
	frames := r.frames
	r.mu.Unlock()
	if frames == 0 {
		return ErrMuxEmptyReply
	}
	return r.send(nil, 0)
}

// doMuxConn 服务端 mux 连接的主循环。stream 为 true 表示对端走的是 mux2 握手。
func (s *Server) doMuxConn(ce *ConnExec, stream bool) {
	handler, streamHandler, maxc := s.muxConfig()
	if handler == nil && streamHandler == nil {
		_ = ce.Transmission.SendStat(uint8(SEND_STAT_NOT_OK))
		s.logf("nst[Server]doMuxConn: 客户端请求 mux 模式，但服务端没有设置 MuxHandler")
		return
	}
	// 老握手下（stream=false）流式处理器照样用，只是 out.Stream() 为 false，
	// 适配器会自动退回"攒一帧、结束再发"，业务代码不用改。
	if err := ce.Transmission.SendStat(uint8(SEND_STAT_OK)); err != nil {
		s.logErr("nst[Server]doMuxConn", err)
		return
	}

	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	// 对端地址塞进 ctx：适配成 mux 的老处理器还要靠 ConnExec.RemoteAddr() 写日志
	ctx := context.WithValue(base, muxCtxRemoteAddr, ce.RemoteAddr())

	w := &muxWriter{trans: ce.Transmission}
	sem := make(chan struct{}, maxc)
	var wg sync.WaitGroup

	for {
		id, status, data, err := readMuxFrame(ce.Transmission)
		if err != nil {
			if !s.closed.Load() {
				s.logErr("nst[Server]doMuxConn 读帧失败", err)
			}
			break
		}
		if status != muxStatusOK {
			s.logf("nst[Server]doMuxConn: 客户端发来的帧状态异常 %d", status)
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(id uint32, data []byte) {
			defer wg.Done()
			defer func() { <-sem }()

			r := &muxResponder{w: w, id: id, stream: stream}

			run := func() error {
				if streamHandler != nil {
					if err := streamHandler(ctx, data, &MuxOut{r: r}); err != nil {
						return err
					}
					return r.end()
				}
				resp, herr := handler(ctx, data)
				if herr != nil {
					return herr
				}
				return r.reply(resp)
			}

			timeout := s.muxTimeoutValue()
			if timeout <= 0 {
				defer func() {
					if rec := recover(); rec != nil {
						s.logf("nst[Server]mux handler panic: %v\n%s", rec, debug.Stack())
						_ = r.fail(fmt.Errorf("handler panic: %v", rec))
					}
				}()
				if err := run(); err != nil {
					_ = r.fail(err)
				}
				return
			}

			done := make(chan error, 1)
			go func() {
				defer func() {
					if rec := recover(); rec != nil {
						s.logf("nst[Server]mux handler panic: %v\n%s", rec, debug.Stack())
						done <- fmt.Errorf("handler panic: %v", rec)
					}
				}()
				done <- run()
			}()
			select {
			case err := <-done:
				if err != nil {
					_ = r.fail(err)
				}
			case <-time.After(timeout):
				_ = r.fail(errors.New("mux handler timeout"))
			case <-ctx.Done():
				_ = r.fail(errors.New("mux connection closed"))
			}
		}(id, data)
	}
	wg.Wait()
}

// muxPending 是一个请求在客户端的收件箱：可能只有一帧，也可能是一串流式帧
type muxPending struct {
	mu     sync.Mutex
	queue  [][]byte
	fin    bool
	err    error
	notify chan struct{}
}

func newMuxPending() *muxPending {
	return &muxPending{notify: make(chan struct{}, 1)}
}

func (p *muxPending) wake() {
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

// push 收到一帧
func (p *muxPending) push(data []byte, status uint8) {
	p.mu.Lock()
	if status&muxFlagError != 0 {
		p.err = errors.New(string(data))
		p.fin = true
	} else {
		if len(data) > 0 {
			p.queue = append(p.queue, data)
		}
		if status&muxFlagMore == 0 {
			p.fin = true
		}
	}
	p.mu.Unlock()
	p.wake()
}

// finish 连接断了之类，直接把这一轮结束掉
func (p *muxPending) finish(err error) {
	p.mu.Lock()
	if err != nil && p.err == nil {
		p.err = err
	}
	p.fin = true
	p.mu.Unlock()
	p.wake()
}

// next 取下一帧。ok=false 表示这一轮已经没有更多帧了。
func (p *muxPending) next(ctx context.Context) (data []byte, ok bool, err error) {
	for {
		p.mu.Lock()
		if len(p.queue) > 0 {
			d := p.queue[0]
			p.queue = p.queue[1:]
			p.mu.Unlock()
			return d, true, nil
		}
		if p.err != nil {
			e := p.err
			p.mu.Unlock()
			return nil, false, e
		}
		if p.fin {
			p.mu.Unlock()
			return nil, false, nil
		}
		p.mu.Unlock()

		select {
		case <-p.notify:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}

// MuxClient 客户端的多路复用连接
type MuxClient struct {
	trans  *Transmission
	write  *muxWriter
	addr   string
	stream bool // 对端是否支持 mux2（可分多次回）

	mu      sync.Mutex
	nextID  uint32
	pending map[uint32]*muxPending
	closed  bool
	done    chan struct{}
	err     error // 连接级错误，done 关闭后有效
	once    sync.Once
	wg      sync.WaitGroup
}

// MuxStream 是一次已经开始、还没读完的 mux 请求
type MuxStream struct {
	m  *MuxClient
	p  *muxPending
	id uint32
}

// DialMux 建立一条 mux 连接。
// addr 是 "host:port"；iftls 为 true 时会做 TLS 握手，conf 为 nil 时按系统根证书校验证书。
func DialMux(addr string, iftls bool, conf *tls.Config) (m *MuxClient, err error) {
	return dialMux(addr, iftls, conf, defaultDialTimeout, defaultHandshakeTimeout)
}

func dialMux(addr string, iftls bool, conf *tls.Config, dialTimeout, handshakeTimeout time.Duration) (m *MuxClient, err error) {
	// 先按 mux2（支持流式）握，对端不认识再退回老握手
	m, err = dialMuxVersion(addr, iftls, conf, dialTimeout, handshakeTimeout, uint8(SEND_STAT_CONN_MUX2))
	if err == nil {
		return m, nil
	}
	m2, err2 := dialMuxVersion(addr, iftls, conf, dialTimeout, handshakeTimeout, uint8(SEND_STAT_CONN_MUX))
	if err2 == nil {
		return m2, nil
	}
	return nil, fmt.Errorf("nst[DialMux]: 服务端不支持多路复用: %w", ErrConnectNotOK)
}

func dialMuxVersion(addr string, iftls bool, conf *tls.Config, dialTimeout, handshakeTimeout time.Duration, connStat uint8) (m *MuxClient, err error) {
	conn, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		return nil, fmt.Errorf("nst[DialMux] 拨号 %s 失败: %v", addr, err)
	}
	if err = conn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		conn.Close()
		return nil, err
	}
	var trans *Transmission
	if iftls {
		c := conf
		if c == nil {
			host, _, _ := net.SplitHostPort(addr)
			c = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		} else {
			c = c.Clone()
			if c.MinVersion == 0 {
				c.MinVersion = tls.VersionTLS12
			}
		}
		tls_conn := tls.Client(conn, c)
		if err = tls_conn.Handshake(); err != nil {
			conn.Close()
			return nil, fmt.Errorf("nst[DialMux] TLS 握手失败: %v", err)
		}
		trans = NewTransmissionTLS(tls_conn)
	} else {
		trans = NewTransmission(conn)
	}

	if err = trans.SendStat(connStat); err != nil {
		trans.Close()
		return nil, fmt.Errorf("nst[DialMux] 握手失败: %v", err)
	}
	stat, err := trans.GetStat()
	if err != nil {
		trans.Close()
		return nil, fmt.Errorf("nst[DialMux] 握手失败: %v", err)
	}
	if SendStat(stat) != SEND_STAT_OK {
		trans.Close()
		return nil, fmt.Errorf("nst[DialMux]: 服务端不支持多路复用: %w", ErrConnectNotOK)
	}
	// 握手完成后取消超时，连接交给正常读写
	if err = trans.SetTimeOut(0); err != nil {
		trans.Close()
		return nil, fmt.Errorf("nst[DialMux] 握手失败: %v", err)
	}

	m = &MuxClient{
		trans:   trans,
		write:   &muxWriter{trans: trans},
		addr:    addr,
		stream:  connStat == uint8(SEND_STAT_CONN_MUX2),
		pending: make(map[uint32]*muxPending),
		done:    make(chan struct{}),
	}
	m.wg.Add(1)
	go m.readLoop()
	return m, nil
}

// OpenMux 用当前 Client 的地址与 TLS 配置，另开一条 mux 连接
func (c *Client) OpenMux() (*MuxClient, error) {
	c.lock.Lock()
	closed := c.closed
	addr, iftls, conf := c.addr, c.iftls, c.tls_config
	dialTimeout, handshakeTimeout := c.dial_timeout, c.handshake_timeout
	c.lock.Unlock()
	if closed {
		return nil, ErrClientClosed
	}
	return dialMux(addr, iftls, conf, dialTimeout, handshakeTimeout)
}

// Addr 对端地址
func (m *MuxClient) Addr() string {
	return m.addr
}

// RemoteAddr 对端地址（net.Addr 形式，老代码习惯用这个）
func (m *MuxClient) RemoteAddr() net.Addr {
	if m == nil || m.trans == nil {
		return nil
	}
	return m.trans.RemoteAddr()
}

// Stream 这条连接是不是 mux2（支持一个请求分多次回）
func (m *MuxClient) Stream() bool {
	return m != nil && m.stream
}

// readLoop 收响应并按 msgID 派发
func (m *MuxClient) readLoop() {
	defer m.wg.Done()
	for {
		id, status, data, err := readMuxFrame(m.trans)
		if err != nil {
			m.fail(fmt.Errorf("nst[MuxClient] 读帧失败: %v", err))
			return
		}
		m.mu.Lock()
		p := m.pending[id]
		m.mu.Unlock()
		if p == nil {
			// 迟到或已被取消的响应，丢弃
			continue
		}
		p.push(data, status)
	}
}

// fail 连接级失败：把在途的请求全部结束掉
func (m *MuxClient) fail(err error) {
	m.once.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.err = err
		pending := m.pending
		m.pending = make(map[uint32]*muxPending)
		m.mu.Unlock()
		for _, p := range pending {
			p.finish(err)
		}
		close(m.done)
	})
}

// Send 发起一个请求，返回可逐帧读取的句柄。用完必须 Close。
func (m *MuxClient) Send(data []byte) (*MuxStream, error) {
	select {
	case <-m.done:
		return nil, fmt.Errorf("nst[MuxClient]: 连接已关闭: %v", m.err)
	default:
	}

	m.mu.Lock()
	if m.closed {
		err := m.err
		m.mu.Unlock()
		return nil, fmt.Errorf("nst[MuxClient]: 连接已关闭: %v", err)
	}
	id := m.nextID
	for {
		id++
		if id == 0 {
			continue // 0 留给"未分配"
		}
		if _, used := m.pending[id]; used == false {
			break
		}
	}
	m.nextID = id
	p := newMuxPending()
	m.pending[id] = p
	m.mu.Unlock()

	if err := writeMuxFrame(m.write, id, muxStatusOK, data); err != nil {
		m.remove(id)
		m.fail(err)
		return nil, fmt.Errorf("nst[MuxClient] 发送失败: %v", err)
	}
	return &MuxStream{m: m, p: p, id: id}, nil
}

// Next 取下一帧。ok=false 表示这一轮结束（没有更多帧了）。
func (s *MuxStream) Next(ctx context.Context) (data []byte, ok bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return s.p.next(ctx)
}

// ID 这个请求的 msgID
func (s *MuxStream) ID() uint32 {
	return s.id
}

// Close 丢掉这个请求剩下的帧（不发任何东西给服务端）
func (s *MuxStream) Close() {
	if s == nil || s.m == nil {
		return
	}
	s.m.remove(s.id)
}

func (m *MuxClient) remove(id uint32) {
	m.mu.Lock()
	delete(m.pending, id)
	m.mu.Unlock()
}

// Call 发一个请求并等第一帧响应，ctx 用于超时/取消。
// 如果服务端分多次回，后续帧会被丢弃——需要全收请用 CallStream。
func (m *MuxClient) Call(ctx context.Context, data []byte) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	st, err := m.Send(data)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	resp, ok, err := st.Next(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("nst[MuxClient] 请求 %d 超时或被取消: %v", st.ID(), err)
		}
		return nil, err
	}
	if !ok {
		return nil, errors.New("nst[MuxClient]: 服务端没有回任何数据")
	}
	return resp, nil
}

// CallStream 发一个请求，逐帧取回，直到服务端结束。
// fn 返回错误会提前中断，并把这个错误返回给调用方。
func (m *MuxClient) CallStream(ctx context.Context, data []byte, fn func([]byte) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	st, err := m.Send(data)
	if err != nil {
		return err
	}
	defer st.Close()

	for {
		frame, ok, err := st.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("nst[MuxClient] 请求 %d 超时或被取消: %v", st.ID(), err)
			}
			return err
		}
		if !ok {
			return nil
		}
		if fn != nil {
			if err := fn(frame); err != nil {
				return err
			}
		}
	}
}

// Close 关闭连接
func (m *MuxClient) Close() error {
	m.fail(errors.New("客户端主动关闭"))
	// 必须先关底层连接：readLoop 阻塞在 Read 上，不关就永远等不到它退出
	err := m.trans.Close()
	m.wg.Wait()
	return err
}

// Inflight 当前在途请求数，排查用
func (m *MuxClient) Inflight() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pending)
}

// Alive 这条 mux 连接还能用吗
func (m *MuxClient) Alive() bool {
	if m == nil {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

// muxCtxKey 是 mux 往 handler 的 ctx 里塞值的键
type muxCtxKey int

const muxCtxRemoteAddr muxCtxKey = iota

// remoteAddrOf 从 handler 的 ctx 里取出对端地址
func remoteAddrOf(ctx context.Context) net.Addr {
	if ctx == nil {
		return nil
	}
	if a, ok := ctx.Value(muxCtxRemoteAddr).(net.Addr); ok {
		return a
	}
	return nil
}

// MuxHandlerFromExec 把老的 ConnExecer 适配成 mux 流式处理器。
//
// 这样同一份业务逻辑只写一遍：ConnExecer 那份照旧，
// 服务端 SetMux(true) 之后，每个 mux 请求都会被造一个"只装着一包请求"的假连接，
// 处理器里的 GetData/GetStruct/SendData/SendStruct 照常调用。
//
// 处理器里每调一次 SendData，就立刻作为一帧发出去；处理器返回后补一个结束帧。
// 对端是老客户端（没走 mux2 握手）时不能分帧，只能回一帧，多回会报错。
//
// 另一条限制：连接级的共享状态不成立。老模型一条连接上的多次 NSTexec 是串行、
// 状态连续的（比如连上先认证）；mux 下同一连接的多个请求是并发、各拿一个假连接。
// 需要这种语义的服务，把 SetMuxMaxConcurrent(1) 打开就回到串行，或者别开 mux。
func MuxHandlerFromExec(execer ConnExecer) MuxStreamHandler {
	if execer == nil {
		return nil
	}
	return func(ctx context.Context, data []byte, out *MuxOut) error {
		state := &execMuxState{req: data, remote: remoteAddrOf(ctx), out: out}
		_, err := execer.NSTexec(&ConnExec{source: state})
		switch {
		case state.sent > 1 && !out.Stream():
			return fmt.Errorf("nst[MuxHandlerFromExec]: 处理器回了 %d 包，老连接（没有 mux2 握手）只能回一包", state.sent)
		case state.sent > 0:
			if !out.Stream() {
				// 老连接只能回一帧，把攒下来的那一帧发出去
				return out.SendLast(state.buf)
			}
			// 流式下每一帧已经发出去了，引擎会补结束帧
			return nil
		case err != nil:
			return err
		}
		return ErrMuxEmptyReply
	}
}

// execMuxState 是给适配器用的"一包请求"内存槽：
// 第一次 getData 给出请求，第二次开始返回 io.EOF，让老的 for 循环处理器自然退出。
type execMuxState struct {
	req    []byte
	got    bool
	out    *MuxOut
	buf    []byte
	sent   int
	remote net.Addr
}

func (s *execMuxState) getData() ([]byte, error) {
	if s.got {
		return nil, io.EOF
	}
	s.got = true
	return s.req, nil
}

func (s *execMuxState) sendData(data []byte) error {
	s.sent++
	if s.out != nil && s.out.Stream() {
		// 对端支持流式：立刻发
		return s.out.Send(data)
	}
	if s.sent > 1 {
		return fmt.Errorf("nst[MuxHandlerFromExec]: 处理器回了第 %d 包，对端不支持流式（没走 mux2 握手）", s.sent)
	}
	s.buf = data
	return nil
}

func (s *execMuxState) remoteAddr() net.Addr { return s.remote }

func (s *execMuxState) setTimeOut(time.Duration) error { return nil }
