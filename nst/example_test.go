// nst 包的可运行示例：`go test -run Example -v ./nst`。
// 示例都监听 127.0.0.1:0（系统分配端口），跑完立刻关闭，可以同时跑多个。
package nst_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/idcsource/insight00-lib/nst"
)

// echoExec 是最小业务：收到什么，前面加个前缀发回去。
type echoExec struct{}

func (e *echoExec) NSTexec(ce *nst.ConnExec) (nst.SendStat, error) {
	data, err := ce.GetData()
	if err != nil {
		return nst.SEND_STAT_NOT_OK, err
	}
	return nst.SEND_STAT_OK, ce.SendData(append([]byte("echo:"), data...))
}

// 短连接：一次请求一条连接，发完就还回去。
func ExampleNewServer() {
	s, err := nst.NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	fmt.Println(err)
	defer s.Close()

	_ = s.Start()
	fmt.Println(s.Addr().String() != "")

	c, err := nst.NewClient(s.Addr().String(), 4, false)
	fmt.Println(err)
	defer c.Close()

	cc, err := c.OpenConnect()
	fmt.Println(err)

	out, err := cc.SendAndReturn([]byte("hello"))
	fmt.Println(string(out), err)

	_ = cc.Close()
	fmt.Println(c.NowCount()) // 短连接关闭后计数归零

	// Output:
	// <nil>
	// true
	// <nil>
	// <nil>
	// echo:hello <nil>
	// 0
}

// 长连接：连接复用，适合高频小包。Close 只是还回池子，不是断开。
func ExampleNewClientL() {
	s, _ := nst.NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	defer s.Close()
	_ = s.Start()

	c, err := nst.NewClientL(s.Addr().String(), 2, false)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer c.Close()

	for i := 0; i < 3; i++ {
		cc, err := c.OpenConnect()
		if err != nil {
			fmt.Println(err)
			return
		}
		out, _ := cc.SendAndReturn([]byte("x"))
		fmt.Printf("%d %s %d\n", i, out, c.NowCount())
		_ = cc.Close()
	}

	// Output:
	// 0 echo:x 1
	// 1 echo:x 1
	// 2 echo:x 1
}

// 传结构体：SendStruct/GetStruct 内部用 gob，收发双方用同一种类型即可。
func ExampleConnExec_SendStruct() {
	s, _ := nst.NewServerAddr(&structExec{}, "127.0.0.1:0", nil)
	defer s.Close()
	_ = s.Start()

	c, _ := nst.NewClient(s.Addr().String(), 2, false)
	defer c.Close()

	cc, err := c.OpenConnect()
	fmt.Println(err)

	err = cc.SendStruct(packet{ID: 7, Name: "seven"})
	fmt.Println(err)

	var got packet
	err = cc.GetStruct(&got)
	fmt.Println(err, got.ID, got.Name)

	_ = cc.Close()

	// Output:
	// <nil>
	// <nil>
	// <nil> 7 SEVEN
}

// packet 是收发双方共用的结构体。
type packet struct {
	ID   int64
	Name string
}

// structExec 演示服务端怎么读一个结构体、改一改发回去。
type structExec struct{}

func (s *structExec) NSTexec(ce *nst.ConnExec) (nst.SendStat, error) {
	var in packet
	if err := ce.GetStruct(&in); err != nil {
		return nst.SEND_STAT_NOT_OK, err
	}
	in.Name = strings.ToUpper(in.Name)
	return nst.SEND_STAT_OK, ce.SendStruct(in)
}

// 多路复用：一条 TCP 连接上并发多个请求，按 msgID 派发回各自的调用方。
func ExampleServer_SetMuxHandler() {
	s, _ := nst.NewServerAddr(&echoExec{}, "127.0.0.1:0", nil)
	defer s.Close()

	s.SetMuxHandler(func(ctx context.Context, data []byte) ([]byte, error) {
		return append([]byte("mux:"), data...), nil
	})
	s.SetMuxMaxConcurrent(16)
	s.SetMuxTimeout(2 * time.Second)
	_ = s.Start()

	c, _ := nst.NewClient(s.Addr().String(), 2, false)
	defer c.Close()

	m, err := c.OpenMux()
	fmt.Println(err)
	defer m.Close()

	out, err := m.Call(context.Background(), []byte("hi"))
	fmt.Println(string(out), err)
	fmt.Println(m.Inflight())

	// Output:
	// <nil>
	// mux:hi <nil>
	// 0
}
