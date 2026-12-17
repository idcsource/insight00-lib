package base

import (
	"reflect"
	"testing"
)

func TestCommandSplit(t *testing.T) {
	cases := []struct {
		in   string
		trim bool
		want []string
	}{
		{`a b c`, true, []string{"a", "b", "c"}},
		{`  a   b  `, true, []string{"a", "b"}},
		{`a "b c" d`, true, []string{"a", "b c", "d"}},
		{`a "say \"hi\"" b`, true, []string{"a", `say "hi"`, "b"}},
		{`a "" b`, true, []string{"a", "", "b"}},
		{`a  b`, false, []string{"a", "", "b"}},
		{``, true, []string{}},
	}
	for _, c := range cases {
		got, err := CommandSplit(c.in, c.trim)
		if err != nil {
			t.Fatalf("CommandSplit(%q) err=%v", c.in, err)
		}
		if reflect.DeepEqual(got, c.want) == false {
			t.Errorf("CommandSplit(%q, trim=%v)=%#v want %#v", c.in, c.trim, got, c.want)
		}
	}
	if _, err := CommandSplit(`a "b`, true); err == nil {
		t.Error("未闭合引号应报错")
	}
}

func TestSplitWords(t *testing.T) {
	got := SplitWords("hello world，你好啊。test")
	if len(got) == 0 {
		t.Fatal("不应为空")
	}
	first := got[0]
	if reflect.DeepEqual(first, []string{"hello", "world"}) == false {
		t.Errorf("第一段=%#v", first)
	}
	if reflect.DeepEqual(got[1], []string{"你", "好", "啊"}) == false {
		t.Errorf("第二段=%#v", got[1])
	}
	if SplitWords("") != nil && len(SplitWords("")) != 0 {
		t.Error("空串应返回空")
	}
	if got := SplitWords("abc."); len(got) != 1 || got[0][0] != "abc" {
		t.Errorf("尾部标点未剔除: %#v", got)
	}
}

func TestSaltNoPanic(t *testing.T) {
	if s := EncodeSalt("abc", "", "salt"); s != "" {
		t.Errorf("空stream应返回空，got=%q", s)
	}
	if s := EncodeSalt("", "abcdef", "salt"); s != "" {
		t.Errorf("空str应返回空，got=%q", s)
	}
	// 含stream里没有的字符，旧实现会负下标panic
	if s := EncodeSalt("a#$", "abcdef", "salt"); len(s) != 3 {
		t.Errorf("长度=%d", len(s))
	}
	stream := "0123456789abcdef"
	c := EncodeSalt("abc123", stream, "salt")
	if p := DecodeSalt(c, stream, "salt"); p != "abc123" {
		t.Errorf("解盐结果=%q", p)
	}
}

func TestStrpos(t *testing.T) {
	if strpos("你好abc", "abc") != 2 {
		t.Errorf("strpos=%d", strpos("你好abc", "abc"))
	}
	if strpos("abc", "z") != -1 {
		t.Error("找不到应返回-1")
	}
}
