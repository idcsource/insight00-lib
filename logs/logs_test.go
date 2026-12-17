package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRunLogerBasic(t *testing.T) {
	rl, err := NewRunLoger(3)
	if err != nil {
		t.Fatal(err)
	}
	// 还没写过日志时读最后一条不能panic、也不该报错
	if l, err := rl.ReadLast(); err != nil || l != "" {
		t.Fatalf("空日志 ReadLast=%q err=%v", l, err)
	}
	if logs, _ := rl.ReadLogs(); len(logs) != 0 {
		t.Fatalf("空日志应为空: %v", logs)
	}

	for i := 1; i <= 5; i++ {
		rl.WriteLog(fmt.Sprintf("log%d", i))
	}
	logs, _ := rl.ReadLogs()
	if len(logs) != 3 {
		t.Fatalf("应只保留3条，实际%d", len(logs))
	}
	// 环形缓冲：保留的是最后写入的3条，且按时间顺序
	for i, want := range []string{"log3", "log4", "log5"} {
		if strings.HasSuffix(logs[i], want) == false {
			t.Fatalf("第%d条=%q 期望包含 %q", i, logs[i], want)
		}
	}
	last, _ := rl.ReadLast()
	if strings.HasSuffix(last, "log5") == false {
		t.Fatalf("ReadLast=%q", last)
	}
	rl.Close()
}

func TestRunLogerZeroMax(t *testing.T) {
	// 旧实现 make([]string, 0) 之后 WriteLog 会 index out of range
	rl, err := NewRunLoger(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := rl.WriteLog("x"); err != nil {
		t.Fatal(err)
	}
	if last, _ := rl.ReadLast(); strings.HasSuffix(last, "x") == false {
		t.Fatalf("ReadLast=%q", last)
	}
}

func TestRunLogerConcurrent(t *testing.T) {
	rl, _ := NewRunLoger(64)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				rl.WriteLog(fmt.Sprintf("%d-%d", n, j))
				rl.ReadLogs()
			}
		}(i)
	}
	wg.Wait()
	if logs, _ := rl.ReadLogs(); len(logs) != 64 {
		t.Fatalf("应写满64条，实际%d", len(logs))
	}
}

func TestFileLogerWriteRead(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "test.log")
	fl, err := NewFileLoger(name)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err = fl.WriteLog(fmt.Sprintf("line%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err = fl.Flush(); err != nil {
		t.Fatal(err)
	}
	logs, err := fl.ReadLogs()
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 3 {
		t.Fatalf("应读到3条，实际%d: %v", len(logs), logs)
	}
	if strings.Contains(logs[0], "line0") == false {
		t.Fatalf("第一条=%q", logs[0])
	}
	last, _ := fl.ReadLast()
	if strings.Contains(last, "line2") == false {
		t.Fatalf("ReadLast=%q", last)
	}
	if fl.LastError() != nil {
		t.Fatalf("写日志报错: %v", fl.LastError())
	}
	fl.Close()
	// 关闭后继续写应返回错误，而不是panic或静默丢数据
	if err := fl.WriteLog("after close"); err == nil {
		t.Fatal("关闭后写入应报错")
	}
	fl.Close() // 重复关闭不应panic
}

func TestFileLogerRotation(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "rot.log")
	fl, err := NewFileLoger(name)
	if err != nil {
		t.Fatal(err)
	}
	fl.SetCountPerFile(2)
	for i := 0; i < 5; i++ {
		if err = fl.WriteLog(fmt.Sprintf("w%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err = fl.Flush(); err != nil {
		t.Fatal(err)
	}
	logs, _ := fl.ReadLogs()
	if len(logs) != 1 {
		t.Fatalf("轮转后当前文件应只剩1条，实际%d", len(logs))
	}
	files, _ := filepath.Glob(name + "_*")
	if len(files) != 2 {
		t.Fatalf("应产生2个历史文件，实际%d: %v", len(files), files)
	}
	for _, one := range files {
		if strings.Contains(filepath.Base(one), ":") {
			t.Fatalf("备份文件名不能含冒号（Windows下非法）: %s", one)
		}
	}
	fl.Close()
}

func TestFileLogerAppendExisting(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "append.log")
	if err := os.WriteFile(name, []byte("old1\nold2\n"), 0660); err != nil {
		t.Fatal(err)
	}
	fl, err := NewFileLoger(name)
	if err != nil {
		t.Fatal(err)
	}
	fl.WriteLog("new")
	fl.Flush()
	logs, _ := fl.ReadLogs()
	if len(logs) != 3 {
		t.Fatalf("应读到3条，实际%d: %v", len(logs), logs)
	}
	fl.Close()
}

func TestFileLogerConcurrent(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "conc.log")
	fl, err := NewFileLoger(name)
	if err != nil {
		t.Fatal(err)
	}
	fl.SetCountPerFile(100000)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				fl.WriteLog(fmt.Sprintf("%d-%d", n, j))
			}
		}(i)
	}
	wg.Wait()
	fl.Flush()
	logs, err := fl.ReadLogs()
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 160 {
		t.Fatalf("应写入160条，实际%d", len(logs))
	}
	fl.Close()
}
