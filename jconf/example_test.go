// jconf 包的可运行示例：`go test -run Example -v ./jconf`。
package jconf_test

import (
	"fmt"
	"strings"

	"github.com/idcsource/insight00-lib/jconf"
)

// 从 JSON 字符串读配置，按 "父>子" 的节点路径取值。
func ExampleNewJsonConf() {
	conf := jconf.NewJsonConf()
	err := conf.ReadString(`{
		"port": "8080",
		"db": {"host": "127.0.0.1", "max_conn": 20},
		"debug": true
	}`)
	fmt.Println(err)

	port, err := conf.GetString("port")
	fmt.Println(port, err)

	// JSON 里的数字读成 int64 也可以，GetInt64 容忍 float64 / 字符串
	max, err := conf.GetInt64("db>max_conn")
	fmt.Println(max, err)

	debug, err := conf.GetBool("debug")
	fmt.Println(debug, err)

	// 节点不存在返回错误，不 panic
	_, err = conf.GetString("db>nope")
	fmt.Println(err != nil)

	// Output:
	// <nil>
	// 8080 <nil>
	// 20 <nil>
	// true <nil>
	// true
}

// 改配置：SetValue 要求父节点已存在（叶子本身可以是新键），
// SetValueForce 会连带把中间层级一起建出来。
func ExampleJsonConf_SetValue() {
	conf := jconf.NewJsonConf()
	_ = conf.ReadString(`{"server":{"port":"8080"}}`)

	// 已有节点，直接改
	err := conf.SetValue("server>port", "9090")
	p, _ := conf.GetString("server>port")
	fmt.Println(err, p)

	// 父节点存在时，SetValue 可以直接加一个新的叶子
	err = conf.SetValue("server>timeout", 30)
	t, _ := conf.GetInt64("server>timeout")
	fmt.Println(err, t)

	// 但父节点不存在就不行，这层要用 SetValueForce 自动创建
	err = conf.SetValue("cache>ttl", 60)
	fmt.Println(err != nil)
	err = conf.SetValueForce("cache>ttl", 60)
	ttl, _ := conf.GetInt64("cache>ttl")
	fmt.Println(err, ttl)

	// AddValue 在某个节点下面加一项，AddValueInRoot 在根上加
	_ = conf.AddValue("server", "tls", false)
	_ = conf.AddValueInRoot("name", "little_web")
	name, _ := conf.GetString("name")
	fmt.Println(name, conf.Has("server>tls"))

	// Output:
	// <nil> 9090
	// <nil> 30
	// true
	// <nil> 60
	// little_web true
}

// 一整块装进结构体，适合"启动时读一次"的强类型配置。
func ExampleJsonConf_GetStruct() {
	type dbConf struct {
		Host    string `json:"host"`
		MaxConn int64  `json:"max_conn"`
	}
	type conf struct {
		Port string `json:"port"`
		DB   dbConf `json:"db"`
	}

	c := jconf.NewJsonConf()
	_ = c.ReadString(`{"port":"8080","db":{"host":"127.0.0.1","max_conn":20}}`)

	var got conf
	err := c.GetStruct("", &got) // node 传空表示整个根
	fmt.Println(err)
	fmt.Println(got.Port, got.DB.Host, got.DB.MaxConn)

	// 也可以只取一个子树
	var db dbConf
	err = c.GetStruct("db", &db)
	fmt.Println(err, db.MaxConn)

	// Output:
	// <nil>
	// 8080 127.0.0.1 20
	// <nil> 20
}

// 枚举在本包里是"逗号分隔的字符串"，不是 JSON 数组。
func ExampleJsonConf_GetEnum() {
	c := jconf.NewJsonConf()
	_ = c.ReadString(`{"level":"debug,info,warn"}`)

	em, err := c.GetEnum("level")
	fmt.Println(em, len(em), err)

	// Output:
	// [debug info warn] 3 <nil>
}

// GetNode 取子树；注意它和父配置共享同一份数据，改子节点等于改父节点。
func ExampleJsonConf_GetNode() {
	c := jconf.NewJsonConf()
	_ = c.ReadString(`{"db":{"host":"127.0.0.1","max_conn":20}}`)

	sub, err := c.GetNode("db")
	fmt.Println(err)

	_ = sub.SetValue("max_conn", 50)
	v, _ := c.GetInt64("db>max_conn")
	fmt.Println(v) // 父配置也变了

	// 要独立副本就走一次序列化
	s, _ := sub.OutputJson()
	copyConf := jconf.NewJsonConf()
	_ = copyConf.ReadString(s)
	_ = copyConf.SetValue("max_conn", 99)
	v, _ = c.GetInt64("db>max_conn")
	fmt.Println(v) // 还是 50

	// Output:
	// <nil>
	// 50
	// 50
}

// 用 map 直接构造，或者从空配置开始逐项填。
func ExampleNewJsonConfFromMap() {
	c := jconf.NewJsonConfFromMap(map[string]interface{}{
		"port": "8080",
		"db":   map[string]interface{}{"host": "127.0.0.1"},
	})

	p, _ := c.GetString("port")
	h, _ := c.GetString("db>host")
	fmt.Println(p, h)

	s, err := c.OutputJson()
	fmt.Println(err != nil)
	fmt.Println(strings.Contains(s, `"port": "8080"`), strings.Contains(s, `"host": "127.0.0.1"`))
}
