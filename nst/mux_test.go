package nst

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// muxEcho 把请求原样加前缀返回；"fail" 返回错误，"panic" 触发 panic
func muxEcho(ctx context.Context, data []byte) ([]byte, error) {
	s := string(data)
	switch s {
	case "fail":
		return nil, errors.New("故意失败")
	case "panic":
		panic("boom")
	case "slow":
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []byte("mux:" + s), nil
}

func newMuxServer(t *testing.T) *Server {
	t.Helper()
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMuxHandler(muxEcho)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMuxBasic(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()

	m, err := DialMux(s.Addr().String(), false, nil)
	if err != nil {
		t.Fatalf("连接 mux 失败: %v", err)
	}
	defer m.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := m.Call(ctx, []byte("hello"))
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if string(resp) != "mux:hello" {
		t.Fatalf("响应 %q", resp)
	}
	if m.Inflight() != 0 {
		t.Fatalf("在途请求应为0，实际 %d", m.Inflight())
	}
}

// 关键用例：一条连接上并发多个请求，响应必须按 msgID 回到各自的调用方
func TestMuxConcurrent(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()

	m, err := DialMux(s.Addr().String(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			payload := fmt.Sprintf("req-%d", i)
			resp, err := m.Call(ctx, []byte(payload))
			if err != nil {
				errs <- err
				return
			}
			if string(resp) != "mux:"+payload {
				errs <- fmt.Errorf("%d 的响应错位: %q", i, resp)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestMuxHandlerError(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()
	m, _ := DialMux(s.Addr().String(), false, nil)
	defer m.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := m.Call(ctx, []byte("fail"))
	if err == nil || strings.Contains(err.Error(), "故意失败") == false {
		t.Fatalf("应拿到服务端错误，实际 %v", err)
	}
	// 出错之后连接还能继续用
	resp, err := m.Call(ctx, []byte("ok"))
	if err != nil || string(resp) != "mux:ok" {
		t.Fatalf("出错后连接不可用: %v %q", err, resp)
	}
}

func TestMuxHandlerPanic(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()
	m, _ := DialMux(s.Addr().String(), false, nil)
	defer m.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := m.Call(ctx, []byte("panic")); err == nil {
		t.Fatal("handler panic 应返回错误")
	}
	if resp, err := m.Call(ctx, []byte("again")); err != nil || string(resp) != "mux:again" {
		t.Fatalf("panic 之后连接应仍可用: %v %q", err, resp)
	}
}

func TestMuxCallTimeout(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()
	m, _ := DialMux(s.Addr().String(), false, nil)
	defer m.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := m.Call(ctx, []byte("slow")); err == nil {
		t.Fatal("超时应报错")
	}
	// 超时的请求要从 pending 里摘掉，迟到的响应不能影响后续调用
	if n := m.Inflight(); n != 0 {
		t.Fatalf("超时后不应有在途请求，实际 %d", n)
	}
	time.Sleep(300 * time.Millisecond)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	if resp, err := m.Call(ctx2, []byte("late")); err != nil || string(resp) != "mux:late" {
		t.Fatalf("迟到响应不应影响后续调用: %v %q", err, resp)
	}
}

func TestMuxServerCloseDisconnects(t *testing.T) {
	s := newMuxServer(t)
	m, err := DialMux(s.Addr().String(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := m.Call(ctx, []byte("x")); err != nil {
		t.Fatal(err)
	}

	s.Close()
	// 服务端断开后，后续调用应很快失败而不是一直挂着
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	if _, err := m.Call(ctx2, []byte("y")); err == nil {
		t.Fatal("服务端关闭后调用应失败")
	}
}

func TestMuxWithoutHandler(t *testing.T) {
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if _, err := DialMux(s.Addr().String(), false, nil); err == nil {
		t.Fatal("服务端没设置 MuxHandler 时应拒绝 mux 连接")
	}
}

func TestMuxTLS(t *testing.T) {
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetTLSConfig(&tls.Config{Certificates: []tls.Certificate{selfSignedCert(t)}})
	s.SetMuxHandler(muxEcho)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m, err := DialMux(s.Addr().String(), true, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("TLS mux 连接失败: %v", err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if resp, err := m.Call(ctx, []byte("tls")); err != nil || string(resp) != "mux:tls" {
		t.Fatalf("%v %q", err, resp)
	}
}

func TestClientOpenMux(t *testing.T) {
	s := newMuxServer(t)
	defer s.Close()
	c, err := NewClient(s.Addr().String(), 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.OpenMux()
	if err != nil {
		t.Fatalf("OpenMux 失败: %v", err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if resp, err := m.Call(ctx, []byte("open")); err != nil || string(resp) != "mux:open" {
		t.Fatalf("%v %q", err, resp)
	}
}
