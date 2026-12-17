// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Insight 0+0各包共同使用的辅助函数
package base

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 参数式的URL段，形如 :id=1
var reUrlParameter = regexp.MustCompile(`^:([A-Za-z0-9_-]+)=(.*)`)

// FileExist 文件是否存在，不存在的话，返回false
func FileExist(filename string) bool {
	_, err := os.Stat(filename)
	if err == nil {
		return true
	}
	// 权限不足等情况文件其实是存在的
	return !os.IsNotExist(err)
}

// IsAbsPath 判断给定的路径是否为绝对路径，同时兼容 Unix 风格（/a/b）与 Windows 风格（C:\a\b）
func IsAbsPath(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasPrefix(path, "/") {
		return true
	}
	// Windows UNC 路径 \\host\share
	if strings.HasPrefix(path, `\\`) {
		return true
	}
	if filepath.IsAbs(path) {
		return true
	}
	// Windows 卷标形式的绝对路径
	if len(path) >= 3 && path[1] == ':' && (path[2] == '/' || path[2] == '\\') {
		return true
	}
	return false
}

// GetCurrPath 返回执行文件（或当前进程）所在目录的绝对路径，不会返回空字符串
func GetCurrPath() string {
	if exe, err := os.Executable(); err == nil {
		if p, err2 := filepath.Abs(exe); err2 == nil {
			return filepath.Dir(p)
		}
	}
	if len(os.Args) > 0 && os.Args[0] != "" {
		if p, err := filepath.Abs(os.Args[0]); err == nil {
			return filepath.Dir(p)
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// DirMustEnd 判断目录名，如果不是“/”结尾就加上“/”，只是判断样式，不判断是不是真有这个目录和这个目录是否可以访问
func DirMustEnd(dir string) string {
	if strings.HasSuffix(dir, "/") || strings.HasSuffix(dir, "\\") {
		return dir
	}
	return dir + "/"
}

// LocalPath 处理给出的路径地址，如果为相对路径就加上绝对路径
func LocalPath(path string) string {
	if IsAbsPath(path) == false {
		path = DirMustEnd(GetCurrPath()) + path
	}
	return DirMustEnd(path)
}

// LocalFile 处理给出的文件地址，如果为相对路径就加上绝对路径
func LocalFile(path string) string {
	if IsAbsPath(path) == false {
		path = DirMustEnd(GetCurrPath()) + path
	}
	return path
}

// PathMustBegin 路径必须以斜线开始
func PathMustBegin(path string) string {
	if strings.HasPrefix(path, "/") == false {
		path = "/" + path
	}
	return path
}

// AbsolutePath 生成绝对路径，如果给定的path不是绝对路径，则用给定的abs补充并返回绝对路径（以/结尾），否则直接返回path（并以/结尾）
func AbsolutePath(path, abs string) (absolute string) {
	if IsAbsPath(path) == false {
		path = DirMustEnd(abs) + path
	}
	return DirMustEnd(path)
}

// AbsoluteFile 生成绝对文件路径，如果给定的path不是绝对路径，则用给定的abs补充并返回绝对文件地址，否则直接返回file
func AbsoluteFile(file, abs string) (absolute string) {
	if IsAbsPath(file) == false {
		file = DirMustEnd(abs) + file
	}
	return file
}

// SplitUrl 将Url用斜线/拆分，并取出形如 :id=dfad 的参数
//
//	/a/b/:id=dfad/:type=dafa/ -> []string{"a","b"}, map{"id":"dfad","type":"dafa"}
func SplitUrl(url string) (urla []string, parameter map[string]string) {
	parameter = make(map[string]string)
	urla = make([]string, 0)
	for _, one := range strings.Split(url, "/") {
		if len(one) == 0 {
			continue
		}
		if reUrlParameter.MatchString(one) {
			pa := reUrlParameter.FindStringSubmatch(one)
			parameter[pa[1]] = pa[2]
			continue
		}
		urla = append(urla, one)
	}
	return
}
