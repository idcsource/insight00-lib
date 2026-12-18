// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"
)

// barrierFloor 把请求头里的值写回响应，并在写之前等两个请求都到齐。
// 控制器本身不保存请求级状态，只用 Floor 里的 W/R —— 这正是并发时
// 最容易被串号的地方：共享实例的话，后一个 InitHTTP 会覆盖前一个的 W。
type barrierFloor struct {
	Floor
	arrived chan struct{}
	gate    chan struct{}
}

func (f *barrierFloor) ExecHTTP() {
	tag := f.R.Header.Get("X-Tag")
	f.arrived <- struct{}{}
	<-f.gate
	fmt.Fprint(f.W, tag)
}

// 两个请求同时命中同一节点时，各自的响应必须回到各自的连接。
// 修复前（控制器是挂在节点上的单例）会出现响应串号：一个连接拿到空响应，
// 另一个拿到别人的内容。
func TestServeHTTPFloorIsolation(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	w.InitRouter(&barrierFloor{
		arrived: make(chan struct{}, 2),
		gate:    make(chan struct{}),
	}, nil)
	base := startWeb(t, w)
	defer w.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup
	results := make([]string, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodGet, base+"/", nil)
			if err != nil {
				errs[idx] = err
				return
			}
			req.Header.Set("X-Tag", fmt.Sprintf("tag-%d", idx))
			resp, err := client.Do(req)
			if err != nil {
				errs[idx] = err
				return
			}
			defer resp.Body.Close()
			buf := make([]byte, 64)
			n, _ := resp.Body.Read(buf)
			results[idx] = string(buf[:n])
		}(i)
	}

	for i := 0; i < 2; i++ {
		select {
		case <-barrierArrived(w):
		case <-time.After(5 * time.Second):
			t.Fatal("两个请求没有同时进入控制器")
		}
	}
	closeGate(w)
	wg.Wait()

	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("第 %d 个请求失败: %v", i, errs[i])
		}
		want := fmt.Sprintf("tag-%d", i)
		if results[i] != want {
			t.Fatalf("第 %d 个响应串号了：想要 %q，拿到 %q", i, want, results[i])
		}
	}
}

// 上面两个辅助函数从 Web 的路由里把测试用的控制器找出来，
// 免得把 gate 再塞进一个全局变量。
func barrierArrived(w *Web) chan struct{} {
	f := w.router.node_tree.floor.(*barrierFloor)
	return f.arrived
}

func closeGate(w *Web) {
	f := w.router.node_tree.floor.(*barrierFloor)
	close(f.gate)
}

// cloneFloor 必须返回新实例，否则上面的隔离就没有意义。
func TestCloneFloorIsolation(t *testing.T) {
	f1 := &Floor{}
	f2 := cloneFloor(f1)
	if f1 == f2 {
		t.Fatal("cloneFloor 应该返回新的实例")
	}
	f2.(*Floor).W = nil
	if f1.W != nil {
		t.Fatal("两个实例不应该共享字段")
	}
	if cloneFloor(nil) != nil {
		t.Fatal("cloneFloor(nil) 应该返回 nil")
	}
}
