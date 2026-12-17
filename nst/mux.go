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
	"sync/atomic"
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
//	status uint8   0=成功，1=处理出错（此时 payload 是错误文本）
//	length uint64  payload 长度
//	payload []byte
//
// mux 是一条独立的新连接类型（握手时发 SEND_STAT_CONN_MUX），
// 旧客户端、旧服务端完全不受影响。

const (
	muxStatusOK    uint8 = 0
	muxStatusError uint8 = 1

	defaultMuxMaxConcurrent = 64
	// 单条 mux 请求的默认处理超时
	defaultMuxTimeout = 30 * time.Second
	// 默认的最大并发连接数
	defaultMaxConn = 512
)

// MuxHandler 服务端处理一个 mux 请求。
// data 是客户端发来的原始负载，返回的内容会作为响应回给客户端；
// 返回 error 时会把错误文本回给客户端，客户端的 Call 会拿到这个 error。
type MuxHandler func(ctx context.Context, data []byte) ([]byte, error)

// SetMuxHandler 设置多路复用处理器。设置之后客户端才可以用 mux 模式连接。
func (s *Server) SetMuxHandler(h MuxHandler) {
	s.mu.Lock()
	s.muxHandler = h
	s.mu.Unlock()
}

// SetMuxMaxConcurrent 设置单条 mux 连接上同时处理的最大请求数，默认 64
func (s *Server) SetMuxMaxConcurrent(n int) {
	if n <= 0 {
		n = defaultMuxMaxConcurrent
	}
	s.mu.Lock()
	s.muxMaxConcurrent = n
	s.mu.Unlock()
}

func (s *Server) muxConfig() (MuxHandler, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.muxMaxConcurrent
	if n <= 0 {
		n = defaultMuxMaxConcurrent
	}
	return s.muxHandler, n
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

// doMuxConn 服务端 mux 连接的主循环
func (s *Server) doMuxConn(ce *ConnExec) {
	handler, maxc := s.muxConfig()
	if handler == nil {
		_ = ce.Transmission.SendStat(uint8(SEND_STAT_NOT_OK))
		s.logf("nst[Server]doMuxConn: 客户端请求 mux 模式，但服务端没有设置 MuxHandler")
		return
	}
	if err := ce.Transmission.SendStat(uint8(SEND_STAT_OK)); err != nil {
		s.logErr("nst[Server]doMuxConn", err)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	w := &muxWriter{trans: ce.Transmission}
	sem := make(chan struct{}, maxc)
	var wg sync.WaitGroup

	for {
		id, status, data, err := readMuxFrame(ce.Transmission)
		if err != nil {
			if s.closed.Load() == false {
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
			// 一个请求只允许回一次帧：超时先回，handler 晚到的结果丢弃。
			var finished atomic.Bool
			reply := func(status uint8, payload []byte) {
				if finished.CompareAndSwap(false, true) == false {
					return
				}
				if e := writeMuxFrame(w, id, status, payload); e != nil {
					s.logErr("nst[Server]doMuxConn 回写出错", e)
				}
			}
			defer func() {
				if r := recover(); r != nil {
					s.logf("nst[Server]mux handler panic: %v", r)
					reply(muxStatusError, []byte(fmt.Sprint("handler panic")))
				}
			}()

			timeout := s.muxTimeoutValue()
			if timeout <= 0 {
				resp, herr := handler(ctx, data)
				if herr != nil {
					reply(muxStatusError, []byte(herr.Error()))
					return
				}
				reply(muxStatusOK, resp)
				return
			}

			type result struct {
				resp []byte
				err  error
			}
			done := make(chan result, 1)
			go func() {
				defer func() {
					if r := recover(); r != nil {
						s.logf("nst[Server]mux handler panic: %v", r)
						done <- result{err: fmt.Errorf("handler panic: %v", r)}
					}
				}()
				resp, herr := handler(ctx, data)
				done <- result{resp: resp, err: herr}
			}()
			select {
			case r := <-done:
				if r.err != nil {
					reply(muxStatusError, []byte(r.err.Error()))
					return
				}
				reply(muxStatusOK, r.resp)
			case <-time.After(timeout):
				reply(muxStatusError, []byte("mux handler timeout"))
			case <-ctx.Done():
				reply(muxStatusError, []byte("mux connection closed"))
			}
		}(id, data)
	}
	wg.Wait()
}

// MuxClient 客户端的多路复用连接
type MuxClient struct {
	trans   *Transmission
	write   *muxWriter
	addr    string
	mu      sync.Mutex
	nextID  uint32
	pending map[uint32]chan muxResult
	closed  bool
	done    chan struct{}
	err     error // 连接级错误，done 关闭后有效
	once    sync.Once
	wg      sync.WaitGroup
}

type muxResult struct {
	data []byte
	err  error
}

// DialMux 建立一条 mux 连接。
// addr 是 "host:port"；iftls 为 true 时会做 TLS 握手，conf 为 nil 时按系统根证书校验证书。
func DialMux(addr string, iftls bool, conf *tls.Config) (m *MuxClient, err error) {
	return dialMux(addr, iftls, conf, defaultDialTimeout, defaultHandshakeTimeout)
}

func dialMux(addr string, iftls bool, conf *tls.Config, dialTimeout, handshakeTimeout time.Duration) (m *MuxClient, err error) {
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

	if err = trans.SendStat(uint8(SEND_STAT_CONN_MUX)); err != nil {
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
		return nil, errors.New("nst[DialMux]: 服务端不支持多路复用")
	}
	if err = trans.SetTimeOut(0); err != nil {
		trans.Close()
		return nil, err
	}

	m = &MuxClient{
		trans:   trans,
		write:   &muxWriter{trans: trans},
		addr:    addr,
		pending: make(map[uint32]chan muxResult),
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

// readLoop 收响应并按 msgID 派发
func (m *MuxClient) readLoop() {
	defer m.wg.Done()
	for {
		id, status, data, err := readMuxFrame(m.trans)
		if err != nil {
			m.fail(err)
			return
		}
		m.mu.Lock()
		ch, ok := m.pending[id]
		if ok {
			delete(m.pending, id)
		}
		m.mu.Unlock()
		if ok == false {
			// 超时之后才回来的响应，丢弃即可
			continue
		}
		if status != muxStatusOK {
			ch <- muxResult{err: fmt.Errorf("nst[MuxClient]: 服务端返回错误: %s", string(data))}
		} else {
			ch <- muxResult{data: data}
		}
	}
}

// fail 连接断了：唤醒所有等待者
func (m *MuxClient) fail(err error) {
	m.once.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.err = err
		pending := m.pending
		m.pending = make(map[uint32]chan muxResult)
		m.mu.Unlock()
		for _, ch := range pending {
			ch <- muxResult{err: err}
		}
		close(m.done)
	})
}

// Call 发一个请求并等响应，ctx 用于超时/取消
func (m *MuxClient) Call(ctx context.Context, data []byte) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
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
	ch := make(chan muxResult, 1)
	m.pending[id] = ch
	m.mu.Unlock()

	if err := writeMuxFrame(m.write, id, muxStatusOK, data); err != nil {
		m.remove(id)
		m.fail(err)
		return nil, fmt.Errorf("nst[MuxClient] 发送失败: %v", err)
	}

	select {
	case r := <-ch:
		return r.data, r.err
	case <-ctx.Done():
		m.remove(id)
		return nil, fmt.Errorf("nst[MuxClient] 请求 %d 超时或被取消: %v", id, ctx.Err())
	case <-m.done:
		m.remove(id)
		return nil, fmt.Errorf("nst[MuxClient]: 连接已关闭: %v", m.err)
	}
}

func (m *MuxClient) remove(id uint32) {
	m.mu.Lock()
	delete(m.pending, id)
	m.mu.Unlock()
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
