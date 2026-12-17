// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package iendecode

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// 单值类型对应的字节长度，用于校验调用方声明的类型与实际数据是否匹配
var singleSize = map[string]int{
	"bool": 1, "byte": 1, "int8": 1, "uint8": 1,
	"int16": 2, "uint16": 2,
	"int32": 4, "uint32": 4, "float32": 4,
	"int64": 8, "uint64": 8, "int": 8, "uint": 8, "float64": 8, "complex64": 8,
	"complex128": 16,
}

// SingleToBytes 把单个值按其真实类型编码成[]byte（大端）。
// 支持 bool、byte、全部整数、全部无符号整数、float32/64、complex64/128、string、[]byte、time.Time。
// thetype 仅作为声明校验：固定长度的类型如果声明与实际字节数不符会返回错误。
func SingleToBytes(thetype string, data interface{}) (b []byte, err error) {
	switch v := data.(type) {
	case bool:
		b = BoolToBytes(v)
	case byte:
		b = []byte{v}
	case int8:
		b = Int8ToBytes(v)
	case int16:
		b = Int16ToBytes(v)
	case uint16:
		b = Uint16ToBytes(v)
	case int32:
		b = Int32ToBytes(v)
	case uint32:
		b = Uint32ToBytes(v)
	case int64:
		b = Int64ToBytes(v)
	case uint64:
		b = Uint64ToBytes(v)
	case int:
		b = Int64ToBytes(int64(v))
	case uint:
		b = Uint64ToBytes(uint64(v))
	case float32:
		b = Uint32ToBytes(math.Float32bits(v))
	case float64:
		b = Uint64ToBytes(math.Float64bits(v))
	case complex64:
		b = make([]byte, 8)
		binary.BigEndian.PutUint32(b[0:4], math.Float32bits(real(v)))
		binary.BigEndian.PutUint32(b[4:8], math.Float32bits(imag(v)))
	case complex128:
		b = make([]byte, 16)
		binary.BigEndian.PutUint64(b[0:8], math.Float64bits(real(v)))
		binary.BigEndian.PutUint64(b[8:16], math.Float64bits(imag(v)))
	case string:
		b = []byte(v)
	case []byte:
		b = v
	case time.Time:
		if b, err = v.MarshalBinary(); err != nil {
			return nil, fmt.Errorf("iendecode: time.Time 编码失败: %v", err)
		}
	default:
		return nil, fmt.Errorf("iendecode: SingleToBytes 不支持类型 %T", data)
	}
	if want, ok := singleSize[thetype]; ok && len(b) != want {
		return nil, fmt.Errorf("iendecode: 声明类型 %s 需要 %d 字节，实际编码出 %d 字节（传入的是 %T）", thetype, want, len(b), data)
	}
	return b, nil
}

// BytesToSingle 把[]byte按 thetype 还原成单个值。
// 支持的类型与 SingleToBytes 一致。数据长度不足时返回错误，不会panic。
func BytesToSingle(thetype string, b []byte) (data interface{}, err error) {
	if err = checkSize(thetype, b); err != nil {
		return nil, err
	}
	switch thetype {
	case "bool":
		data = BytesToBool(b)
	case "byte", "uint8":
		data = b[0]
	case "int8":
		data = BytesToInt8(b)
	case "int16":
		data = BytesToInt16(b)
	case "uint16":
		data = BytesToUint16(b)
	case "int32":
		data = BytesToInt32(b)
	case "uint32":
		data = BytesToUint32(b)
	case "int64":
		data = BytesToInt64(b)
	case "uint64":
		data = BytesToUint64(b)
	case "int":
		data = int(BytesToInt64(b))
	case "uint":
		data = uint(BytesToUint64(b))
	case "float32":
		data = math.Float32frombits(BytesToUint32(b))
	case "float64":
		data = math.Float64frombits(BytesToUint64(b))
	case "complex64":
		data = complex64(complex(
			float64(math.Float32frombits(BytesToUint32(b[0:4]))),
			float64(math.Float32frombits(BytesToUint32(b[4:8]))),
		))
	case "complex128":
		data = complex(
			math.Float64frombits(BytesToUint64(b[0:8])),
			math.Float64frombits(BytesToUint64(b[8:16])),
		)
	case "string":
		data = string(b)
	case "[]byte":
		data = b
	case "time.Time":
		var t time.Time
		if err = t.UnmarshalBinary(b); err != nil {
			return nil, fmt.Errorf("iendecode: time.Time 解码失败: %v", err)
		}
		data = t
	default:
		return nil, fmt.Errorf("iendecode: BytesToSingle 不支持类型 %s", thetype)
	}
	return data, nil
}

func checkSize(thetype string, b []byte) error {
	want, ok := singleSize[thetype]
	if ok && len(b) < want {
		return fmt.Errorf("iendecode: 类型 %s 需要 %d 字节，实际只有 %d 字节", thetype, want, len(b))
	}
	if len(b) == 0 {
		return fmt.Errorf("iendecode: 类型 %s 的数据为空", thetype)
	}
	return nil
}

// byteReader 顺序读取字节流，所有越界都返回错误而不是panic
type byteReader struct {
	buf []byte
	pos int
}

func newByteReader(b []byte) *byteReader { return &byteReader{buf: b, pos: 0} }

func (r *byteReader) remaining() int { return len(r.buf) - r.pos }

func (r *byteReader) take(n int) ([]byte, error) {
	if n < 0 || r.pos+n > len(r.buf) {
		return nil, fmt.Errorf("iendecode: 数据长度不足，需要 %d 字节，只剩 %d 字节", n, r.remaining())
	}
	b := r.buf[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *byteReader) int64() (int64, error) {
	b, err := r.take(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(b)), nil
}

// count 读取元素个数并做基本校验，minElem为单个元素的最小字节数
func (r *byteReader) count(minElem int) (int, error) {
	n, err := r.int64()
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("iendecode: 元素个数为负数 %d", n)
	}
	if n > int64(r.remaining()/maxInt(minElem, 1)) {
		return 0, fmt.Errorf("iendecode: 元素个数 %d 与剩余数据 %d 字节不匹配", n, r.remaining())
	}
	return int(n), nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// lengthPrefixed 读取 8字节长度 + 内容
func (r *byteReader) lengthPrefixed() ([]byte, error) {
	n, err := r.int64()
	if err != nil {
		return nil, err
	}
	if n < 0 || n > int64(r.remaining()) {
		return nil, fmt.Errorf("iendecode: 字段长度 %d 与剩余数据 %d 字节不匹配", n, r.remaining())
	}
	return r.take(int(n))
}

// SliceToBytes 把切片编码成[]byte。
// 支持 []bool、[]int、[]uint、[]int8、[]uint8、[]int64、[]uint64、[]float64、[]complex128、[]string、[]time.Time。
func SliceToBytes(thetype string, slice interface{}) (b []byte, err error) {
	var buf []byte
	switch thetype {
	case "[]bool":
		slicet, ok := slice.([]bool)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet))
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, BoolToBytes(one)...)
		}
	case "[]int":
		slicet, ok := slice.([]int)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*8)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Int64ToBytes(int64(one))...)
		}
	case "[]uint":
		slicet, ok := slice.([]uint)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*8)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Uint64ToBytes(uint64(one))...)
		}
	case "[]int8":
		slicet, ok := slice.([]int8)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet))
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Int8ToBytes(one)...)
		}
	case "[]uint8":
		slicet, ok := slice.([]uint8)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet))
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		buf = append(buf, slicet...)
	case "[]int64":
		slicet, ok := slice.([]int64)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*8)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Int64ToBytes(one)...)
		}
	case "[]uint64":
		slicet, ok := slice.([]uint64)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*8)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Uint64ToBytes(one)...)
		}
	case "[]float64":
		slicet, ok := slice.([]float64)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*8)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Uint64ToBytes(math.Float64bits(one))...)
		}
	case "[]complex128":
		slicet, ok := slice.([]complex128)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = make([]byte, 0, 8+len(slicet)*16)
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			buf = append(buf, Uint64ToBytes(math.Float64bits(real(one)))...)
			buf = append(buf, Uint64ToBytes(math.Float64bits(imag(one)))...)
		}
	case "[]string":
		slicet, ok := slice.([]string)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			strB := []byte(one)
			buf = append(buf, Int64ToBytes(int64(len(strB)))...)
			buf = append(buf, strB...)
		}
	case "[]time.Time":
		slicet, ok := slice.([]time.Time)
		if ok == false {
			return nil, typeErr(thetype, slice)
		}
		buf = append(buf, Int64ToBytes(int64(len(slicet)))...)
		for _, one := range slicet {
			tb, e := one.MarshalBinary()
			if e != nil {
				return nil, fmt.Errorf("iendecode: time.Time 编码失败: %v", e)
			}
			buf = append(buf, Int64ToBytes(int64(len(tb)))...)
			buf = append(buf, tb...)
		}
	default:
		return nil, fmt.Errorf("iendecode: SliceToBytes 不支持类型 %s", thetype)
	}
	return buf, nil
}

// BytesToSlice 把[]byte还原成切片，支持的类型与 SliceToBytes 一致。
func BytesToSlice(thetype string, b []byte) (slice interface{}, err error) {
	r := newByteReader(b)
	switch thetype {
	case "[]bool":
		n, e := r.count(1)
		if e != nil {
			return nil, e
		}
		slicet := make([]bool, n)
		for i := 0; i < n; i++ {
			v, e := r.take(1)
			if e != nil {
				return nil, e
			}
			slicet[i] = BytesToBool(v)
		}
		return slicet, nil
	case "[]int":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]int, n)
		for i := 0; i < n; i++ {
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = int(v)
		}
		return slicet, nil
	case "[]uint":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]uint, n)
		for i := 0; i < n; i++ {
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = uint(uint64(v))
		}
		return slicet, nil
	case "[]int8":
		n, e := r.count(1)
		if e != nil {
			return nil, e
		}
		slicet := make([]int8, n)
		for i := 0; i < n; i++ {
			v, e := r.take(1)
			if e != nil {
				return nil, e
			}
			slicet[i] = int8(v[0])
		}
		return slicet, nil
	case "[]uint8":
		n, e := r.count(1)
		if e != nil {
			return nil, e
		}
		v, e := r.take(n)
		if e != nil {
			return nil, e
		}
		slicet := make([]uint8, n)
		copy(slicet, v)
		return slicet, nil
	case "[]int64":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]int64, n)
		for i := 0; i < n; i++ {
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = v
		}
		return slicet, nil
	case "[]uint64":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]uint64, n)
		for i := 0; i < n; i++ {
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = uint64(v)
		}
		return slicet, nil
	case "[]float64":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]float64, n)
		for i := 0; i < n; i++ {
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = math.Float64frombits(uint64(v))
		}
		return slicet, nil
	case "[]complex128":
		n, e := r.count(16)
		if e != nil {
			return nil, e
		}
		slicet := make([]complex128, n)
		for i := 0; i < n; i++ {
			re, e := r.int64()
			if e != nil {
				return nil, e
			}
			im, e := r.int64()
			if e != nil {
				return nil, e
			}
			slicet[i] = complex(math.Float64frombits(uint64(re)), math.Float64frombits(uint64(im)))
		}
		return slicet, nil
	case "[]string":
		n, e := r.count(8)
		if e != nil {
			return nil, e
		}
		slicet := make([]string, n)
		for i := 0; i < n; i++ {
			v, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			slicet[i] = string(v)
		}
		return slicet, nil
	case "[]time.Time":
		n, e := r.count(1)
		if e != nil {
			return nil, e
		}
		slicet := make([]time.Time, n)
		for i := 0; i < n; i++ {
			v, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			if e = slicet[i].UnmarshalBinary(v); e != nil {
				return nil, fmt.Errorf("iendecode: time.Time 解码失败: %v", e)
			}
		}
		return slicet, nil
	}
	return nil, fmt.Errorf("iendecode: BytesToSlice 不支持类型 %s", thetype)
}

// MapToBytes 把 map 编码成[]byte。
// 支持 map[string]string、map[string]time.Time、map[string]int64、map[string]uint64、
// map[string]float64、map[string]complex128。
func MapToBytes(thetype string, themaps interface{}) (b []byte, err error) {
	var buf []byte
	switch thetype {
	case "map[string]string":
		themap, ok := themaps.(map[string]string)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			buf = appendLenBytes(buf, []byte(val))
		}
	case "map[string]time.Time":
		themap, ok := themaps.(map[string]time.Time)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			vb, e := val.MarshalBinary()
			if e != nil {
				return nil, fmt.Errorf("iendecode: time.Time 编码失败: %v", e)
			}
			buf = appendLenBytes(buf, vb)
		}
	case "map[string]int64":
		themap, ok := themaps.(map[string]int64)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			buf = append(buf, Int64ToBytes(val)...)
		}
	case "map[string]uint64":
		themap, ok := themaps.(map[string]uint64)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			buf = append(buf, Uint64ToBytes(val)...)
		}
	case "map[string]float64":
		themap, ok := themaps.(map[string]float64)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			buf = append(buf, Uint64ToBytes(math.Float64bits(val))...)
		}
	case "map[string]complex128":
		themap, ok := themaps.(map[string]complex128)
		if ok == false {
			return nil, typeErr(thetype, themaps)
		}
		buf = append(buf, Int64ToBytes(int64(len(themap)))...)
		for key, val := range themap {
			buf = appendKVString(buf, key)
			buf = append(buf, Uint64ToBytes(math.Float64bits(real(val)))...)
			buf = append(buf, Uint64ToBytes(math.Float64bits(imag(val)))...)
		}
	default:
		return nil, fmt.Errorf("iendecode: MapToBytes 不支持类型 %s", thetype)
	}
	return buf, nil
}

// BytesToMap 把[]byte还原成map，支持的类型与 MapToBytes 一致。
func BytesToMap(thetype string, b []byte) (themaps interface{}, err error) {
	r := newByteReader(b)
	elemSize := map[string]int{
		"map[string]string":     9, // 空的key长度8 + 最短值长度8，实际按读到的长度校验
		"map[string]time.Time":  9,
		"map[string]int64":      16,
		"map[string]uint64":     16,
		"map[string]float64":    16,
		"map[string]complex128": 24,
	}[thetype]
	if elemSize == 0 {
		return nil, fmt.Errorf("iendecode: BytesToMap 不支持类型 %s", thetype)
	}
	n, e := r.count(elemSize)
	if e != nil {
		return nil, e
	}
	switch thetype {
	case "map[string]string":
		themap := make(map[string]string, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			val, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			themap[string(key)] = string(val)
		}
		return themap, nil
	case "map[string]time.Time":
		themap := make(map[string]time.Time, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			val, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			var t time.Time
			if e = t.UnmarshalBinary(val); e != nil {
				return nil, fmt.Errorf("iendecode: time.Time 解码失败: %v", e)
			}
			themap[string(key)] = t
		}
		return themap, nil
	case "map[string]int64":
		themap := make(map[string]int64, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			themap[string(key)] = v
		}
		return themap, nil
	case "map[string]uint64":
		themap := make(map[string]uint64, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			themap[string(key)] = uint64(v)
		}
		return themap, nil
	case "map[string]float64":
		themap := make(map[string]float64, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			v, e := r.int64()
			if e != nil {
				return nil, e
			}
			themap[string(key)] = math.Float64frombits(uint64(v))
		}
		return themap, nil
	case "map[string]complex128":
		themap := make(map[string]complex128, n)
		for i := 0; i < n; i++ {
			key, e := r.lengthPrefixed()
			if e != nil {
				return nil, e
			}
			re, e := r.int64()
			if e != nil {
				return nil, e
			}
			im, e := r.int64()
			if e != nil {
				return nil, e
			}
			themap[string(key)] = complex(math.Float64frombits(uint64(re)), math.Float64frombits(uint64(im)))
		}
		return themap, nil
	}
	return nil, fmt.Errorf("iendecode: BytesToMap 不支持类型 %s", thetype)
}

func typeErr(thetype string, data interface{}) error {
	return fmt.Errorf("iendecode: %s 期望的类型与实际类型 %T 不一致", thetype, data)
}

func appendKVString(buf []byte, key string) []byte {
	kb := []byte(key)
	buf = append(buf, Int64ToBytes(int64(len(kb)))...)
	return append(buf, kb...)
}

func appendLenBytes(buf, data []byte) []byte {
	buf = append(buf, Int64ToBytes(int64(len(data)))...)
	return append(buf, data...)
}
