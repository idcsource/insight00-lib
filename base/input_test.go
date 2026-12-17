package base

import (
	"strings"
	"testing"
)

func TestTextEscape(t *testing.T) {
	ip := NewInputProcessor()
	got, err := ip.Text(`<a href="x">&|`+"`", true, 0, 0)
	if err != 0 {
		t.Fatalf("Text err=%d", err)
	}
	want := "&lt;a href=&quot;x&quot;&gt;&amp;&brvbar;&acute;"
	if got != want {
		t.Fatalf("转义结果不对\n got=%q\nwant=%q", got, want)
	}
	if strings.Contains(got, "&guot;") {
		t.Fatal("出现了坏实体 &guot;")
	}
}

// 长度必须按原始输入判断，转义后变长不应误判超长
func TestTextLengthBeforeEscape(t *testing.T) {
	ip := NewInputProcessor()
	if _, err := ip.Text("<<<", false, 0, 3); err != 0 {
		t.Fatalf("原始长度3不应超限，err=%d", err)
	}
	if _, err := ip.Text("<<", false, 3, 0); err != 2 {
		t.Fatalf("原始长度2应短于下限，err=%d", err)
	}
	if _, err := ip.Text("", false, 0, 10); err != 1 {
		t.Fatalf("不允许为空时应报1，err=%d", err)
	}
	if _, err := ip.Text("  ", true, 0, 10); err != 0 {
		t.Fatalf("允许为空时应通过，err=%d", err)
	}
}

func TestTextRuneCount(t *testing.T) {
	ip := NewInputProcessor()
	// 3个汉字=9字节
	if _, err := ip.Text("你好啊", false, 0, 3); err != 3 {
		t.Fatalf("默认按字节应超限，err=%d", err)
	}
	ip.SetRuneCount(true)
	if _, err := ip.Text("你好啊", false, 0, 3); err != 0 {
		t.Fatalf("按字符计应通过，err=%d", err)
	}
}

func TestEscapeOff(t *testing.T) {
	ip := NewInputProcessor()
	ip.SetEscape(false)
	got, _ := ip.Text("<b>", true, 0, 0)
	if got != "<b>" {
		t.Fatalf("关闭转义后应原样返回，got=%q", got)
	}
}

func TestEmail(t *testing.T) {
	ip := NewInputProcessor()
	okList := []string{"a@b.com", "first.last@sub.example.cn", "a_b+c@d-e.org"}
	badList := []string{"a@b", "a@b.c", "@b.com", "a b@c.com", "a@b..com", "a@b.comx1"}
	for _, one := range okList {
		if _, err := ip.Email(one, false, 0, 100); err != 0 {
			t.Errorf("应通过: %q err=%d", one, err)
		}
	}
	for _, one := range badList {
		if _, err := ip.Email(one, false, 0, 100); err == 0 {
			t.Errorf("应拒绝: %q", one)
		}
	}
}

func TestUrl(t *testing.T) {
	ip := NewInputProcessor()
	cases := map[string]string{
		"example.com/x":      "http://example.com/x",
		"https://example.cn": "https://example.cn",
		"ftp://a.b/c":        "ftp://a.b/c",
	}
	for in, want := range cases {
		got, err := ip.Url(in, false, 0, 200)
		if err != 0 || got != want {
			t.Errorf("Url(%q)=%q err=%d want=%q", in, got, err, want)
		}
	}
	for _, bad := range []string{"javascript://alert(1)", "data://x", "vbscript://x"} {
		if _, err := ip.Url(bad, false, 0, 200); err != 4 {
			t.Errorf("危险协议应被拒绝: %q err=%d", bad, err)
		}
	}
}

func TestMarkAndEnum(t *testing.T) {
	ip := NewInputProcessor()
	if _, err := ip.Mark("abc-1_2", false, 0, 20); err != 0 {
		t.Fatalf("Mark应通过 err=%d", err)
	}
	if _, err := ip.Mark("abc 1", false, 0, 20); err != 4 {
		t.Fatalf("Mark应拒绝空格 err=%d", err)
	}
	got, err := ip.StringEnum("b", false, []string{"a", "b"})
	if err != 0 || got != "b" {
		t.Fatalf("StringEnum 应返回值，got=%q err=%d", got, err)
	}
	if got, err := ip.StringEnum("c", false, []string{"a", "b"}); err != 2 || got != "" {
		t.Fatalf("StringEnum 应拒绝，got=%q err=%d", got, err)
	}
}

func TestIntFloatZeroMaxMeansUnlimited(t *testing.T) {
	ip := NewInputProcessor()
	if n, err := ip.Int("42", false, 0, 0); err != 0 || n != 42 {
		t.Fatalf("max=0 应视为不限，n=%d err=%d", n, err)
	}
	if _, err := ip.Int("-1", false, 0, 100); err != 3 {
		t.Fatalf("小于下限应报3，err=%d", err)
	}
	if _, err := ip.Int("abc", false, 0, 100); err != 2 {
		t.Fatalf("非数字应报2，err=%d", err)
	}
	if f, err := ip.Float("3.5", false, 0, 0); err != 0 || f != 3.5 {
		t.Fatalf("Float 结果不对 f=%v err=%d", f, err)
	}
	if _, err := ip.Float("100.5", false, 0, 100); err != 3 {
		t.Fatalf("超过上限应报3，err=%d", err)
	}
}

func TestPassword(t *testing.T) {
	ip := NewInputProcessor()
	good := strings.Repeat("a1", 20)
	if _, err := ip.Password(good, false); err != 0 {
		t.Fatalf("40位十六进制应通过 err=%d", err)
	}
	if _, err := ip.Password(strings.Repeat("z", 40), false); err != 2 {
		t.Fatalf("非十六进制应报2 err=%d", err)
	}
	if _, err := ip.PasswordTwo(good, strings.Repeat("b2", 20), false); err != 3 {
		t.Fatalf("两次不一致应报3 err=%d", err)
	}
}

func TestEditorIn(t *testing.T) {
	ip := NewInputProcessor()
	in := `<p onclick="x">ok</p><script>alert(1)</script><iframe src=//e.com></iframe>`
	got, err := ip.EditorIn(in, false, 0, 0)
	if err != 0 {
		t.Fatalf("err=%d", err)
	}
	if strings.Contains(strings.ToLower(got), "<script") || strings.Contains(strings.ToLower(got), "<iframe") {
		t.Fatalf("危险标签未清理: %q", got)
	}
	if !strings.Contains(got, "ok") {
		t.Fatalf("正常内容被误删: %q", got)
	}
}

func TestTextareaOut(t *testing.T) {
	ip := NewInputProcessor()
	if got := ip.TextareaOut("a\r\nb", true); got != "<p>a</p><p>b</p>" {
		t.Fatalf("got=%q", got)
	}
	if got := ip.TextareaOut("a\r\nb", false); got != "a<br>b" {
		t.Fatalf("got=%q", got)
	}
}
