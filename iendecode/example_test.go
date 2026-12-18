// iendecode 包的可运行示例：`go test -run Example -v ./iendecode`。
// 示例用外部包视角写，跟调用方看到的一致。
package iendecode_test

import (
	"fmt"

	"github.com/idcsource/insight00-lib/iendecode"
)

// 定长类型走 BigEndian，字节数固定。BytesToXxx 不检查长度，
// 所以拼接/拆包时长度要自己算好。
func ExampleInt64ToBytes() {
	b := iendecode.Int64ToBytes(int64(258))
	fmt.Println(len(b), b)
	fmt.Println(iendecode.BytesToInt64(b))

	// 负数用补码，转回来还是负数
	fmt.Println(iendecode.BytesToInt64(iendecode.Int64ToBytes(-2)))

	// 短类型占的字节数
	fmt.Println(len(iendecode.Uint16ToBytes(7)), len(iendecode.Uint8ToBytes(7)), len(iendecode.BoolToBytes(true)))

	// Output:
	// 8 [0 0 0 0 0 0 1 2]
	// 258
	// -2
	// 2 1 1
}

// 自己拼一个帧：长度头 + 正文。这正是 nst 的帧格式做法。
func ExampleUint32ToBytes() {
	body := []byte("hello")
	frame := append(iendecode.Uint32ToBytes(uint32(len(body))), body...)
	fmt.Println(len(frame))

	head := iendecode.BytesToUint32(frame[:4])
	fmt.Println(head, string(frame[4:4+head]))

	// Output:
	// 9
	// 5 hello
}

// 类型名在运行时才知道的场合，用 SingleToBytes / BytesToSingle。
func ExampleSingleToBytes() {
	b, err := iendecode.SingleToBytes("int64", int64(42))
	fmt.Println(len(b), err)

	v, err := iendecode.BytesToSingle("int64", b)
	fmt.Println(v, err)

	// 返回的是 interface{}，用之前要断言
	n, ok := v.(int64)
	fmt.Println(n, ok)

	// 传了不支持的类型（结构体、切片等）会报错
	_, err = iendecode.SingleToBytes("string", struct{}{})
	fmt.Println(err != nil)

	// Output:
	// 8 <nil>
	// 42 <nil>
	// 42 true
	// true
}

// 切片：type 要写成 "[]元素类型"，帧里带元素个数。
func ExampleSliceToBytes() {
	b, err := iendecode.SliceToBytes("[]string", []string{"a", "bc", ""})
	fmt.Println(err)

	v, err := iendecode.BytesToSlice("[]string", b)
	fmt.Println(v, err)

	// Output:
	// <nil>
	// [a bc ] <nil>
}

// 结构体用 gob：字段必须是导出的，接收方要用同一种类型。
func ExampleStructGobBytes() {
	type point struct {
		X, Y int
	}
	b, err := iendecode.StructGobBytes(point{1, 2})
	fmt.Println(err)

	var got point
	err = iendecode.BytesGobStruct(b, &got)
	fmt.Println(got, err)

	// Output:
	// <nil>
	// {1 2} <nil>
}

// 想给前端看或者塞进配置，用 JSON。
func ExampleStructToJson() {
	type user struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	s, err := iendecode.StructToJson(user{Name: "Stephen", Age: 30})
	fmt.Println(s, err)

	var u user
	err = iendecode.JsonToStruct(`{"name":"Fire","age":18}`, &u)
	fmt.Println(u.Name, u.Age, err)

	// Output:
	// {"name":"Stephen","age":30} <nil>
	// Fire 18 <nil>
}
