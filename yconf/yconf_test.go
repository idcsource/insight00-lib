package yconf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testYaml = `
port: "8080"
https: false
max_routine: 40
rate: 0.75
level: "debug, info ,warn"
blocks:
  - name: a
    path: /a
    token: t1
  - name: b
    path: /b
    token: t2
db:
  main:
    host: 127.0.0.1
    port: 3306
`

func newConf(t *testing.T) *YamlConf {
	t.Helper()
	c := NewYamlConf()
	if err := c.ReadString(testYaml); err != nil {
		t.Fatalf("读取YAML失败: %v", err)
	}
	return c
}

func TestYamlGetValues(t *testing.T) {
	c := newConf(t)
	if s, err := c.GetString("port"); err != nil || s != "8080" {
		t.Fatalf("port=%q err=%v", s, err)
	}
	if b, err := c.GetBool("https"); err != nil || b != false {
		t.Fatalf("https=%v err=%v", b, err)
	}
	// 旧实现按 int 断言，YAML转JSON后是float64，这里必须能取到
	n, err := c.GetInt64("max_routine")
	if err != nil || n != 40 {
		t.Fatalf("max_routine=%d err=%v", n, err)
	}
	if n, err := c.GetInt64("db>main>port"); err != nil || n != 3306 {
		t.Fatalf("db>main>port=%d err=%v", n, err)
	}
	if f, err := c.GetFloat64("rate"); err != nil || f != 0.75 {
		t.Fatalf("rate=%v err=%v", f, err)
	}
	em, err := c.GetEnum("level")
	if err != nil || len(em) != 3 || em[1] != "info" {
		t.Fatalf("level=%v err=%v", em, err)
	}
	if ar, err := c.GetArray("blocks"); err != nil || len(ar) != 2 {
		t.Fatalf("blocks=%v err=%v", ar, err)
	}
}

func TestYamlGetStruct(t *testing.T) {
	c := newConf(t)
	type block struct {
		Name  string `yaml:"name"`
		Path  string `yaml:"path"`
		Token string `yaml:"token"`
	}
	var blocks []block
	if err := c.GetStruct("blocks", &blocks); err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 || blocks[0].Name != "a" || blocks[1].Token != "t2" {
		t.Fatalf("blocks=%#v", blocks)
	}
	if err := c.GetStruct("blocks", blocks); err == nil {
		t.Fatal("非指针应报错")
	}
}

func TestYamlSetAndNode(t *testing.T) {
	c := newConf(t)
	if err := c.SetValue("port", "9090"); err != nil {
		t.Fatal(err)
	}
	if s, _ := c.GetString("port"); s != "9090" {
		t.Fatalf("port=%q", s)
	}
	if err := c.SetValueForce("x>y>z", "deep"); err != nil {
		t.Fatal(err)
	}
	if s, err := c.GetString("x>y>z"); err != nil || s != "deep" {
		t.Fatalf("x>y>z=%q err=%v", s, err)
	}
	sub, err := c.GetNode("db")
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := sub.GetString("main>host"); s != "127.0.0.1" {
		t.Fatalf("host=%q", s)
	}
	sub.SetValue("main>host", "10.0.0.9")
	if s, _ := c.GetString("db>main>host"); s != "10.0.0.9" {
		t.Fatalf("父配置没同步: %q", s)
	}
	if err := c.AddValueInRoot("extra", 1); err != nil {
		t.Fatal(err)
	}
	if err := c.DelValueInRoot("extra"); err != nil {
		t.Fatal(err)
	}
	if c.Has("extra") {
		t.Fatal("extra 应被删除")
	}
}

func TestYamlOutputAndFile(t *testing.T) {
	c := newConf(t)
	out, err := c.OutputYaml()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "max_routine") == false {
		t.Fatalf("YAML输出异常: %s", out)
	}
	dir := t.TempDir()
	fname := filepath.Join(dir, "conf.yaml")
	if err := c.WriteFile(fname); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fname)
	if err != nil {
		t.Fatal(err)
	}
	c2 := NewYamlConf()
	if err := c2.ReadFile(fname); err != nil {
		t.Fatalf("回读失败: %v\n%s", err, data)
	}
	if s, _ := c2.GetString("port"); s != "8080" {
		t.Fatalf("回读 port=%q", s)
	}
	if n, err := c2.GetInt64("max_routine"); err != nil || n != 40 {
		t.Fatalf("回读 max_routine=%d err=%v", n, err)
	}
}

// MarshalBinary/UnmarshalBinary 必须对称：旧实现一个产出YAML、一个按JSON解析
func TestYamlBinarySymmetric(t *testing.T) {
	c := newConf(t)
	data, err := c.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	c2 := NewYamlConf()
	if err := c2.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary 失败: %v\n%s", err, data)
	}
	if s, _ := c2.GetString("port"); s != "8080" {
		t.Fatalf("port=%q", s)
	}
	if n, _ := c2.GetInt64("db>main>port"); n != 3306 {
		t.Fatalf("port=%d", n)
	}
}

func TestYamlBadInput(t *testing.T) {
	c := NewYamlConf()
	if err := c.ReadString("a: b: c"); err == nil {
		t.Fatal("非法YAML应报错")
	}
	if err := c.ReadFile(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("文件不存在应报错")
	}
	if err := c.ReadString(""); err != nil {
		t.Fatalf("空YAML应视为空配置: %v", err)
	}
	if _, err := c.GetString("any"); err == nil {
		t.Fatal("空配置取值应报错")
	}
	// 零值实例也要能用
	var zero YamlConf
	if _, err := zero.GetString("a"); err == nil {
		t.Fatal("零值实例取值应报错而不是panic")
	}
}
