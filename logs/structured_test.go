package logs

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]LogLevel{"debug": LOG_LEVEL_DEBUG, "INFO": LOG_LEVEL_INFO, "warn": LOG_LEVEL_WARN,
		"warning": LOG_LEVEL_WARN, "error": LOG_LEVEL_ERROR, "fatal": LOG_LEVEL_FATAL}
	for in, want := range cases {
		if got, err := ParseLogLevel(in); err != nil || got != want {
			t.Fatalf("%q => %v %v", in, got, err)
		}
	}
	if _, err := ParseLogLevel("nope"); err == nil {
		t.Fatal("未知级别应报错")
	}
}

func TestEntryFormat(t *testing.T) {
	e := NewLogEntry(LOG_LEVEL_WARN, "磁盘快满了").
		WithField("path", "/data").
		WithField("percent", 91)
	txt := e.Text()
	if strings.Contains(txt, "[WARN]") == false || strings.Contains(txt, "path=/data") == false {
		t.Fatalf("文本格式不对: %q", txt)
	}
	// 字段顺序要稳定
	if strings.Index(txt, "path=") > strings.Index(txt, "percent=") {
		t.Fatalf("字段未按 key 排序: %q", txt)
	}

	js, err := e.Json()
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]interface{}
	if err = json.Unmarshal([]byte(js), &obj); err != nil {
		t.Fatalf("JSON 不合法: %v %s", err, js)
	}
	if obj["level"] != "warn" || obj["msg"] != "磁盘快满了" {
		t.Fatalf("JSON 内容不对: %s", js)
	}
	fields, ok := obj["fields"].(map[string]interface{})
	if ok == false || fields["path"] != "/data" {
		t.Fatalf("fields 不对: %s", js)
	}
}

func TestFileLogerStructured(t *testing.T) {
	fname := filepath.Join(t.TempDir(), "app.log")
	fl, err := NewFileLoger(fname)
	if err != nil {
		t.Fatal(err)
	}
	defer fl.Close()

	fl.SetFormat(LOG_FORMAT_JSON)
	fl.SetLevel(LOG_LEVEL_INFO)
	fl.WriteLogEntry(NewLogEntry(LOG_LEVEL_DEBUG, "这条不该出现"))
	fl.WriteLogEntry(NewLogEntry(LOG_LEVEL_INFO, "启动完成").WithField("port", 8080))
	fl.WriteLogEntry(NewLogEntry(LOG_LEVEL_ERROR, "连接失败").WithFields(map[string]interface{}{"err": "timeout"}))
	if err := fl.Flush(); err != nil {
		t.Fatal(err)
	}

	lines, err := fl.ReadLogs()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("应只有2条（DEBUG被过滤），实际 %d: %v", len(lines), lines)
	}
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(lines[0]), &obj); err != nil {
		t.Fatalf("日志不是JSON: %v %s", err, lines[0])
	}
	if obj["level"] != "info" {
		t.Fatalf("级别不对: %s", lines[0])
	}
}

func TestRunLogerStructured(t *testing.T) {
	rl, _ := NewRunLoger(4)
	rl.SetLevel(LOG_LEVEL_WARN)
	rl.WriteLog("info 也要写") // WriteLog 是 INFO，会被过滤
	rl.WriteLogEntry(NewLogEntry(LOG_LEVEL_ERROR, "出错了").WithField("code", 500))
	logs, _ := rl.ReadLogs()
	if len(logs) != 1 {
		t.Fatalf("应只有1条，实际 %v", logs)
	}
	if strings.Contains(logs[0], "[ERROR]") == false || strings.Contains(logs[0], "code=500") == false {
		t.Fatalf("内容不对: %q", logs[0])
	}
}

// 只实现 Logser 的老日志器，Write 应退化成纯文本
type plainLoger struct {
	lines []string
}

func (p *plainLoger) WriteLog(l string) error     { p.lines = append(p.lines, l); return nil }
func (p *plainLoger) ReadLogs() ([]string, error) { return p.lines, nil }
func (p *plainLoger) ReadLast() (string, error) {
	if len(p.lines) == 0 {
		return "", nil
	}
	return p.lines[len(p.lines)-1], nil
}
func (p *plainLoger) Close() {}

func TestWriteHelperFallback(t *testing.T) {
	p := &plainLoger{}
	if err := WriteLogEntry(p, LOG_LEVEL_WARN, "hello", map[string]interface{}{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if len(p.lines) != 1 || strings.Contains(p.lines[0], "[WARN]") == false || strings.Contains(p.lines[0], "a=1") == false {
		t.Fatalf("退化写入不对: %v", p.lines)
	}
	// nil logger 不应 panic
	if err := WriteLogEntry(nil, LOG_LEVEL_INFO, "x", nil); err != nil {
		t.Fatal(err)
	}
}

func TestFileLogerConcurrentStructured(t *testing.T) {
	fname := filepath.Join(t.TempDir(), "c.log")
	fl, err := NewFileLoger(fname)
	if err != nil {
		t.Fatal(err)
	}
	defer fl.Close()
	fl.SetFormat(LOG_FORMAT_JSON)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				fl.WriteLogEntry(NewLogEntry(LOG_LEVEL_INFO, "并发").WithField("n", n))
			}
		}(i)
	}
	wg.Wait()
	fl.Flush()
	lines, _ := fl.ReadLogs()
	if len(lines) != 160 {
		t.Fatalf("应有160条，实际 %d", len(lines))
	}
}
