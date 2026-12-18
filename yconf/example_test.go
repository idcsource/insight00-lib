// yconf 包的可运行示例：`go test -run Example -v ./yconf`。
// yconf 是 jconf 的 YAML 薄封装，节点语法与取值规则完全一致。
package yconf_test

import (
	"fmt"
	"strings"

	"github.com/idcsource/insight00-lib/yconf"
)

// 读 YAML：节点路径同样用 "父>子"。
func ExampleNewYamlConf() {
	c := yconf.NewYamlConf()
	err := c.ReadString(`
port: "8080"
web:
  static: /var/www/
  max_routine: 100
debug: true
`)
	fmt.Println(err)

	port, err := c.GetString("port")
	fmt.Println(port, err)

	static, err := c.GetString("web>static")
	fmt.Println(static, err)

	// YAML 里没写引号的数字会被当成整数，GetInt64 能直接取
	max, err := c.GetInt64("web>max_routine")
	fmt.Println(max, err)

	debug, err := c.GetBool("debug")
	fmt.Println(debug, err)

	// Output:
	// <nil>
	// 8080 <nil>
	// /var/www/ <nil>
	// 100 <nil>
	// true <nil>
}

// 改值再写回 YAML。WriteFile 输出的是 YAML，OutputJson 给的是 JSON。
func ExampleYamlConf_SetValue() {
	c := yconf.NewYamlConf()
	_ = c.ReadString("port: \"8080\"\nweb:\n  static: /var/www/\n")

	_ = c.SetValue("port", "9090")
	_ = c.SetValueForce("web>timeout", 30)

	port, _ := c.GetString("port")
	fmt.Println(port)

	out, err := c.OutputYaml()
	fmt.Println(err)
	fmt.Println(strings.Contains(out, "9090"), strings.Contains(out, "timeout: 30"))

	// Output:
	// 9090
	// <nil>
	// true true
}

// 整块装进结构体（node 传空表示整个根）。
func ExampleYamlConf_GetStruct() {
	type conf struct {
		Port string `yaml:"port"`
		Web  struct {
			Static     string `yaml:"static"`
			MaxRoutine int64  `yaml:"max_routine"`
		} `yaml:"web"`
	}

	c := yconf.NewYamlConf()
	_ = c.ReadString("port: \"8080\"\nweb:\n  static: /var/www/\n  max_routine: 100\n")

	var got conf
	err := c.GetStruct("", &got)
	fmt.Println(err)
	fmt.Println(got.Port, got.Web.Static, got.Web.MaxRoutine)

	// Output:
	// <nil>
	// 8080 /var/www/ 100
}

// 二进制序列化，方便把配置塞进 nst 的帧或者存进数据库。
func ExampleYamlConf_MarshalBinary() {
	c := yconf.NewYamlConf()
	_ = c.ReadString("port: \"8080\"\n")

	b, err := c.MarshalBinary()
	fmt.Println(err, len(b) > 0)

	other := yconf.NewYamlConf()
	err = other.UnmarshalBinary(b)
	p, _ := other.GetString("port")
	fmt.Println(err, p)

	// Output:
	// <nil> true
	// <nil> 8080
}
