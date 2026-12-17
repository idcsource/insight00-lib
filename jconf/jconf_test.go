package jconf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testJson = `{
	"port": "8080",
	"https": false,
	"max_routine": 40,
	"rate": 0.75,
	"level": " debug , info ,warn ",
	"blocks": [
		{"name": "a", "path": "/a", "token": "t1"},
		{"name": "b", "path": "/b", "token": "t2"}
	],
	"db": {
		"main": {"host": "127.0.0.1", "port": 3306},
		"log": {"host": "127.0.0.2", "port": 3307}
	}
}`

func newConf(t *testing.T) *JsonConf {
	t.Helper()
	c := NewJsonConf()
	if err := c.ReadString(testJson); err != nil {
		t.Fatalf("读取配置失败: %v", err)
	}
	return c
}

func TestGetValues(t *testing.T) {
	c := newConf(t)

	if s, err := c.GetString("port"); err != nil || s != "8080" {
		t.Fatalf("port=%q err=%v", s, err)
	}
	if b, err := c.GetBool("https"); err != nil || b != false {
		t.Fatalf("https=%v err=%v", b, err)
	}
	// JSON里的数字是float64，必须能取出整数
	if n, err := c.GetInt64("max_routine"); err != nil || n != 40 {
		t.Fatalf("max_routine=%d err=%v", n, err)
	}
	if f, err := c.GetFloat64("rate"); err != nil || f != 0.75 {
		t.Fatalf("rate=%v err=%v", f, err)
	}
	// 嵌套节点
	if n, err := c.GetInt64("db>main>port"); err != nil || n != 3306 {
		t.Fatalf("db>main>port=%d err=%v", n, err)
	}
	// 枚举会去掉空格
	em, err := c.GetEnum("level")
	if err != nil {
		t.Fatal(err)
	}
	if len(em) != 3 || em[1] != "info" {
		t.Fatalf("level=%v", em)
	}
	ar, err := c.GetArray("blocks")
	if err != nil || len(ar) != 2 {
		t.Fatalf("blocks=%v err=%v", ar, err)
	}
}

func TestGetStruct(t *testing.T) {
	c := newConf(t)
	type block struct {
		Name  string `json:"name"`
		Path  string `json:"path"`
		Token string `json:"token"`
	}
	var blocks []block
	if err := c.GetStruct("blocks", &blocks); err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 || blocks[1].Name != "b" || blocks[0].Path != "/a" {
		t.Fatalf("blocks=%#v", blocks)
	}
	// 传非指针应报错而不是panic
	if err := c.GetStruct("blocks", blocks); err == nil {
		t.Fatal("非指针应报错")
	}
	// 目标类型不匹配时按json的规则报错或忽略多余字段
	var single block
	if err := c.GetStruct("db>main", &single); err != nil {
		t.Fatalf("多余字段应被忽略: %v", err)
	}
}

func TestGetNode(t *testing.T) {
	c := newConf(t)
	sub, err := c.GetNode("db")
	if err != nil {
		t.Fatal(err)
	}
	if s, err := sub.GetString("main>host"); err != nil || s != "127.0.0.1" {
		t.Fatalf("host=%q err=%v", s, err)
	}
	// GetNode 共享map，改动会反映到父配置
	if err := sub.SetValue("log>host", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if s, _ := c.GetString("db>log>host"); s != "10.0.0.1" {
		t.Fatalf("父配置未同步: %q", s)
	}
	if _, err := c.GetNode("port"); err == nil {
		t.Fatal("对值节点调用GetNode应报错")
	}
}

func TestGetErrors(t *testing.T) {
	c := newConf(t)
	if _, err := c.GetString("nope"); err == nil {
		t.Fatal("不存在的键应报错")
	}
	if _, err := c.GetString("db>nope>x"); err == nil {
		t.Fatal("路径不存在应报错")
	}
	if _, err := c.GetString("port>x"); err == nil {
		t.Fatal("穿过值节点应报错")
	}
	if _, err := c.GetString(""); err == nil {
		t.Fatal("空节点应报错")
	}
	if _, err := c.GetString("db>>main"); err == nil {
		t.Fatal("空段节点应报错")
	}
	if _, err := c.GetInt64("port"); err != nil {
		t.Fatalf("字符串数字应能转整数: %v", err)
	}
	if _, err := c.GetInt64("https"); err == nil {
		t.Log("bool 也能转成整数（0/1），这是刻意容忍")
	}
	if _, err := c.GetString("max_routine"); err == nil {
		t.Fatal("数字不应被当成字符串返回")
	}
	if _, err := c.GetBool("port"); err == nil {
		t.Fatal("非布尔字符串应报错")
	}
}

func TestSetAndDelete(t *testing.T) {
	c := newConf(t)
	if err := c.SetValue("port", "9090"); err != nil {
		t.Fatal(err)
	}
	if s, _ := c.GetString("port"); s != "9090" {
		t.Fatalf("port=%q", s)
	}
	// 未知路径默认报错
	if err := c.SetValue("a>b>c", 1); err == nil {
		t.Fatal("不存在的路径应报错")
	}
	// SetValueForce 会自动建路径
	if err := c.SetValueForce("a>b>c", 1); err != nil {
		t.Fatal(err)
	}
	if n, err := c.GetInt64("a>b>c"); err != nil || n != 1 {
		t.Fatalf("a>b>c=%d err=%v", n, err)
	}
	// 写入map/结构体会展开成节点
	if err := c.SetValue("struct", map[string]interface{}{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	if s, err := c.GetString("struct>k"); err != nil || s != "v" {
		t.Fatalf("struct>k=%q err=%v", s, err)
	}
	if err := c.AddValue("db", "cache", map[string]interface{}{"host": "h"}); err != nil {
		t.Fatal(err)
	}
	if s, _ := c.GetString("db>cache>host"); s != "h" {
		t.Fatalf("db>cache>host=%q", s)
	}
	if err := c.AddValue("db", "cache", "x"); err == nil {
		t.Fatal("重复添加应报错")
	}
	if err := c.AddValue("db>main>host", "x", "y"); err == nil {
		t.Fatal("对值节点添加子节点应报错")
	}
	if err := c.AddValueInRoot("extra", 1); err != nil {
		t.Fatal(err)
	}
	if err := c.AddValueInRoot("extra", 2); err == nil {
		t.Fatal("根节点重复添加应报错")
	}
	if err := c.DelValue("db", "cache"); err != nil {
		t.Fatal(err)
	}
	if c.Has("db>cache") == true {
		t.Fatal("db>cache 应该已被删除")
	}
	if c.Has("db>main") == false {
		t.Fatal("删除兄弟节点不应影响其它节点")
	}
	if err := c.DelValueInRoot("extra"); err != nil {
		t.Fatal(err)
	}
	if c.Has("extra") == true {
		t.Fatal("extra 应该被删除")
	}
	// 幂等删除不报错
	if err := c.DelValueInRoot("notexist"); err != nil {
		t.Fatalf("删除不存在的键不应报错: %v", err)
	}
}

func TestOutputAndFiles(t *testing.T) {
	c := newConf(t)
	out, err := c.OutputJson()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\n\t") == false {
		t.Fatalf("应输出缩进JSON: %q", out)
	}

	dir := t.TempDir()
	fname := filepath.Join(dir, "conf.json")
	if err := c.WriteFile(fname); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fname)
	if err != nil {
		t.Fatal(err)
	}
	c2 := NewJsonConf()
	if err := c2.ReadFile(fname); err != nil {
		t.Fatalf("重新读取失败: %v\n%s", err, data)
	}
	if s, _ := c2.GetString("port"); s != "8080" {
		t.Fatalf("回读 port=%q", s)
	}

	// 非法JSON应报错
	c3 := NewJsonConf()
	if err := c3.ReadString("[1,2,3]"); err == nil {
		t.Fatal("数组不是合法配置根")
	}
	if err := c3.ReadString("{bad json"); err == nil {
		t.Fatal("非法JSON应报错")
	}
	if err := c3.ReadFile(filepath.Join(dir, "nope.json")); err == nil {
		t.Fatal("文件不存在应报错")
	}
}

func TestBinaryRoundTrip(t *testing.T) {
	c := newConf(t)
	data, err := c.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	c2 := NewJsonConf()
	if err := c2.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if s, _ := c2.GetString("port"); s != "8080" {
		t.Fatalf("port=%q", s)
	}
}

func TestReadReplacesContent(t *testing.T) {
	c := newConf(t)
	if err := c.ReadString(`{"only":"one"}`); err != nil {
		t.Fatal(err)
	}
	if c.Has("port") == true {
		t.Fatal("再次读取应替换旧内容")
	}
}
