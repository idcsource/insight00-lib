package base

import (
	"strings"
	"testing"
)

func TestStringInSliceNotMutate(t *testing.T) {
	list := []string{"c", "a", "b"}
	if StringInSlice(list, "b") == false {
		t.Fatal("应能查到 b")
	}
	if list[0] != "c" || list[1] != "a" || list[2] != "b" {
		t.Fatalf("入参被就地排序了: %v", list)
	}
	if StringInSlice(list, "z") == true {
		t.Fatal("不应查到 z")
	}
}

func TestIsAbsPath(t *testing.T) {
	cases := map[string]bool{
		"/a/b":       true,
		"a/b":        false,
		`C:\a\b`:     true,
		"C:/a":       true,
		"./a":        false,
		"":           false,
		`\\host\dir`: true, // UNC 在 Windows 上由 filepath.IsAbs 判定
	}
	for in, want := range cases {
		if got := IsAbsPath(in); got != want {
			t.Errorf("IsAbsPath(%q)=%v want %v", in, got, want)
		}
	}
}

func TestDirMustEndAndLocal(t *testing.T) {
	if DirMustEnd("/a") != "/a/" {
		t.Fatal("DirMustEnd 未补斜线")
	}
	if DirMustEnd("/a/") != "/a/" {
		t.Fatal("DirMustEnd 重复补斜线")
	}
	if DirMustEnd(`C:\a\`) != `C:\a\` {
		t.Fatal("Windows 分隔符被重复处理")
	}
	abs := LocalPath("/tmp/x")
	if strings.HasSuffix(abs, "/") == false {
		t.Fatalf("LocalPath 应以斜线结尾: %q", abs)
	}
	rel := LocalPath("sub/")
	if IsAbsPath(rel) == false {
		t.Fatalf("相对路径应被补成绝对路径: %q", rel)
	}
	if GetCurrPath() == "" {
		t.Fatal("GetCurrPath 不应为空")
	}
}

func TestSplitUrl(t *testing.T) {
	urla, para := SplitUrl("/news/list/:id=12/:type=hot/")
	if len(urla) != 2 || urla[0] != "news" || urla[1] != "list" {
		t.Fatalf("urla=%v", urla)
	}
	if para["id"] != "12" || para["type"] != "hot" {
		t.Fatalf("para=%v", para)
	}
	if _, p := SplitUrl("/"); len(p) != 0 {
		t.Fatalf("空参数被解析出来了: %v", p)
	}
}

func TestGetRandLength(t *testing.T) {
	for _, n := range []int{0, 1, 7, 40} {
		if s := GetRand(n); len(s) != n {
			t.Errorf("GetRand(%d) 长度=%d", n, len(s))
		}
	}
	a, b := GetRand(32), GetRand(32)
	if a == b {
		t.Error("两次随机结果相同")
	}
	if _, err := GetRandSafe(-1); err != nil {
		t.Errorf("负长度不应报错: %v", err)
	}
}

func TestUnid(t *testing.T) {
	if s := Unid(0); s != "" {
		t.Fatalf("length=0 应返回空串，got=%q", s)
	}
	s := Unid(2, "salt")
	if len(s) != 80 {
		t.Fatalf("Unid(2) 长度应为80，got=%d", len(s))
	}
	if Unid(1, "x") == Unid(1, "x") {
		t.Fatal("两次 Unid 不应相同")
	}
}

func TestGetRandNumBound(t *testing.T) {
	if GetRandNum(0) != 0 || GetRandNum(-5) != 0 {
		t.Fatal("max<=0 应返回0")
	}
	for i := 0; i < 1000; i++ {
		if n := GetRandNum(3); n < 0 || n >= 3 {
			t.Fatalf("越界: %d", n)
		}
	}
}

func TestGCMRoundTrip(t *testing.T) {
	key, err := NewAESKey(32)
	if err != nil {
		t.Fatal(err)
	}
	c, err := EncryptGCM(key, []byte("洞悉 0+0"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecryptGCM(key, c)
	if err != nil {
		t.Fatal(err)
	}
	if string(p) != "洞悉 0+0" {
		t.Fatalf("解密结果=%q", p)
	}
	bad, _ := NewAESKey(16)
	if _, err := DecryptGCM(bad, c); err == nil {
		t.Fatal("错误密钥应当解密失败")
	}
	if _, err := NewAESKey(10); err == nil {
		t.Fatal("非法密钥长度应报错")
	}
	if _, err := DecryptGCM(key, []byte("x")); err == nil {
		t.Fatal("密文过短应报错")
	}
}
