# Package iendecode

一套多种数据类型与 `[]byte` 之间的转换。零第三方依赖，`nst` 的网络帧编解码就建在这套函数上。

## 直接按类型转换

定长类型走 BigEndian，长度固定：

```go
b := iendecode.Int64ToBytes(int64(-1)) // 8 字节
n := iendecode.BytesToInt64(b)         // 需要至少 8 字节，否则 panic
```

| 类型 | 转字节 | 转回 | 字节数 |
| --- | --- | --- | --- |
| `uint64` / `int64` / `uint` / `int` | `Uint64ToBytes` / `Int64ToBytes` / `UintToBytes` / `IntToBytes` | `BytesToUint64` 等 | 8 |
| `uint32` / `int32` | `Uint32ToBytes` / `Int32ToBytes` | `BytesToUint32` / `BytesToInt32` | 4 |
| `uint16` / `int16` | `Uint16ToBytes` / `Int16ToBytes` | `BytesToUint16` / `BytesToInt16` | 2 |
| `uint8` / `int8` | `Uint8ToBytes` / `Int8ToBytes` | `BytesToUint8` / `BytesToInt8` | 1 |
| `bool` | `BoolToBytes` | `BytesToBool` | 1 |
| `[]string` | `SliceStringToBytes` | `BytesToSliceString` | 变长 |

**注意：`BytesToXxx` 系列不检查长度**，直接把切片交给 `binary.BigEndian`，不够长会 panic。这是刻意的——上层（`nst`）在解码前必须自己判长度。`nst/numbyte.go` 就是这么做的：

```go
func BytesToUint64(buf []byte) uint64 {
	if len(buf) < 8 {
		return 0
	}
	return iendecode.BytesToUint64(buf)
}
```

## 带类型名的通用转换

类型名用字符串指定，适合“字段类型存在配置里，运行时才知道”的场景（`nst` 的传输就是这么用的）。

```go
b, err := iendecode.SingleToBytes("int64", int64(42))
v, err := iendecode.BytesToSingle("int64", b) // v 是 interface{}，需要断言
```

三层入口：

| 函数 | 用途 |
| --- | --- |
| `SingleToBytes(type, data)` / `BytesToSingle(type, b)` | 单个值 |
| `SliceToBytes(type, slice)` / `BytesToSlice(type, b)` | 切片，`type` 要写成 `[]元素类型`，如 `[]int64` |
| `MapToBytes(type, m)` / `BytesToMap(type, b)` | map，`type` 写 `map[string]xxx` |

`SingleToBytes` 支持的类型名：

`bool`、`byte`/`uint8`、`int8`、`int16`、`uint16`、`int32`、`uint32`、`int64`、`uint64`、`int`、`uint`、`float32`、`float64`、`complex64`、`complex128`、`string`、`[]byte`、`time.Time`

`SliceToBytes` / `MapToBytes` 支持：

`[]bool`、`[]int`、`[]uint`、`[]int8`、`[]uint8`、`[]int64`、`[]uint64`、`[]float64`、`[]complex128`、`[]string`、`[]time.Time`，
以及 `map[string]string`、`map[string]time.Time`、`map[string]int64`、`map[string]uint64`、`map[string]float64`、`map[string]complex128`。

不在列表里的类型名会返回错误，不会静默返回 nil。切片与 map 的编码都带长度前缀，空切片能正确往返（返回空切片而不是 nil）。

## 结构化数据

```go
b, err := iendecode.ToBinary(struct{ A int }{1})   // encoding/binary，要求定长字段
err = iendecode.FromBinary(b, &v)

gb, err := iendecode.StructGobBytes(obj)          // gob，支持变长/嵌套
err = iendecode.BytesGobStruct(gb, &obj)

js, err := iendecode.StructToJson(obj)            // JSON 字符串
err = iendecode.JsonToStruct(js, &obj)
```

gob 适合进程间传结构体，JSON 适合跨语言；`ToBinary` 只适合字段全是定长类型的结构体。

## 长度与边界

- 编码结果长度是确定的，字节数见上表。
- 解码是**不做长度校验**的，调用方负责。`BytesToSingle` / `BytesToSlice` / `BytesToMap` 会返回错误而不是 panic。
- 旧实现里 `float32`/`float64`/`complex` 的解码必定出错、`data.(int64)` 遇到 `int` 会 panic、`[]time.Time` 按固定 15 字节读但实际是 16 字节，这些都已修正并有对应用例。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleInt64ToBytes` | 定长大端转换与长度 |
| `ExampleUint32ToBytes` | 手写一帧：长度前缀 + 内容 |
| `ExampleSingleToBytes` | 带类型名的通用转换，返回值要断言 |
| `ExampleSliceToBytes` | 切片的 type 必须写 `[]string` 这种完整形式 |
| `ExampleStructGobBytes` | gob 往返结构体 |
| `ExampleStructToJson` | JSON 往返，适合跨语言 |

```bash
go test -run Example -v ./iendecode
```
