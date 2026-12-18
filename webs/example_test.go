// webs 包的可运行示例：`go test -run Example -v ./webs`。
// 示例监听 127.0.0.1:0（系统分配端口），用 httptest 或 http.Get 打一次就关掉。
package webs_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/idcsource/insight00-lib/jconf"
	"github.com/idcsource/insight00-lib/webs"
)

// helloFloor 是最小控制器：只实现 ExecHTTP。
// 通过内嵌 webs.Floor 拿到 W（ResponseWriter）、R（*Request）、Rt（Runtime）等。
type helloFloor struct {
	webs.Floor
}

func (f *helloFloor) ExecHTTP() {
	f.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
	f.W.WriteHeader(http.StatusOK)
	_, _ = f.W.Write([]byte("hello, " + f.R.URL.Query().Get("name")))
}

// 最小可运行的 Web 服务：一个根节点、一个子节点。
func ExampleNewWeb() {
	conf := jconf.NewJsonConf()
	// port 写 0：让系统分配一个空闲端口，示例才能随便跑
	_ = conf.ReadString(`{"port":"0","visitlog":false}`)

	web := webs.NewWeb(conf, nil)
	root := web.InitRouter(&helloFloor{}, conf)
	root.AddNode("问候", "hi", &helloFloor{}, conf)

	if err := web.Start(); err != nil {
		fmt.Println("启动失败:", err)
		return
	}
	defer web.Close()

	fmt.Println(web.Addr() != "")

	// 子节点默认挂在下层：/hi?name=Fire
	resp, err := http.Get("http://" + web.Addr() + "/hi?name=Fire")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(resp.StatusCode, string(body))

	// Output:
	// true
	// 200 hello, Fire
}

// 静态文件：AddStatic 把站点根目录下的某个子目录挂到一个 URL 前缀上，
// 自带目录穿越防护（越出目录的请求一律 404）。
func ExampleNodeTree_AddStatic() {
	// 造一个站点根目录：/tmp/xxx/public/a.txt
	dir, err := os.MkdirTemp("", "webs-example")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)
	if err := os.MkdirAll(filepath.Join(dir, "public"), 0o755); err != nil {
		fmt.Println(err)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "public", "a.txt"), []byte("static ok"), 0o644); err != nil {
		fmt.Println(err)
		return
	}

	conf := jconf.NewJsonConf()
	// static 是静态文件总根，AddStatic 的 path 相对于它
	_ = conf.ReadString(`{"port":"0","static":"` + dir + `","visitlog":false}`)

	web := webs.NewWeb(conf, nil)
	root := web.InitRouter(&helloFloor{}, conf)
	root.AddStatic("static", "public", false) // 参数是 mark（URL 前缀）与站点根下的子目录
	if err := web.Start(); err != nil {
		fmt.Println("启动失败:", err)
		return
	}
	defer web.Close()

	resp, err := http.Get("http://" + web.Addr() + "/static/a.txt")
	if err != nil {
		fmt.Println(err)
		return
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Println(resp.StatusCode, string(body))

	// 目录穿越被挡住：404 而不是把 /etc/passwd 吐出来
	resp2, err := http.Get("http://" + web.Addr() + "/static/../../etc/passwd")
	if err != nil {
		fmt.Println(err)
		return
	}
	resp2.Body.Close()
	fmt.Println(resp2.StatusCode)

	// Output:
	// 200 static ok
	// 404
}

// 取客户端 IP：trust_proxy 打开后按 xff_mode 从代理头取值，
// 控制器里直接读 Runtime 的 RemoteIp / IpChain，不用自己解析头。
func ExampleWeb_GetClientIpChain() {
	conf := jconf.NewJsonConf()
	_ = conf.ReadString(`{"port":"0","visitlog":false,"trust_proxy":true,"xff_mode":"right"}`)

	web := webs.NewWeb(conf, nil)
	web.InitRouter(&ipFloor{}, conf)
	if err := web.Start(); err != nil {
		fmt.Println("启动失败:", err)
		return
	}
	defer web.Close()

	req, _ := http.NewRequest("GET", "http://"+web.Addr()+"/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 198.51.100.9")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(string(body))

	// Output:
	// 198.51.100.9|203.0.113.7>198.51.100.9|len=3
}

// ipFloor 把 webs 算好的客户端 IP 和完整链路直接回给调用方。
type ipFloor struct {
	webs.Floor
}

func (f *ipFloor) ExecHTTP() {
	f.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// 链路的最后一跳是 TCP 对端（本机可能是 ::1 或 127.0.0.1），所以只打前两跳
	f.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintf(f.W, "%s|%s>%s|len=%d", f.Rt.RemoteIp, f.Rt.IpChain[0], f.Rt.IpChain[1], len(f.Rt.IpChain))
}
