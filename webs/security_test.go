package webs

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/idcsource/insight00-lib/logs"
)

// 访问日志里不能出现换行，否则攻击者能用 URL 伪造日志行
func TestAccessLogNoNewlineInjection(t *testing.T) {
	rl, err := logs.NewRunLoger(100)
	if err != nil {
		t.Fatalf("创建日志失败: %v", err)
	}
	w := NewWeb(newMapConfig(map[string]interface{}{"port": "0"}), rl)

	req := httptest.NewRequest("GET", "http://example.com/a%0A2026-01-01%20FAKE%20ADMIN%20LOGIN", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Set("User-Agent", "ua")

	w.ToVisitLog(req, Runtime{AllRoutePath: req.URL.Path}, "200")

	lines, err := rl.ReadLogs()
	if err != nil {
		t.Fatalf("读日志失败: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("一次请求应只产生 1 行日志，实际 %d 行: %#v", len(lines), lines)
	}
	if strings.Contains(lines[0], "\n") {
		t.Fatalf("日志行内不应有换行: %q", lines[0])
	}
}

// 路径里带控制字符时，日志字段要做转义
func TestAccessLogEscapesControlChars(t *testing.T) {
	rl, _ := logs.NewRunLoger(100)
	w := NewWeb(newMapConfig(map[string]interface{}{"port": "0"}), rl)

	rt := Runtime{AllRoutePath: "/x\r\ny\tz"}
	req := httptest.NewRequest("GET", "http://example.com/x", nil)
	req.RemoteAddr = "10.1.2.3:5678"

	w.ToVisitLog(req, rt, "200")
	lines, _ := rl.ReadLogs()
	if len(lines) != 1 {
		t.Fatalf("应只有 1 行，实际 %d: %#v", len(lines), lines)
	}
	for _, bad := range []string{"\r", "\n", "\t"} {
		if strings.Contains(lines[0], bad) {
			t.Fatalf("日志里还有未转义字符 %q: %q", bad, lines[0])
		}
	}
}

// 页面锁表必须有上限，否则随机路径能把内存打爆
func TestPageLockBounded(t *testing.T) {
	w := NewWeb(newMapConfig(map[string]interface{}{"port": "0"}), nil)
	for i := 0; i < maxPageLockEntries*3; i++ {
		w.throttlePage(fmt.Sprintf("/path-%d", i))
	}
	// 超时条目可能还没被清理，但表本身不能无限增长
	if len(w.page_lock) > maxPageLockEntries {
		t.Fatalf("页面锁表没有上限: %d > %d", len(w.page_lock), maxPageLockEntries)
	}
}

// 超长路径不能把页面锁表撑大
func TestPageLockLongPath(t *testing.T) {
	w := NewWeb(newMapConfig(map[string]interface{}{"port": "0"}), nil)
	long := "/" + strings.Repeat("a", 8000)
	w.throttlePage(long)
	if len(w.page_lock) != 1 {
		t.Fatalf("应只记录 1 个键，实际 %d", len(w.page_lock))
	}
	for k := range w.page_lock {
		if len(k) > 0 {
			break
		}
	}
}

// 配置了 max_body 之后，超大请求体必须被拒绝
func TestMaxBodyLimit(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0", "max_body": 1})
	root := w.InitRouter(&bodyFloor{}, newMapConfig(nil))
	_ = root
	base := startWeb(t, w)
	defer w.Close()

	big := strings.Repeat("x", 2<<20) // 2MB，超过 1MB 上限
	resp, err := http.Post(base+"/", "application/octet-stream", strings.NewReader(big))
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("超大请求体不该返回 200，body=%q", string(body))
	}
}

// 没配置 max_body 时不限制（保持兼容）
func TestMaxBodyUnlimitedByDefault(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	w.InitRouter(&bodyFloor{}, newMapConfig(nil))
	base := startWeb(t, w)
	defer w.Close()

	resp, err := http.Post(base+"/", "text/plain", strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("小请求应通过，实际 %d", resp.StatusCode)
	}
}

// X-Forwarded-For 有多跳时，取紧挨着自己的那一跳（最右），
// 最左边那一段是客户端自己写的，可以随便伪造
func TestXFFUsesRightmostHop(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true})
	req, _ := http.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2, 10.1.2.3")
	ip, err := w.getIp(req)
	if err != nil {
		t.Fatalf("取 IP 失败: %v", err)
	}
	if ip == "1.1.1.1" {
		t.Fatalf("不该采信最左侧可伪造的值，实际 %s", ip)
	}
}

// recorder 只能把第一次 WriteHeader 传给底层，重复调用会造成 superfluous 日志
func TestRecorderSingleWriteHeader(t *testing.T) {
	inner := &countWriter{header: make(http.Header)}
	rec := &recorder{ResponseWriter: inner}
	rec.WriteHeader(http.StatusOK)
	rec.WriteHeader(http.StatusInternalServerError)
	if inner.headers != 1 {
		t.Fatalf("底层 WriteHeader 应只被调用 1 次，实际 %d", inner.headers)
	}
	if rec.status != http.StatusOK {
		t.Fatalf("记录的状态应是第一次的 200，实际 %d", rec.status)
	}
}

// accessLines 只挑出访问日志行（panic 堆栈这类多行内容不参与判断）
func accessLines(rl *logs.RunLoger) []string {
	all, _ := rl.ReadLogs()
	out := make([]string, 0, len(all))
	for _, l := range all {
		if strings.Contains(l, " : HTTP/1.1 : ") {
			out = append(out, l)
		}
	}
	return out
}

type countWriter struct {
	header  http.Header
	headers int
	body    strings.Builder
}

func (c *countWriter) Header() http.Header { return c.header }
func (c *countWriter) Write(b []byte) (int, error) {
	return c.body.Write(b)
}
func (c *countWriter) WriteHeader(code int) { c.headers++ }

// bodyFloor 读请求体，读失败就回 413
type bodyFloor struct {
	Floor
	mu sync.Mutex
}

func (f *bodyFloor) ExecHTTP() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := io.ReadAll(f.R.Body); err != nil {
		f.W.WriteHeader(http.StatusRequestEntityTooLarge)
		fmt.Fprint(f.W, "too large")
		return
	}
	fmt.Fprint(f.W, "ok")
}

// 访问日志的状态码必须是真实写出的状态：panic 记 500，404 记 404
func TestVisitLogRecordsRealStatus(t *testing.T) {
	rl, _ := logs.NewRunLoger(100)
	w := NewWeb(newMapConfig(map[string]interface{}{"port": "0"}), rl)
	w.InitRouter(&panicFloor{}, newMapConfig(nil))
	base := startWeb(t, w)
	defer w.Close()

	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("panic 应返回 500，实际 %d", resp.StatusCode)
	}

	lines := accessLines(rl)
	if len(lines) != 1 {
		t.Fatalf("应记录 1 行访问日志，实际 %d: %#v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "500") {
		t.Fatalf("访问日志应记 500，实际: %q", lines[0])
	}

	resp2, err := http.Get(base + "/no-such-page")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp2.Body.Close()
	lines = accessLines(rl)
	if len(lines) != 2 {
		t.Fatalf("应有 2 行访问日志，实际 %d: %#v", len(lines), lines)
	}
	if !strings.Contains(lines[1], "404") {
		t.Fatalf("404 应被记录，实际: %q", lines[1])
	}
}

// xff_mode=left 时退回老行为（取最左），给需要兼容的部署留个开关
func TestXFFModeLeft(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true, "xff_mode": "left"})
	req, _ := http.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2, 10.1.2.3")
	if ip, _ := w.getIp(req); ip != "1.1.1.1" {
		t.Fatalf("xff_mode=left 应取最左，实际 %s", ip)
	}

	w2 := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true})
	if ip, _ := w2.getIp(req); ip != "10.1.2.3" {
		t.Fatalf("默认应取最右，实际 %s", ip)
	}
}

// 完整链路要能从最左一路记录到最后，并对连续重复去重
func TestClientIPChain(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true})
	req, _ := http.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Add("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	req.Header.Add("X-Forwarded-For", "2.2.2.2, 9.9.9.9")

	chain := w.GetClientIpChain(req)
	want := []string{"1.1.1.1", "2.2.2.2", "9.9.9.9", "10.1.2.3"}
	if len(chain) != len(want) {
		t.Fatalf("链路长度不对: %#v", chain)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("链路第 %d 项应是 %s，实际 %s（%#v）", i, want[i], chain[i], chain)
		}
	}

	// 不信任代理头时只留对端地址
	w2 := newTestWeb(t, map[string]interface{}{"port": "0"})
	chain2 := w2.GetClientIpChain(req)
	if len(chain2) != 1 || chain2[0] != "10.1.2.3" {
		t.Fatalf("不信任代理时只应返回对端地址，实际 %#v", chain2)
	}
}

// visitlog_chain 打开后，日志里要能看到全部跳数
func TestVisitLogChain(t *testing.T) {
	rl, _ := logs.NewRunLoger(100)
	w := NewWeb(newMapConfig(map[string]interface{}{
		"port": "0", "trust_proxy": true, "visitlog_chain": true,
	}), rl)

	req := httptest.NewRequest("GET", "http://example.com/a", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	w.ToVisitLog(req, Runtime{AllRoutePath: "/a"}, "200")

	lines, _ := rl.ReadLogs()
	if len(lines) != 1 {
		t.Fatalf("应 1 行日志，实际 %d", len(lines))
	}
	if !strings.Contains(lines[0], "chain=1.1.1.1>2.2.2.2>10.1.2.3") {
		t.Fatalf("日志里应包含完整链路，实际: %q", lines[0])
	}

	// 关闭时不应多出这一段
	rl2, _ := logs.NewRunLoger(100)
	w2 := NewWeb(newMapConfig(map[string]interface{}{"port": "0", "trust_proxy": true}), rl2)
	w2.ToVisitLog(req, Runtime{AllRoutePath: "/a"}, "200")
	lines2, _ := rl2.ReadLogs()
	if strings.Contains(lines2[0], "chain=") {
		t.Fatalf("未开启时不该输出链路: %q", lines2[0])
	}
}

// Runtime 里的 RemoteIp / IpChain 要填好，Floor 不用自己解析
func TestRuntimeClientIPFilled(t *testing.T) {
	var got Runtime
	w := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true})
	w.InitRouter(&captureFloor{sink: &got}, newMapConfig(nil))
	base := startWeb(t, w)
	defer w.Close()

	req, _ := http.NewRequest("GET", base+"/", nil)
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp.Body.Close()

	if got.RemoteIp != "2.2.2.2" {
		t.Fatalf("RemoteIp 应是 %s，实际 %q", "2.2.2.2", got.RemoteIp)
	}
	if len(got.IpChain) < 2 {
		t.Fatalf("IpChain 应至少包含两跳，实际 %#v", got.IpChain)
	}
}

type captureFloor struct {
	Floor
	sink *Runtime
}

func (f *captureFloor) ExecHTTP() {
	*f.sink = f.Rt
}
