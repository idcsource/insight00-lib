// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/idcsource/insight00-lib/iendecode"
)

// ---------- 给测试用的一问一答业务 ----------

type autoReq struct {
	Seq   int
	Sleep time.Duration
}

type autoResp struct {
	Seq    int
	Remote string
}

// autoExec 是最普通的老写法：一次 NSTexec 收一包、回一包。
// 它会被 MuxHandlerFromExec 适配到 mux 上，所以同一份代码要能在两种模式下都跑通。
type autoExec struct {
	mu    sync.Mutex
	seen  []string
	multi bool // 故意回两包，用来验证适配器会拒绝
}

func (e *autoExec) NSTexec(ce *ConnExec) (SendStat, error) {
	var req autoReq
	if err := ce.GetStruct(&req); err != nil {
		return SEND_STAT_NOT_OK, fmt.Errorf("读请求失败: %w", err)
	}
	if req.Sleep > 0 {
		time.Sleep(req.Sleep)
	}
	remote := ""
	if addr := ce.RemoteAddr(); addr != nil {
		remote = addr.String()
		e.mu.Lock()
		e.seen = append(e.seen, remote)
		e.mu.Unlock()
	}
	if e.multi {
		if err := ce.SendStruct(autoResp{Seq: req.Seq, Remote: remote}); err != nil {
			return SEND_STAT_NOT_OK, err
		}
	}
	return SEND_STAT_OK, ce.SendStruct(autoResp{Seq: req.Seq, Remote: remote})
}

func startAutoServer(t *testing.T, execer *autoExec, muxOn bool) *Server {
	t.Helper()
	s, err := NewServerAddr(execer, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("起服务端失败: %v", err)
	}
	if muxOn {
		s.SetMux(true)
	}
	if err := s.Start(); err != nil {
		_ = s.Close()
		t.Fatalf("监听失败: %v", err)
	}
	return s
}

// ---------- 1. 老写法原样跑在 mux 上 ----------

func TestMuxAutoOneByOne(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)
	if !c.Mux() {
		t.Fatal("SetMux(true) 之后 Mux() 应该为 true")
	}

	for i := 0; i < 5; i++ {
		cc, err := c.OpenConnect()
		if err != nil {
			t.Fatalf("第 %d 次 OpenConnect 失败: %v", i, err)
		}
		if err := cc.SendStruct(autoReq{Seq: i}); err != nil {
			t.Fatalf("第 %d 次发送失败: %v", i, err)
		}
		var resp autoResp
		if err := cc.GetStruct(&resp); err != nil {
			t.Fatalf("第 %d 次接收失败: %v", i, err)
		}
		if resp.Seq != i {
			t.Fatalf("第 %d 次拿到的是 %d", i, resp.Seq)
		}
		if resp.Remote == "" {
			t.Fatal("处理器里拿不到对端地址，RemoteAddr 在 mux 适配下必须仍然有效")
		}
		_ = cc.Close()
	}
	// max_count = 1，五轮下来应该只有一条 TCP
	if n := c.NowCount(); n != 1 {
		t.Fatalf("mux 模式下五轮问答应该只占 1 条 TCP，实际 %d", n)
	}
}

// ---------- 2. 并发不串包 ----------

func TestMuxAutoConcurrent(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)

	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cc, err := c.OpenConnect()
			if err != nil {
				errs <- err
				return
			}
			defer cc.Close()
			if err := cc.SendStruct(autoReq{Seq: i, Sleep: 2 * time.Millisecond}); err != nil {
				errs <- err
				return
			}
			var resp autoResp
			if err := cc.GetStruct(&resp); err != nil {
				errs <- err
				return
			}
			if resp.Seq != i {
				errs <- fmt.Errorf("请求 %d 收到了 %d 的应答", i, resp.Seq)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := c.NowCount(); n != 1 {
		t.Fatalf("并发 40 个请求应该共用 1 条 TCP，实际 %d", n)
	}
}

// ---------- 3. 流水线：连发三个再连收三个 ----------

func TestMuxAutoPipeline(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)

	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()

	// 故意让第一个请求最慢，验证顺序是按发送顺序取，不是按完成顺序
	for _, i := range []int{0, 1, 2} {
		sleep := time.Duration(3-i) * 10 * time.Millisecond
		if err := cc.SendStruct(autoReq{Seq: i, Sleep: sleep}); err != nil {
			t.Fatalf("发第 %d 个失败: %v", i, err)
		}
	}
	for i := 0; i < 3; i++ {
		var resp autoResp
		if err := cc.GetStruct(&resp); err != nil {
			t.Fatalf("收第 %d 个失败: %v", i, err)
		}
		if resp.Seq != i {
			t.Fatalf("第 %d 个取回来的是 %d，先进先出被破坏了", i, resp.Seq)
		}
	}
	if _, err := cc.GetData(); !errors.Is(err, ErrMuxNoPending) {
		t.Fatalf("多取一次应该报 ErrMuxNoPending，实际 %v", err)
	}
}

// ---------- 4. 两端配置不一致 ----------

func TestMuxAutoServerOff(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, false) // 服务端没开 mux
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)

	if _, err := c.OpenConnect(); err == nil {
		t.Fatal("服务端没开 mux，客户端开 mux 应该连不上")
	} else if !errors.Is(err, ErrConnectNotOK) {
		t.Fatalf("应该是 ErrConnectNotOK，实际 %v", err)
	}
}

func TestMuxAutoNeedLongClient(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	c, err := NewClient(s.Addr().String(), 1, false) // 短连接客户端
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)

	if _, err := c.OpenConnect(); !errors.Is(err, ErrMuxNeedLong) {
		t.Fatalf("短连接客户端开 mux 应该报 ErrMuxNeedLong，实际 %v", err)
	}
}

// ---------- 5. 一次请求回多包：mux2 收到两帧，老握手只允许一帧 ----------

func TestMuxAutoMultiFrame(t *testing.T) {
	execer := &autoExec{multi: true}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetMux(true)

	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()

	if err := cc.SendStruct(autoReq{Seq: 1}); err != nil {
		t.Fatal(err)
	}
	var first, second autoResp
	if err := cc.GetStruct(&first); err != nil {
		t.Fatalf("第一帧应该能取到: %v", err)
	}
	if err := cc.GetStruct(&second); err != nil {
		t.Fatalf("第二帧应该能取到: %v", err)
	}
	if first.Seq != 1 || second.Seq != 1 {
		t.Fatalf("两帧内容不对: %+v %+v", first, second)
	}
	if _, err := cc.GetData(); !errors.Is(err, ErrMuxNoPending) {
		t.Fatalf("两帧取完之后应该报 ErrMuxNoPending，实际 %v", err)
	}
}

// 强制用老握手（v1）连上来时，适配器只允许回一帧，第二包要报错
func TestMuxAutoV1MultiReplyRejected(t *testing.T) {
	execer := &autoExec{multi: true}
	s := startAutoServer(t, execer, true)
	defer s.Close()

	m, err := dialMuxVersion(s.Addr().String(), false, nil, defaultDialTimeout, defaultHandshakeTimeout, uint8(SEND_STAT_CONN_MUX))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.Stream() {
		t.Fatal("强制 v1 握手后不该是流式连接")
	}

	payload, err := iendecode.StructGobBytes(autoReq{Seq: 1})
	if err != nil {
		t.Fatal(err)
	}
	err = m.CallStream(nil, payload, func([]byte) error { return nil })
	if err == nil {
		t.Fatal("老握手下一个请求回两包，应该报错")
	}
	if !containsAll(err.Error(), "只能回一包") {
		t.Fatalf("错误信息应该说明老连接只能回一包，实际 %v", err)
	}
}

// ---------- 6. 不开 mux 时行为完全不变 ----------

func TestMuxOffKeepOldWay(t *testing.T) {
	execer := &autoExec{}
	s := startAutoServer(t, execer, true) // 服务端开着 mux，但客户端不开
	defer s.Close()

	c, err := NewClientL(s.Addr().String(), 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	cc, err := c.OpenConnect()
	if err != nil {
		t.Fatalf("客户端没开 mux 时应该照旧走长连接: %v", err)
	}
	defer cc.Close()
	if err := cc.SendStruct(autoReq{Seq: 7}); err != nil {
		t.Fatal(err)
	}
	var resp autoResp
	if err := cc.GetStruct(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Seq != 7 {
		t.Fatalf("拿到 %d", resp.Seq)
	}
}

func containsAll(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// ---------- 7. 流式处理器：一个请求分多次回 ----------

func TestMuxStreamHandler(t *testing.T) {
	s, err := NewServerAddr(&autoExec{}, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMuxStreamHandler(func(ctx context.Context, data []byte, out *MuxOut) error {
		for i := 0; i < 3; i++ {
			if err := out.Send([]byte(fmt.Sprintf("chunk-%d", i))); err != nil {
				return err
			}
		}
		return nil
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m, err := DialMux(s.Addr().String(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if !m.Stream() {
		t.Fatal("新版客户端应该走 mux2 握手")
	}

	var got []string
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.CallStream(ctx, []byte("hi"), func(b []byte) error {
		got = append(got, string(b))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "chunk-0" || got[2] != "chunk-2" {
		t.Fatalf("应该按顺序收到三帧，实际 %v", got)
	}

	// Call 只取第一帧
	first, err := m.Call(ctx, []byte("hi"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != "chunk-0" {
		t.Fatalf("Call 应该只取第一帧，实际 %q", first)
	}
}
