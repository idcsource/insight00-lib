// logs 包的可运行示例：`go test -run Example -v ./logs`。
// 示例把日志写到临时目录，跑完就删，不会污染仓库。
package logs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/idcsource/insight00-lib/logs"
)

// 最基础的用法：写一行、读回来。
func ExampleNewFileLoger() {
	dir, _ := os.MkdirTemp("", "logs-example")
	defer os.RemoveAll(dir)

	fl, err := logs.NewFileLoger(filepath.Join(dir, "app.log"))
	fmt.Println(err)
	defer fl.Close()

	_ = fl.WriteLog("服务已启动")
	fl.Flush()

	lines, err := fl.ReadLogs()
	fmt.Println(err, len(lines))
	fmt.Println(strings.Contains(lines[0], "服务已启动"))

	last, _ := fl.ReadLast()
	fmt.Println(strings.Contains(last, "服务已启动"))

	// Output:
	// <nil>
	// <nil> 1
	// true
	// true
}

// 级别过滤：设成 INFO 之后，DEBUG 直接丢弃，不写盘。
func ExampleFileLoger_SetLevel() {
	dir, _ := os.MkdirTemp("", "logs-example")
	defer os.RemoveAll(dir)

	fl, _ := logs.NewFileLoger(filepath.Join(dir, "app.log"))
	defer fl.Close()

	fl.SetLevel(logs.LOG_LEVEL_INFO)
	fmt.Println(fl.GetLevel().String())

	_ = fl.WriteLogEntry(logs.NewLogEntry(logs.LOG_LEVEL_DEBUG, "这条会被丢掉"))
	_ = fl.WriteLogEntry(logs.NewLogEntry(logs.LOG_LEVEL_WARN, "磁盘快满了"))
	fl.Flush()

	lines, _ := fl.ReadLogs()
	fmt.Println(len(lines))
	fmt.Println(strings.Contains(lines[0], "[WARN]"), strings.Contains(lines[0], "磁盘快满了"))

	// Output:
	// INFO
	// 1
	// true true
}

// 结构化字段：文本格式是 key=value，JSON 格式是一行一个对象。
func ExampleFileLoger_SetFormat() {
	dir, _ := os.MkdirTemp("", "logs-example")
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "app.log")
	fl, _ := logs.NewFileLoger(path)
	defer fl.Close()

	entry := logs.NewLogEntry(logs.LOG_LEVEL_ERROR, "连接失败").
		WithField("db", "postgres").
		WithField("host", "10.0.0.2")

	// 文本格式
	_ = fl.WriteLogEntry(entry)
	fl.Flush()
	lines, _ := fl.ReadLogs()
	fmt.Println(strings.Contains(lines[0], "db=postgres"))

	// JSON 格式：方便被 filebeat / loki 之类直接采集
	fl2, _ := logs.NewFileLoger(filepath.Join(dir, "app.json.log"))
	defer fl2.Close()
	fl2.SetFormat(logs.LOG_FORMAT_JSON)
	_ = fl2.WriteLogEntry(entry)
	fl2.Flush()
	lines2, _ := fl2.ReadLogs()
	fmt.Println(strings.Contains(lines2[0], `"level":"error"`), strings.Contains(lines2[0], `"db":"postgres"`))

	// Output:
	// true
	// true true
}

// 一行写完的便捷函数：任何 Logser 都能用，不支持级别的实现会退化成文本。
func ExampleWriteLogEntry() {
	dir, _ := os.MkdirTemp("", "logs-example")
	defer os.RemoveAll(dir)

	fl, _ := logs.NewFileLoger(filepath.Join(dir, "app.log"))
	defer fl.Close()

	err := logs.WriteLogEntry(fl, logs.LOG_LEVEL_INFO, "用户登录", map[string]interface{}{"uid": 7})
	fmt.Println(err)
	fl.Flush()

	lines, _ := fl.ReadLogs()
	fmt.Println(strings.Contains(lines[0], "uid=7"))

	// 传 nil 不会 panic，也不会写任何东西
	fmt.Println(logs.WriteLogEntry(nil, logs.LOG_LEVEL_INFO, "noop", nil))

	// Output:
	// <nil>
	// true
	// <nil>
}

// 内存日志：条数上限固定，写满之后老的被挤掉，适合当缓冲或测试用。
func ExampleNewRunLoger() {
	rl, err := logs.NewRunLoger(3)
	fmt.Println(err)
	defer rl.Close()

	for _, s := range []string{"a", "b", "c", "d"} {
		_ = rl.WriteLog(s)
	}

	lines, _ := rl.ReadLogs()
	fmt.Println(len(lines))
	fmt.Println(strings.Contains(lines[len(lines)-1], "d"))

	// Output:
	// <nil>
	// 3
	// true
}

// 配置文件里的 "info"/"warn" 之类字符串转成级别。
func ExampleParseLogLevel() {
	l, err := logs.ParseLogLevel("warn")
	fmt.Println(l.String(), err)

	l, err = logs.ParseLogLevel("ERROR")
	fmt.Println(l.String(), err)

	// 认不出来的会返回 INFO 和一个错误
	l, err = logs.ParseLogLevel("whatever")
	fmt.Println(l.String(), err != nil)

	// Output:
	// WARN <nil>
	// ERROR <nil>
	// INFO true
}
