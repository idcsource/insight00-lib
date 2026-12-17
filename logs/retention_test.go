package logs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Flush 只是栅栏，不应该顺手写一个空行、也不该把条数计数加一
func TestFlushDoesNotWriteEmptyLine(t *testing.T) {
	dir := t.TempDir()
	fl, err := NewFileLoger(filepath.Join(dir, "a.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer fl.Close()

	for i := 0; i < 3; i++ {
		if err := fl.WriteLog("line"); err != nil {
			t.Fatal(err)
		}
	}
	if err := fl.Flush(); err != nil {
		t.Fatal(err)
	}
	logs, err := fl.ReadLogs()
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 3 {
		t.Fatalf("Flush 之后应还是 3 行，实际 %d: %#v", len(logs), logs)
	}
	for _, l := range logs {
		if strings.TrimSpace(l) == "" {
			t.Fatalf("出现了空行: %#v", logs)
		}
	}
}

// 轮转必须按保留数清理旧文件，否则长期运行会把磁盘写满
func TestLogRotationKeepsBounded(t *testing.T) {
	dir := t.TempDir()
	fl, err := NewFileLoger(filepath.Join(dir, "b.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer fl.Close()
	fl.SetCountPerFile(2)
	fl.SetKeepFiles(2)

	for i := 0; i < 12; i++ {
		if err := fl.WriteLog("x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := fl.Flush(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)

	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	rotated := 0
	for _, ent := range ents {
		if strings.HasPrefix(ent.Name(), "b.log_") {
			rotated++
		}
	}
	if rotated > 3 {
		t.Fatalf("保留 2 个轮转文件，实际留下 %d 个", rotated)
	}
	if rotated == 0 {
		t.Fatalf("应该发生过轮转，实际一个轮转文件都没有")
	}
}

// 清理只认轮转命名，别把同目录的其他文件删了
func TestCleanOldFilesOnlyTouchesRotated(t *testing.T) {
	dir := t.TempDir()
	keepMe := filepath.Join(dir, "b.log_backup")
	if err := os.WriteFile(keepMe, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "c.log")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	fl, err := NewFileLoger(filepath.Join(dir, "b.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer fl.Close()
	fl.SetCountPerFile(1)
	fl.SetKeepFiles(1)
	for i := 0; i < 4; i++ {
		_ = fl.WriteLog("x")
	}
	_ = fl.Flush()

	for _, p := range []string{keepMe, other} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("不该被删的文件没了: %s", p)
		}
	}
}

func TestIsRotatedName(t *testing.T) {
	good := []string{"2026-12-17_10-00-00", "2026-12-17_10-00-00_2"}
	bad := []string{"backup", "2026-12-17", "2026-12-17_10-00-00.bak", "20261217_100000"}
	for _, s := range good {
		if !isRotatedName(s) {
			t.Fatalf("%q 应被认作轮转文件", s)
		}
	}
	for _, s := range bad {
		if isRotatedName(s) {
			t.Fatalf("%q 不应被认作轮转文件", s)
		}
	}
}
