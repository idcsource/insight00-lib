package nst

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// 连接数达到上限后，新连接应被立刻关掉，而不是无限收
func TestMaxConnRejectsExtra(t *testing.T) {
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMaxConn(2)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	addr := s.Addr().String()
	c1, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	// 给两个名额一点时间被服务端 Accept 掉
	time.Sleep(100 * time.Millisecond)

	// 两个名额被占满，第三个连接应该被服务端直接关闭
	c3, err := net.Dial("tcp", addr)
	if err != nil {
		return // 连不上也算符合预期
	}
	defer c3.Close()
	_ = c3.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 16)
	if _, err := c3.Read(buf); err == nil {
		t.Fatalf("超出连接上限的连接不应还能收发数据")
	}
}

// mux handler 卡住时，应按超时回错误帧，而不是把整条连接拖死
func TestMuxHandlerTimeout(t *testing.T) {
	s, err := NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMuxHandler(func(ctx context.Context, data []byte) ([]byte, error) {
		if string(data) == "block" {
			time.Sleep(5 * time.Second)
			return []byte("late"), nil
		}
		return []byte("mux:" + string(data)), nil
	})
	s.SetMuxTimeout(200 * time.Millisecond)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m, err := DialMux(s.Addr().String(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	_, err = m.Call(ctx, []byte("block"))
	if err == nil {
		t.Fatalf("超时的 handler 应返回错误")
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("错误信息应说明超时，实际: %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("超时没有及时生效，耗时 %v", d)
	}

	// 一个请求超时不应该影响同一条连接上的后续请求
	resp, err := m.Call(ctx, []byte("ok"))
	if err != nil {
		t.Fatalf("超时后的正常请求失败: %v", err)
	}
	if string(resp) != "mux:ok" {
		t.Fatalf("响应异常: %q", string(resp))
	}
}
