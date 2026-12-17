package nst

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net"
	"testing"
	"time"
)

type echoExec struct {
	shortCount chan struct{}
}

func (e *echoExec) NSTexec(ce *ConnExec) (SendStat, error) {
	data, err := ce.GetData()
	if err != nil {
		return SEND_STAT_NOT_OK, err
	}
	if e.shortCount != nil && ce.Long() == false {
		e.shortCount <- struct{}{}
	}
	return SEND_STAT_OK, ce.SendData(append([]byte("echo:"), data...))
}

func newServer(t *testing.T, exec ConnExecer) *Server {
	t.Helper()
	s, err := NewServerAddr(exec, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("创建服务失败: %v", err)
	}
	if err := s.Start(); err != nil {
		t.Fatalf("启动服务失败: %v", err)
	}
	return s
}

func TestShortConnect(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()

	c, err := NewClient(s.Addr().String(), 4, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatalf("打开连接失败: %v", err)
	}
	ret, err := cc.SendAndReturn([]byte("hello"))
	if err != nil {
		t.Fatalf("收发失败: %v", err)
	}
	if string(ret) != "echo:hello" {
		t.Fatalf("返回 %q", ret)
	}
	if err := cc.Close(); err != nil {
		t.Fatalf("关闭连接失败: %v", err)
	}
	if n := c.NowCount(); n != 0 {
		t.Fatalf("短连接关闭后计数应为0，实际 %d", n)
	}
}

func TestLongConnectReuse(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	for i := 0; i < 3; i++ {
		cc, err := c.OpenConnect()
		if err != nil {
			t.Fatalf("第%d次打开失败: %v", i, err)
		}
		ret, err := cc.SendAndReturn([]byte("x"))
		if err != nil {
			t.Fatalf("第%d次收发失败: %v", i, err)
		}
		if string(ret) != "echo:x" {
			t.Fatalf("第%d次返回 %q", i, ret)
		}
		// 长连接 Close 只是还给池子
		cc.Close()
		if n := c.NowCount(); n != 1 {
			t.Fatalf("长连接应复用同一条，实际数量 %d", n)
		}
	}
}

func TestMaxConnectLimit(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()

	c, _ := NewClient(s.Addr().String(), 1, false)
	defer c.Close()

	cc1, err := c.OpenConnect()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.OpenConnect(); !errors.Is(err, ErrTooManyConnect) {
		t.Fatalf("超过上限应返回 ErrTooManyConnect，实际 %v", err)
	}
	cc1.Close()
	// 名额还回来之后应该又能连
	cc2, err := c.OpenConnect()
	if err != nil {
		t.Fatalf("归还名额后应能连接: %v", err)
	}
	cc2.Close()
}

func TestServerCloseReleasePort(t *testing.T) {
	s := newServer(t, &echoExec{})
	addr := s.Addr().String()

	// 先建一条长连接，验证 Close 不会卡住
	c, _ := NewClientL(addr, 1, false)
	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = cc

	done := make(chan struct{})
	go func() {
		s.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Server.Close 卡住了")
	}

	// 端口应该已经释放
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("端口未释放: %v", err)
	}
	l.Close()
}

func TestServerUnknownStat(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()

	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte{uint8(SEND_STAT_NORMAL_DATA)}); err != nil {
		t.Fatal(err)
	}
	tr := NewTransmission(conn)
	stat, err := tr.GetStat()
	if err != nil {
		t.Fatalf("应收到 NOT_OK，实际错误 %v", err)
	}
	if SendStat(stat) != SEND_STAT_NOT_OK {
		t.Fatalf("应收到 NOT_OK，实际 %d", stat)
	}
	// 服务端在回 NOT_OK 之后应该关闭连接
	buf := make([]byte, 1)
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("服务端回复 NOT_OK 后应关闭连接")
	}
}

func TestTransmissionHugeLength(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	tr := NewTransmission(a)
	tr.SetMaxDataLen(1024)
	go func() {
		bad := make([]byte, 8)
		binary.BigEndian.PutUint64(bad, 1<<40)
		b.Write(bad)
	}()
	if _, err := tr.GetLen(); err == nil {
		t.Fatal("超大长度应被拒绝")
	}
}

func TestTransmissionGetVerOnClosed(t *testing.T) {
	a, b := net.Pipe()
	tr := NewTransmission(a)
	b.Close()
	// 旧实现这里会 BytesToUint32(nil) panic
	if _, err := tr.GetVer(); err == nil {
		t.Fatal("连接关闭时应返回错误")
	}
	if _, err := tr.GetStat(); err == nil {
		t.Fatal("连接关闭时应返回错误")
	}
	if _, err := tr.GetData(); err == nil {
		t.Fatal("连接关闭时应返回错误")
	}
	a.Close()
	if err := tr.Close(); err != nil {
		t.Fatalf("重复关闭应无害: %v", err)
	}
	if err := tr.Close(); err != nil {
		t.Fatalf("重复关闭应无害: %v", err)
	}
}

type shortWriter struct {
	buf bytes.Buffer
}

func (s *shortWriter) Read(p []byte) (int, error)         { return 0, io.EOF }
func (s *shortWriter) Close() error                       { return nil }
func (s *shortWriter) LocalAddr() net.Addr                { return &net.TCPAddr{} }
func (s *shortWriter) RemoteAddr() net.Addr               { return &net.TCPAddr{} }
func (s *shortWriter) SetDeadline(t time.Time) error      { return nil }
func (s *shortWriter) SetReadDeadline(t time.Time) error  { return nil }
func (s *shortWriter) SetWriteDeadline(t time.Time) error { return nil }
func (s *shortWriter) Write(p []byte) (int, error) {
	// 每次只写一个字节，模拟 TCP 分片
	if len(p) == 0 {
		return 0, nil
	}
	s.buf.Write(p[:1])
	return 1, nil
}

func TestSendBytesHandlesShortWrite(t *testing.T) {
	w := &shortWriter{}
	tr := NewTransmission(w)
	if err := tr.SendData([]byte("abcdef")); err != nil {
		t.Fatal(err)
	}
	got := w.buf.Bytes()
	if len(got) != 8+6 {
		t.Fatalf("应写全 %d 字节，实际 %d", 8+6, len(got))
	}
	if binary.BigEndian.Uint64(got[:8]) != 6 || string(got[8:]) != "abcdef" {
		t.Fatalf("写入内容不对: %v", got)
	}
}

func selfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestTLSConnect(t *testing.T) {
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetTLSConfig(&tls.Config{Certificates: []tls.Certificate{selfSignedCert(t)}})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	c, _ := NewClient(s.Addr().String(), 2, true)
	c.SetTLSConfig(&tls.Config{InsecureSkipVerify: true})
	defer c.Close()
	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatalf("TLS 连接失败: %v", err)
	}
	defer cc.Close()
	ret, err := cc.SendAndReturn([]byte("tls"))
	if err != nil {
		t.Fatalf("TLS 收发失败: %v", err)
	}
	if string(ret) != "echo:tls" {
		t.Fatalf("返回 %q", ret)
	}
}

func TestServerStartTwice(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()
	if err := s.Start(); err == nil {
		t.Fatal("重复 Start 应报错")
	}
}

func TestClientCloseIdempotent(t *testing.T) {
	s := newServer(t, &echoExec{})
	defer s.Close()
	c, _ := NewClientL(s.Addr().String(), 2, false)
	if _, err := c.OpenConnect(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		c.Close()
		c.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Client.Close 卡住")
	}
	if _, err := c.OpenConnect(); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("关闭后再连接应返回 ErrClientClosed，实际 %v", err)
	}
}
