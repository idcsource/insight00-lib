package iendecode

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSingleRoundTrip(t *testing.T) {
	zone := time.FixedZone("CST", 8*3600)
	tm := time.Date(2026, 12, 17, 11, 30, 0, 123456789, zone)

	singles := []interface{}{
		true, byte(7), int8(-8), int16(-300), uint16(300), int32(-70000), uint32(70000),
		int64(-1234567890123), uint64(1234567890123), int(-42), uint(42),
		float32(3.25), float64(-2.718281828), complex64(complex(1.5, -2.5)), complex128(complex(1.5, -2.5)),
		"洞悉 0+0", []byte{1, 2, 3}, tm,
	}
	typeOf := []string{
		"bool", "byte", "int8", "int16", "uint16", "int32", "uint32",
		"int64", "uint64", "int", "uint",
		"float32", "float64", "complex64", "complex128",
		"string", "[]byte", "time.Time",
	}
	for i, one := range singles {
		b, err := SingleToBytes(typeOf[i], one)
		if err != nil {
			t.Fatalf("%s 编码失败: %v", typeOf[i], err)
		}
		back, err := BytesToSingle(typeOf[i], b)
		if err != nil {
			t.Fatalf("%s 解码失败: %v", typeOf[i], err)
		}
		if typeOf[i] == "time.Time" {
			// time.MarshalBinary 只保留偏移量、不保留时区名，因此按时刻比较
			if one.(time.Time).Equal(back.(time.Time)) == false {
				t.Errorf("time.Time 往返时刻不一致: %v -> %v", one, back)
			}
			continue
		}
		if reflect.DeepEqual(one, back) == false {
			t.Errorf("%s 往返不一致: %#v -> %#v", typeOf[i], one, back)
		}
	}
}

// 旧实现里 float32/float64/complex 的 BytesToSingle 永远返回错误，这里做回归测试
func TestBytesToSingleFloat(t *testing.T) {
	b, _ := SingleToBytes("float64", 1.5)
	v, err := BytesToSingle("float64", b)
	if err != nil {
		t.Fatalf("float64 解码失败: %v", err)
	}
	if v.(float64) != 1.5 {
		t.Fatalf("值不对: %v", v)
	}
}

// 旧实现里 SingleToBytes("int", int64(1)) 会 panic，这里验证 ty​pe 声明与运行时类型都兼容
func TestSingleTypeDeclaration(t *testing.T) {
	if _, err := SingleToBytes("int", 5); err != nil {
		t.Fatalf("int 应支持: %v", err)
	}
	// 声明 int 却传了 int32（4字节）应被拦截而不是产生错位数据
	if _, err := SingleToBytes("int", int32(5)); err == nil {
		t.Fatal("长度不符应报错")
	}
	if _, err := SingleToBytes("float64", "abc"); err == nil {
		t.Fatal("声明float64却传字符串应报错")
	}
	if _, err := SingleToBytes("float64", struct{}{}); err == nil {
		t.Fatal("不支持的类型应报错")
	}
}

func TestBytesToSingleShortData(t *testing.T) {
	for _, ty := range []string{"int64", "float64", "bool"} {
		if _, err := BytesToSingle(ty, []byte{}); err == nil {
			t.Errorf("%s 空数据应报错", ty)
		}
	}
	if _, err := BytesToSingle("int64", []byte{1, 2}); err == nil {
		t.Error("长度不足应报错而不是panic")
	}
	if _, err := BytesToSingle("nope", []byte{1, 2, 3, 4, 5, 6, 7, 8}); err == nil {
		t.Error("未知类型应报错")
	}
}

func TestSliceRoundTrip(t *testing.T) {
	zone := time.FixedZone("CST", 8*3600)
	cases := []struct {
		ty   string
		data interface{}
	}{
		{"[]bool", []bool{true, false, true}},
		{"[]int", []int{-1, 0, 1}},
		{"[]uint", []uint{0, 1, 2}},
		{"[]int8", []int8{-128, 0, 127}},
		{"[]uint8", []uint8{0, 255}},
		{"[]int64", []int64{-1 << 40, 1 << 40}},
		{"[]uint64", []uint64{0, 1 << 63}},
		{"[]float64", []float64{0, -1.5, 3.25}},
		{"[]complex128", []complex128{complex(1, 2), complex(-3, 4)}},
		{"[]string", []string{"", "洞悉", "0+0"}},
		{"[]time.Time", []time.Time{
			time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 17, 11, 0, 0, 0, zone),
		}},
	}
	for _, c := range cases {
		b, err := SliceToBytes(c.ty, c.data)
		if err != nil {
			t.Fatalf("%s 编码失败: %v", c.ty, err)
		}
		back, err := BytesToSlice(c.ty, b)
		if err != nil {
			t.Fatalf("%s 解码失败: %v", c.ty, err)
		}
		if c.ty == "[]time.Time" {
			in := c.data.([]time.Time)
			out := back.([]time.Time)
			if len(in) != len(out) {
				t.Fatalf("[]time.Time 长度不一致")
			}
			for i := range in {
				if in[i].Equal(out[i]) == false {
					t.Errorf("[]time.Time 第%d个不一致: %v -> %v", i, in[i], out[i])
				}
			}
			continue
		}
		if reflect.DeepEqual(c.data, back) == false {
			t.Errorf("%s 往返不一致:\n%#v\n%#v", c.ty, c.data, back)
		}
	}
}

func TestSliceEmpty(t *testing.T) {
	b, err := SliceToBytes("[]string", []string{})
	if err != nil {
		t.Fatal(err)
	}
	back, err := BytesToSlice("[]string", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.([]string)) != 0 {
		t.Fatalf("应为空切片: %#v", back)
	}
}

// 截断的数据必须返回错误，旧实现靠 recover 静默返回 nil,nil
func TestSliceTruncated(t *testing.T) {
	b, _ := SliceToBytes("[]string", []string{"hello", "world"})
	for i := 0; i < len(b); i++ {
		data, err := BytesToSlice("[]string", b[:i])
		if err == nil {
			t.Fatalf("截断到 %d 字节时应报错，返回 %#v", i, data)
		}
	}
	// 元素个数被伪造成天文数字
	bad := Int64ToBytes(1 << 40)
	if _, err := BytesToSlice("[]int64", bad); err == nil {
		t.Fatal("超大元素个数应被拒绝")
	}
	if _, err := BytesToSlice("[]int64", Int64ToBytes(-1)); err == nil {
		t.Fatal("负数元素个数应被拒绝")
	}
}

func TestMapRoundTrip(t *testing.T) {
	zone := time.FixedZone("CST", 8*3600)
	cases := []struct {
		ty   string
		data interface{}
	}{
		{"map[string]string", map[string]string{"a": "1", "空": ""}},
		{"map[string]time.Time", map[string]time.Time{"t": time.Date(2026, 12, 17, 11, 0, 0, 0, zone)}},
		{"map[string]int64", map[string]int64{"a": -1, "b": 1 << 40}},
		{"map[string]uint64", map[string]uint64{"a": 0, "b": 1 << 63}},
		{"map[string]float64", map[string]float64{"a": 1.5}},
		{"map[string]complex128", map[string]complex128{"a": complex(1, -1)}},
	}
	for _, c := range cases {
		b, err := MapToBytes(c.ty, c.data)
		if err != nil {
			t.Fatalf("%s 编码失败: %v", c.ty, err)
		}
		back, err := BytesToMap(c.ty, b)
		if err != nil {
			t.Fatalf("%s 解码失败: %v", c.ty, err)
		}
		if c.ty == "[]time.Time" {
			in := c.data.([]time.Time)
			out := back.([]time.Time)
			if len(in) != len(out) {
				t.Fatalf("[]time.Time 长度不一致")
			}
			for i := range in {
				if in[i].Equal(out[i]) == false {
					t.Errorf("[]time.Time 第%d个不一致: %v -> %v", i, in[i], out[i])
				}
			}
			continue
		}
		if c.ty == "map[string]time.Time" {
			in := c.data.(map[string]time.Time)
			out := back.(map[string]time.Time)
			for k := range in {
				if in[k].Equal(out[k]) == false {
					t.Errorf("map[string]time.Time 键%s不一致: %v -> %v", k, in[k], out[k])
				}
			}
			continue
		}
		if reflect.DeepEqual(c.data, back) == false {
			t.Errorf("%s 往返不一致:\n%#v\n%#v", c.ty, c.data, back)
		}
	}
	b, _ := MapToBytes("map[string]string", map[string]string{})
	back, err := BytesToMap("map[string]string", b)
	if err != nil || len(back.(map[string]string)) != 0 {
		t.Fatalf("空map往返失败: %#v %v", back, err)
	}
	if _, err := MapToBytes("map[string]int", map[string]int{}); err == nil {
		t.Fatal("不支持的类型应报错")
	}
	if _, err := MapToBytes("map[string]string", map[string]int{}); err == nil {
		t.Fatal("实际类型不符应报错")
	}
}

func TestSliceStringHelpers(t *testing.T) {
	in := []string{"a", "b", ""}
	b := SliceStringToBytes(in)
	if reflect.DeepEqual(BytesToSliceString(b), in) == false {
		t.Fatalf("往返失败: %#v", BytesToSliceString(b))
	}
	if BytesToSliceString([]byte{1, 2, 3}) != nil {
		t.Fatal("损坏数据应返回nil")
	}
}

func TestJsonHelpers(t *testing.T) {
	type item struct {
		Name string `json:"name"`
		Num  int    `json:"num"`
	}
	s, err := StructToJson(item{Name: "洞悉", Num: 1})
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(s, "\n") {
		t.Fatalf("不应带换行: %q", s)
	}
	var back item
	if err := JsonToStruct(s, &back); err != nil {
		t.Fatal(err)
	}
	if back.Name != "洞悉" || back.Num != 1 {
		t.Fatalf("往返失败: %#v", back)
	}
}

func TestGobRoundTrip(t *testing.T) {
	type item struct {
		A string
		B int
	}
	b, err := StructGobBytes(item{"x", 1})
	if err != nil {
		t.Fatal(err)
	}
	var back item
	if err := BytesGobStruct(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.A != "x" || back.B != 1 {
		t.Fatalf("gob 往返失败: %#v", back)
	}
}
