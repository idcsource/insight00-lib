// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package jconf 用 JSON 文件做配置，把"层级节点"当成 key 来读写。
//
// 一个配置文件读进来是一个 map[string]interface{}，节点用 > 分隔：
// "server>port" 指的是 {"server": {"port": ...}} 里的 port。
// 空节点 "" 表示根节点本身，配合 GetStruct / GetValue 可以一次拿出整棵树。
//
// # 读配置
//
//	conf := jconf.NewJsonConf()
//	if err := conf.ReadFile("/etc/myapp/config.json"); err != nil {
//		log.Fatal(err)
//	}
//	port, err := conf.GetString("server>port")
//
//	// 整棵树直接映到结构体上（字段名要和 JSON key 对上，或用 json tag）
//	var cfg myConfig
//	err = conf.GetStruct("", &cfg)
//
// # 写配置
//
//	conf.SetValue("server>port", "8080")        // 父节点不存在时返回错误
//	conf.SetValueForce("server>port", "8080")   // 父节点不存在时自动建出来
//	conf.WriteFile("/etc/myapp/config.json")    // 写文件（覆盖）
//
// # 库内其它包的用法
//
// webs 的 Configer 接口就是按这个包的方法集定义的，所以 webs.NewWeb 收的
// 就是一个 *jconf.JsonConf。yconf 是同一套接口的 YAML 版本。
//
// # 需要留意的地方
//
//   - 节点值都是 interface{}，GetString 之类是"能转就转"（数字也能读成字符串），
//     类型不对会返回错误而不是 panic。
//   - GetNode 返回的是父 map 里的同一个子 map，改它等于改原配置；
//     要一份独立副本就 OutputJson 再 ReadString。
//   - OutputJson 用 tab 缩进，写进测试的 Output 注释里容易被吞掉，断言时注意。
//   - GetEnum 接受逗号分隔的字符串，也接受 JSON 数组。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package jconf
