// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/idcsource/insight00-lib/base"
	"github.com/idcsource/insight00-lib/logs"
)

const defaultServerHandshakeTimeout = 30 * time.Second

// A tcp server
type Server struct {
	execer            ConnExecer            // The Server's connect execution object
	elogs             logs.Logser           // the error log
	port              string                // listen port
	tls               bool                  // if use tls encryption
	tls_config        *tls.Config           // the tls encryption config
	listen            net.Listener          // the tcp listen
	started           atomic.Bool           // if started
	closed            atomic.Bool           // if closed
	mu                sync.Mutex            // protect conns and closed
	conns             map[net.Conn]struct{} // all living connections
	wg                sync.WaitGroup        // wait all handler goroutines
	closeonce         sync.Once
	handshake_timeout time.Duration

	muxHandler         MuxHandler       // 多路复用处理器（显式设置的那个）
	mux_stream_handler MuxStreamHandler // 多路复用流式处理器（可分多次回）
	mux_on             bool             // 是否允许 mux 连接；为 true 且没显式 handler 时自动适配 execer
	muxMaxConcurrent   int              // 单条 mux 连接的最大并发请求数
	muxTimeout         time.Duration    // 单条 mux 请求的处理超时，0 表示不限制

	maxConn int           // 最大并发连接数，0 表示不限制
	connSem chan struct{} // 连接数信号量，nil 表示不限制
}

// Create a new server for tcp
func NewServer(execer ConnExecer, port string, elogs logs.Logser) (s *Server, err error) {
	return NewServerAddr(execer, ":"+port, elogs)
}

// NewServerAddr 用 "host:port" 形式的地址创建服务，port 传 "0" 可用于测试
func NewServerAddr(execer ConnExecer, addr string, elogs logs.Logser) (s *Server, err error) {
	if execer == nil {
		return nil, errors.New("nst[Server]NewServer: execer 不能为 nil")
	}
	ipadrr, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("nst[Server]NewServer: %v", err)
	}
	listens, err := net.ListenTCP("tcp", ipadrr)
	if err != nil {
		return nil, fmt.Errorf("nst[Server]NewServer: %v", err)
	}
	s = &Server{
		execer:            execer,
		elogs:             elogs,
		port:              fmt.Sprint(listens.Addr().(*net.TCPAddr).Port),
		tls:               false,
		listen:            listens,
		conns:             make(map[net.Conn]struct{}),
		closed:            atomic.Bool{},
		handshake_timeout: defaultServerHandshakeTimeout,
		muxMaxConcurrent:  defaultMuxMaxConcurrent,
		muxTimeout:        defaultMuxTimeout,
	}
	s.SetMaxConn(defaultMaxConn)
	s.closed.Store(false)
	return s, nil
}

// Addr 返回实际监听地址（port 传 "0" 时可用它拿到系统分配的端口）
func (s *Server) Addr() net.Addr {
	if s.listen == nil {
		return nil
	}
	return s.listen.Addr()
}

// Port 返回实际监听的端口号
func (s *Server) Port() string {
	return s.port
}

// SetHandshakeTimeout 设置握手/首包的超时时间
func (s *Server) SetHandshakeTimeout(d time.Duration) {
	if d <= 0 {
		d = defaultServerHandshakeTimeout
	}
	s.handshake_timeout = d
}

// SetMaxConn 设置最大并发连接数，<=0 表示不限制。
// 不设上限时，连接洪泛会把每个连接一个协程的开销直接转成内存压力。
func (s *Server) SetMaxConn(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n <= 0 {
		s.maxConn = 0
		s.connSem = nil
		return
	}
	s.maxConn = n
	s.connSem = make(chan struct{}, n)
}

// SetMuxTimeout 设置单条 mux 请求的处理超时，<=0 表示不限制。
// 超时后会给客户端回一个错误帧，避免一个卡住的 handler 拖死整条连接。
func (s *Server) SetMuxTimeout(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d < 0 {
		d = 0
	}
	s.muxTimeout = d
}

// Let the Server to tls encryption
func (s *Server) ToTLS(pem, key string) (err error) {
	pem = base.LocalFile(pem)
	key = base.LocalFile(key)
	cert, err := tls.LoadX509KeyPair(pem, key)
	if err != nil {
		return fmt.Errorf("nst[Server]ToTLS: %v", err)
	}
	s.SetTLSConfig(&tls.Config{Certificates: []tls.Certificate{cert}})
	return nil
}

// SetTLSConfig 直接设置 TLS 配置（可用来要求客户端证书等）
func (s *Server) SetTLSConfig(conf *tls.Config) {
	if conf == nil {
		return
	}
	c := conf.Clone()
	if c.MinVersion == 0 {
		c.MinVersion = tls.VersionTLS12
	}
	s.tls_config = c
	s.tls = true
}

// Serve 在已创建的监听器上运行（由 Start 调用，也可单独使用）
func (s *Server) Serve(listener net.Listener) error {
	if listener == nil {
		listener = s.listen
	}
	if s.closed.Load() {
		return errors.New("nst[Server]Serve: 服务已关闭")
	}
	if listener == nil {
		return errors.New("nst[Server]Serve: 监听器为空")
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			if s.closed.Load() {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			// 监听器被外部关掉了
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			s.logf("nst[Server]listen: %v", err)
			return err
		}
		if !s.acquireConnSlot() {
			s.logf("nst[Server]listen: 并发连接数已达上限 %d，拒绝新连接", s.maxConn)
			_ = conn.Close()
			continue
		}
		s.track(conn)
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.untrack(conn)
			defer s.releaseConnSlot()
			s.doConnect(conn)
		}()
	}
}

// acquireConnSlot 取一个连接名额，没有上限时总是成功
func (s *Server) acquireConnSlot() bool {
	s.mu.Lock()
	sem := s.connSem
	s.mu.Unlock()
	if sem == nil {
		return true
	}
	select {
	case sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) releaseConnSlot() {
	s.mu.Lock()
	sem := s.connSem
	s.mu.Unlock()
	if sem == nil {
		return
	}
	select {
	case <-sem:
	default:
	}
}

// Start the server
func (s *Server) Start() error {
	if s.closed.Load() {
		return errors.New("nst[Server]Start: 服务已关闭")
	}
	if !s.started.CompareAndSwap(false, true) {
		return errors.New("nst[Server]Start: 服务已经在运行")
	}
	go func() {
		if err := s.Serve(nil); err != nil {
			s.logf("nst[Server]Start: %v", err)
		}
	}()
	return nil
}

// Close 关闭服务：关闭监听器、断开所有在途连接，并等待处理协程退出。
// 旧实现只把 closed 置 true，Accept 会一直阻塞，端口也不会释放。
func (s *Server) Close() (err error) {
	s.closeonce.Do(func() {
		s.closed.Store(true)
		s.mu.Lock()
		if s.listen != nil {
			if e := s.listen.Close(); e != nil {
				err = e
			}
		}
		for conn := range s.conns {
			conn.Close()
		}
		s.mu.Unlock()
	})
	s.wg.Wait()
	return
}

func (s *Server) track(conn net.Conn) {
	s.mu.Lock()
	if s.conns == nil {
		s.conns = make(map[net.Conn]struct{})
	}
	s.conns[conn] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) untrack(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

func (s *Server) logf(format string, args ...interface{}) {
	if s.elogs == nil {
		return
	}
	_ = logs.WriteLogEntry(s.elogs, logs.LOG_LEVEL_INFO, fmt.Sprintf(format, args...), nil)
}

// logErr 记录错误，EOF 这种对端正常断开的情况不记
func (s *Server) logErr(prefix string, err error) {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return
	}
	if s.elogs == nil {
		return
	}
	_ = logs.WriteLogEntry(s.elogs, logs.LOG_LEVEL_ERROR, prefix, map[string]interface{}{"err": err.Error()})
}

func (s *Server) doConnect(raw net.Conn) {
	// 连接最终一定会被关闭，旧实现多条失败分支都直接 return 没有关闭，
	// 会漏掉 fd 并让对端一直挂着
	defer func() {
		if r := recover(); r != nil {
			s.logf("nst[Server]doConnect panic: %v", r)
		}
		raw.Close()
	}()

	var trans *Transmission
	if s.tls == false {
		trans = NewTransmission(raw)
	} else {
		tls_conn := tls.Server(raw, s.tls_config)
		if err := raw.SetDeadline(time.Now().Add(s.handshake_timeout)); err != nil {
			s.logErr("nst[Server]doConnect", err)
		}
		if err := tls_conn.Handshake(); err != nil {
			s.logErr("nst[Server]doConnect TLS 握手失败", err)
			return
		}
		// 握手完成后取消超时，长连接不应该被这一个 deadline 卡死
		if err := raw.SetDeadline(time.Time{}); err != nil {
			s.logErr("nst[Server]doConnect", err)
		}
		trans = NewTransmissionTLS(tls_conn)
	}

	conn_exec := NewConnExec(trans)
	// get the stat SEND_STAT_CONN_LONG or SEND_STAT_CONN_SHORT
	if err := raw.SetReadDeadline(time.Now().Add(s.handshake_timeout)); err != nil {
		s.logErr("nst[Server]doConnect", err)
	}
	stat, err := conn_exec.Transmission.GetStat()
	if err != nil {
		s.logErr("nst[Server]doConnect", err)
		return
	}
	if err = raw.SetReadDeadline(time.Time{}); err != nil {
		s.logErr("nst[Server]doConnect", err)
	}

	switch SendStat(stat) {
	case SEND_STAT_CONN_SHORT:
		if err := trans.SendStat(uint8(SEND_STAT_OK)); err != nil {
			s.logErr("nst[Server]doConnect", err)
			return
		}
		s.doShortConn(conn_exec)
	case SEND_STAT_CONN_LONG:
		if err := trans.SendStat(uint8(SEND_STAT_OK)); err != nil {
			s.logErr("nst[Server]doConnect", err)
			return
		}
		s.doLongConn(conn_exec)
	case SEND_STAT_CONN_MUX:
		s.doMuxConn(conn_exec, false)
	case SEND_STAT_CONN_MUX2:
		s.doMuxConn(conn_exec, true)
	default:
		s.logf("nst[Server]doConnect: 未知的连接类型 %d，只接受 SEND_STAT_CONN_SHORT、SEND_STAT_CONN_LONG、SEND_STAT_CONN_MUX 或 SEND_STAT_CONN_MUX2", stat)
		// 旧实现在这里回了 NOT_OK 却不关连接，对端会一直等
		if err := trans.SendStat(uint8(SEND_STAT_NOT_OK)); err != nil {
			s.logErr("nst[Server]doConnect", err)
		}
	}
}

// short connection
func (s *Server) doShortConn(ce *ConnExec) {
	ce.SetShort()
	if _, err := s.execer.NSTexec(ce); err != nil {
		s.logErr("nst[Server]doShortConn", err)
	}
}

// long connection
func (s *Server) doLongConn(ce *ConnExec) {
	ce.SetLong()
	for {
		if s.closed.Load() {
			return
		}
		// get the stat SEND_STAT_DATA_GOON or SEND_STAT_CONN_CLOSE
		stat, err := ce.Transmission.GetStat()
		if err != nil {
			s.logErr("nst[Server]doLongConn", err)
			return
		}
		switch SendStat(stat) {
		case SEND_STAT_DATA_GOON:
			if err := ce.Transmission.SendStat(uint8(SEND_STAT_NOT_OK)); err != nil {
				s.logErr("nst[Server]doLongConn", err)
				return
			}
			if _, err := s.execer.NSTexec(ce); err != nil {
				// 旧实现在这里 fmt.Println() 打了个空白行，错误被完全吞掉
				s.logErr("nst[Server]doLongConn 处理出错", err)
			}
		case SEND_STAT_CONN_CLOSE:
			_ = ce.Transmission.SendStat(uint8(SEND_STAT_NOT_OK))
			ce.Transmission.Close()
			return
		default:
			s.logf("nst[Server]doLongConn: 未知的指令 %d，只接受 SEND_STAT_DATA_GOON 或 SEND_STAT_CONN_CLOSE", stat)
			if err := ce.Transmission.SendStat(uint8(SEND_STAT_NOT_OK)); err != nil {
				s.logErr("nst[Server]doLongConn", err)
				return
			}
		}
	}
}
