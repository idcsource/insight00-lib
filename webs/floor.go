// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/idcsource/insight00-lib/base"
)

// InitHTTP 函数负责对控制器进行初始化。
func (f *Floor) InitHTTP(w http.ResponseWriter, r *http.Request, b *Web, rt Runtime) {
	f.W = w
	f.R = r
	f.Rt = rt
	f.B = b
	// 访问日志统一由 Web.ServeHTTP 在请求结束时记录，
	// 这样拿到的是真实的响应状态，而不是在这里猜一个。
}

func (f *Floor) ExecHTTP() {

}

func (f *Floor) ViewPolymer() (switchs PolymerSwitch) {
	switchs = POLYMER_NO
	return
}

// ViewStream order是下一步需要去执行的视图聚合的名称，这个在前期应该被注册过
func (f *Floor) ViewStream() (stream string, order string, data interface{}) {
	return
}

// 无法找到页面的系统内默认处理手段
type NotFoundFloor struct {
	Floor
}

func (n *NotFoundFloor) InitHTTP(w http.ResponseWriter, r *http.Request, b *Web, rt Runtime) {
	n.W = w
	n.R = r
	n.Rt = rt
	n.B = b
	// 访问日志见 Web.ServeHTTP
}

func (n *NotFoundFloor) ExecHTTP() {
	n.W.WriteHeader(http.StatusNotFound)
	fmt.Fprint(n.W, "404 Page Not Found")
}

// 静态文件的系统内默认处理手段
type StaticFileFloor struct {
	Floor
	path   string
	candir bool // 是否允许列出目录
}

// root 返回静态文件根目录（绝对路径、已清理）
func (f *StaticFileFloor) root() string {
	if f.B == nil {
		return ""
	}
	root := filepath.Join(f.B.GetStaticPath(), filepath.FromSlash(base.PathMustBegin(f.path)))
	return filepath.Clean(root)
}

func (f *StaticFileFloor) ExecHTTP() {
	if f.B == nil {
		http.Error(f.W, "500 Static root not ready", http.StatusInternalServerError)
		return
	}
	// 把请求路径规范化，消掉 ../ 之类的穿越片段
	rel := path.Clean("/" + strings.Join(f.Rt.NowRoutePath, "/"))
	rel = strings.TrimPrefix(rel, "/")
	rootdir := f.root()

	// 用 os.Root（Go 1.24+）打开，符号链接也无法跳出静态根目录，
	// 比手工拼路径再判断前缀更稳。
	root, err := os.OpenRoot(rootdir)
	if err != nil {
		f.B.toNotFoundHttp(f.W, f.R, f.Rt)
		return
	}
	defer root.Close()

	target := filepath.FromSlash(rel)
	if rel == "" {
		target = "."
	}
	finfo, err := root.Stat(target)
	if err != nil {
		f.B.toNotFoundHttp(f.W, f.R, f.Rt) //找不到404
		return
	}
	if finfo.IsDir() == true {
		if f.candir == false {
			f.B.toNotFoundHttp(f.W, f.R, f.Rt) // 是目录但不允许列目录
			return
		}
		// 允许列目录时只吐 index.html，不做目录列表
		target = filepath.Join(target, "index.html")
		finfo, err = root.Stat(target)
		if err != nil || finfo.IsDir() {
			f.B.toNotFoundHttp(f.W, f.R, f.Rt)
			return
		}
	}
	thefile, err := root.Open(target)
	if err != nil {
		f.B.toNotFoundHttp(f.W, f.R, f.Rt)
		return
	}
	defer thefile.Close()
	http.ServeContent(f.W, f.R, finfo.Name(), finfo.ModTime(), thefile)
}

// 空节点的处理手段
type EmptyFloor struct {
	Floor
}

func (f *EmptyFloor) ExecHTTP() {
	f.B.toNotFoundHttp(f.W, f.R, f.Rt)
}

// 自动跳转到地址的节点处理手段
type MoveToFloor struct {
	Floor
	Url string
}

func (f *MoveToFloor) InitHTTP(w http.ResponseWriter, r *http.Request, b *Web, rt Runtime) {
	f.W = w
	f.R = r
	f.Rt = rt
	f.B = b
	// 访问日志见 Web.ServeHTTP
}

func (f *MoveToFloor) ExecHTTP() {
	http.Redirect(f.W, f.R, f.Url, http.StatusSeeOther)
}
