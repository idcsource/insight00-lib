// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package iendecode 负责"值"和"字节"之间的互相转换：
// 定长整数、浮点、布尔、字符串、切片、map、结构体，以及 JSON 与 gob 两种结构体序列化。
//
// nst 的协议层就是靠它把 head 里的长度字段写成 4 字节大端，业务层再靠它把
// 结构体塞进包体。这里的函数都不做校验和加密，只做排列。
//
// # 整数与浮点
//
// 定长转换一律大端（big endian），转换前后长度固定：
//
//	b := iendecode.Uint32ToBytes(100)   // 4 字节
//	n := iendecode.BytesToUint32(b)     // 100
//
// SingleToBytes / BytesToSingle 处理 float32，带一个 thetype 参数，
// 因为早期的设计允许同一个函数处理多种"单值"，现在一律传 "float32"。
//
// # 切片与 map
//
// SliceToBytes(type, slice) 的 type 必须写成带方括号的完整类型名：
//
//	b, _ := iendecode.SliceToBytes("[]string", []string{"a", "b"})
//	v, _ := iendecode.BytesToSlice("[]string", b)
//
// 只支持一维切片和 map[string]基础类型。元素是结构体时用 gob，见下。
//
// # 结构体
//
// 两条路，别混用：
//
//	// gob：字段必须是导出的，收发两端类型可以不同名但字段要一致
//	b, err := iendecode.StructGobBytes(myStruct)
//	err = iendecode.BytesGobStruct(b, &myStruct)
//
//	// JSON：需要 json tag，跨语言、可读，但比 gob 慢、体积大
//	s, err := iendecode.StructToJson(myStruct)
//	err = iendecode.JsonToStruct(s, &myStruct)
//
// gob 编码出来的字节只保证同版本 Go 之间可解，别拿它当持久化格式。
//
// # 需要留意的地方
//
//   - 所有 BytesToXxx 都不做长度检查，传短了会 panic；协议层要先校验长度再解。
//   - SliceToBytes 的 type 写错（例如只写元素类型）会返回错误而不是猜。
//   - BytesToSlice 返回 interface{}，要自己断言成具体类型。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package iendecode
