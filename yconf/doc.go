// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package yconf 用 YAML 文件做配置，接口和 jconf 一一对应，方法名完全一样，
// 所以同一个程序可以只换构造函数就在 JSON 和 YAML 之间切换。
//
// 内部实现是"读 YAML → 转成 map[string]interface{} → 交给 jconf 打理"，
// 所以节点分隔符 ">"、空节点表示根、类型转换规则这些行为都跟 jconf 一致。
//
// # 读配置
//
//	conf := yconf.NewYamlConf()
//	if err := conf.ReadFile("/etc/myapp/config.yaml"); err != nil {
//		log.Fatal(err)
//	}
//	port, err := conf.GetString("server>port")
//
//	// 输出成 YAML 文本
//	s, err := conf.OutputYaml()
//
// # 和 jconf 的差别
//
//   - 多一个 OutputYaml，少一个 OutputJson？不，两个都有：
//     OutputYaml 给出 YAML 文本，OutputJson 仍然给出 JSON 文本。
//   - 写回文件时 yconf 写的是 YAML 格式，键顺序按 map 迭代顺序，不保证稳定。
//   - 依赖第三方库 github.com/goccy/go-yaml。
//
// # 需要留意的地方
//
//   - YAML 的隐式类型（yes/no/on/off 当布尔、1.0 当浮点）在解析阶段就定型，
//     写配置时最好给数字加引号以免和预期不符。
//   - 空文件读进来是空配置，不报错；想判断"配置里有没有这一项"用 Has。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package yconf
