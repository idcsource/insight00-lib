package webs

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type textFloor struct {
	Floor
	Text string
}

func (f *textFloor) ExecHTTP() {
	fmt.Fprint(f.W, f.Text)
}

type panicFloor struct {
	Floor
}

func (f *panicFloor) ExecHTTP() {
	panic("boom")
}

func newTestWeb(t *testing.T, kv map[string]interface{}) *Web {
	t.Helper()
	return NewWeb(newMapConfig(kv), nil)
}

func startWeb(t *testing.T, w *Web) string {
	t.Helper()
	if err := w.Start(); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	addr := w.Addr()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("解析监听地址失败: %v (%s)", err, addr)
	}
	return "http://127.0.0.1:" + port
}

func doGet(t *testing.T, url string) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	return resp.StatusCode, string(buf[:n])
}

func TestServeBasic(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	root := w.InitRouter(&textFloor{Text: "root"}, nil)
	root.AddNode("新闻", "news", &textFloor{Text: "news"}, nil)
	base := startWeb(t, w)
	defer w.Close()

	if code, body := doGet(t, base+"/"); code != 200 || body != "root" {
		t.Fatalf("根页面 %d %q", code, body)
	}
	if code, body := doGet(t, base+"/news"); code != 200 || body != "news" {
		t.Fatalf("普通节点 %d %q", code, body)
	}
	if code, body := doGet(t, base+"/notexist"); code != 404 || strings.Contains(body, "404") == false {
		t.Fatalf("404 处理 %d %q", code, body)
	}
}

func TestDoorAndCustomNotFound(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	root := w.InitRouter(&textFloor{Text: "root"}, nil)
	root.AddDoor("产品", "Products", &testDoor{}, nil)
	w.SetNotFound(&textFloor{Text: "custom404"})
	base := startWeb(t, w)
	defer w.Close()

	if code, body := doGet(t, base+"/Products/List"); code != 200 || body != "doorlist" {
		t.Fatalf("门节点 %d %q", code, body)
	}
	if code, body := doGet(t, base+"/Products/Nope"); code != 200 || body != "custom404" {
		t.Fatalf("门内未知入口应走自定义404: %d %q", code, body)
	}
}

type testDoor struct{}

func (d *testDoor) FloorList() FloorDoor {
	return FloorDoor{
		"List": &textFloor{Text: "doorlist"},
	}
}

func TestStartErrorsExplicit(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "abc"})
	w.InitRouter(&textFloor{Text: "x"}, nil)
	if err := w.Start(); err == nil {
		t.Fatal("非法端口应该在Start里直接报错")
	}

	// 端口被占用时Start应报错
	w2 := newTestWeb(t, map[string]interface{}{"port": "0"})
	w2.InitRouter(&textFloor{Text: "x"}, nil)
	if err := w2.Start(); err != nil {
		t.Fatal(err)
	}
	defer w2.Close()
	_, port, _ := net.SplitHostPort(w2.Addr())
	w3 := newTestWeb(t, map[string]interface{}{"port": port})
	w3.InitRouter(&textFloor{Text: "x"}, nil)
	if err := w3.Start(); err == nil {
		t.Fatal("端口占用应该报错")
	}
	// 重复启动
	if err := w2.Start(); err == nil {
		t.Fatal("重复启动应报错")
	}
}

func TestStartWithoutRouter(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	if err := w.Start(); err == nil {
		t.Fatal("没有初始化路由不应启动成功")
	}
}

func TestPanicRecover(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	w.InitRouter(&panicFloor{}, nil)
	base := startWeb(t, w)
	defer w.Close()
	code, _ := doGet(t, base+"/")
	if code != 500 {
		t.Fatalf("panic 应转成500，实际 %d", code)
	}
}

func TestPolymerLoopGuard(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	w.max_polymer = 3
	w.InitRouter(&polymerFloor{}, nil)
	w.ViewPolymer("loop", loopPolymer{})
	base := startWeb(t, w)
	defer w.Close()
	code, _ := doGet(t, base+"/")
	if code != 500 {
		t.Fatalf("聚合死循环应被截断并返回500，实际 %d", code)
	}
}

type polymerFloor struct{ Floor }

func (f *polymerFloor) ViewPolymer() PolymerSwitch { return POLYMER_TYPE_1 }
func (f *polymerFloor) ViewStream() (string, string, interface{}) {
	return "start", "loop", nil
}

type loopPolymer struct{}

func (l loopPolymer) Exec(switchs PolymerSwitch, rt Runtime, stream string, data interface{}) (string, PolymerSwitch, string, interface{}) {
	return stream + "+", POLYMER_TYPE_1, "loop", data
}

func TestStaticFileNoTraversal(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "static")
	os.MkdirAll(sub, 0755)
	os.WriteFile(filepath.Join(sub, "ok.txt"), []byte("ok"), 0644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("secret"), 0644)

	w := newTestWeb(t, map[string]interface{}{"port": "0", "static": dir})
	root := w.InitRouter(&textFloor{Text: "root"}, nil)
	root.AddStatic("st", "static", false)
	base := startWeb(t, w)
	defer w.Close()

	if code, body := doGet(t, base+"/st/ok.txt"); code != 200 || body != "ok" {
		t.Fatalf("正常静态文件 %d %q", code, body)
	}
	// 直接对Floor做单元测试，避免客户端先规范化URL
	f := &StaticFileFloor{path: "static"}
	f.B = w
	rec := &fakeWriter{}
	req, _ := http.NewRequest("GET", "/st/../secret.txt", nil)
	f.InitHTTP(rec, req, w, Runtime{NowRoutePath: []string{"..", "secret.txt"}})
	f.ExecHTTP()
	if strings.Contains(rec.body.String(), "secret") {
		t.Fatalf("目录穿越未被拦截: %q", rec.body.String())
	}
}

func TestStaticFileSymlinkEscape(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	os.WriteFile(secret, []byte("secret"), 0644)
	dir := t.TempDir()
	sub := filepath.Join(dir, "static")
	os.MkdirAll(sub, 0755)
	// 在静态目录里放一个指向外部的符号链接
	if err := os.Symlink(secret, filepath.Join(sub, "link.txt")); err != nil {
		t.Skip("当前系统不支持创建符号链接: ", err)
	}
	w := newTestWeb(t, map[string]interface{}{"port": "0", "static": dir})
	root := w.InitRouter(&textFloor{Text: "root"}, nil)
	root.AddStatic("st", "static", false)
	baseURL := startWeb(t, w)
	defer w.Close()

	code, body := doGet(t, baseURL+"/st/link.txt")
	if code == 200 && strings.Contains(body, "secret") {
		t.Fatalf("符号链接逃出了静态目录: %d %q", code, body)
	}
}

func TestStaticDirIndex(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "static")
	os.MkdirAll(sub, 0755)
	os.WriteFile(filepath.Join(sub, "index.html"), []byte("index"), 0644)

	w := newTestWeb(t, map[string]interface{}{"port": "0", "static": dir})
	root := w.InitRouter(&textFloor{Text: "root"}, nil)
	root.AddStatic("st", "static", true)
	baseURL := startWeb(t, w)
	defer w.Close()

	if code, body := doGet(t, baseURL+"/st/"); code != 200 || body != "index" {
		t.Fatalf("目录默认页 %d %q", code, body)
	}
}

type fakeWriter struct {
	header http.Header
	code   int
	body   strings.Builder
}

func (f *fakeWriter) Header() http.Header {
	if f.header == nil {
		f.header = make(http.Header)
	}
	return f.header
}
func (f *fakeWriter) Write(b []byte) (int, error) { return f.body.Write(b) }
func (f *fakeWriter) WriteHeader(code int)        { f.code = code }

func TestGetIPTrustProxy(t *testing.T) {
	w := newTestWeb(t, map[string]interface{}{"port": "0"})
	req, _ := http.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.1.2.3:5678"
	req.Header.Set("X-Real-IP", "1.2.3.4")
	if ip, err := w.getIp(req); err != nil || ip != "10.1.2.3" {
		t.Fatalf("默认不信任代理头，应拿到 %s，实际 %s %v", "10.1.2.3", ip, err)
	}
	w2 := newTestWeb(t, map[string]interface{}{"port": "0", "trust_proxy": true})
	if ip, _ := w2.getIp(req); ip != "1.2.3.4" {
		t.Fatalf("开启信任代理后应使用 X-Real-IP，实际 %s", ip)
	}
	req.Header.Del("X-Real-IP")
	// 多跳时取最右（紧邻的代理追加的），最左侧是客户端可伪造的
	req.Header.Set("X-Forwarded-For", "5.6.7.8, 9.9.9.9")
	if ip, _ := w2.getIp(req); ip != "9.9.9.9" {
		t.Fatalf("X-Forwarded-For 解析错误: %s", ip)
	}
}

func TestMaxRoutineClamp(t *testing.T) {
	for _, v := range []interface{}{0, -5} {
		w := newTestWeb(t, map[string]interface{}{"port": "0", "max_routine": v})
		if cap(w.max_routine) <= 0 {
			t.Fatalf("max_routine=%v 时应回退到默认值，实际 %d", v, cap(w.max_routine))
		}
	}
}
