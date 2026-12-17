// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package db

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var (
	scannerType = reflect.TypeOf((*sql.Scanner)(nil)).Elem()
	timeType    = reflect.TypeOf(time.Time{})
)

// fieldIndex 结构体字段的索引路径
type fieldIndex struct {
	index []int
	name  string
	typ   reflect.Type
}

// structFields 解析结构体字段，支持 db tag 与匿名嵌入
func structFields(t reflect.Type) map[string]fieldIndex {
	out := make(map[string]fieldIndex, t.NumField())
	var walk func(rt reflect.Type, prefix []int)
	walk = func(rt reflect.Type, prefix []int) {
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if f.PkgPath != "" && f.Anonymous == false {
				continue // 未导出字段
			}
			idx := append(append([]int(nil), prefix...), i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct && f.Tag.Get("db") == "" {
				walk(f.Type, idx)
				continue
			}
			tag := f.Tag.Get("db")
			if tag == "-" {
				continue
			}
			name := f.Name
			if tag != "" {
				name = strings.Split(tag, ",")[0]
			}
			if name == "" {
				continue
			}
			out[strings.ToLower(name)] = fieldIndex{index: idx, name: name, typ: f.Type}
		}
	}
	walk(t, nil)
	return out
}

// scanOne 扫描一行到结构体指针
func scanOne(rows *sql.Rows, dest interface{}) error {
	v := reflect.ValueOf(dest)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return errors.New("db: 目标必须是结构体指针")
	}
	elem := v.Elem()
	if elem.Kind() != reflect.Struct {
		return fmt.Errorf("db: 目标必须是结构体指针，实际是 %s", elem.Kind())
	}
	cols, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("db: 取列名失败: %w", err)
	}
	fields := structFields(elem.Type())
	if rows.Next() == false {
		if err = rows.Err(); err != nil {
			return fmt.Errorf("db: 读取失败: %w", err)
		}
		return sql.ErrNoRows
	}
	if err = scanIntoRow(rows, cols, elem, fields); err != nil {
		return err
	}
	return nil
}

// scanAll 扫描全部行到切片
func scanAll(rows *sql.Rows, dest interface{}) error {
	v := reflect.ValueOf(dest)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return errors.New("db: 目标必须是切片指针")
	}
	slice := v.Elem()
	if slice.Kind() != reflect.Slice {
		return fmt.Errorf("db: 目标必须是切片指针，实际是 %s", slice.Kind())
	}
	elemType := slice.Type().Elem()
	isPtr := elemType.Kind() == reflect.Ptr
	structType := elemType
	if isPtr {
		structType = elemType.Elem()
	}
	if structType.Kind() != reflect.Struct {
		return fmt.Errorf("db: 切片元素必须是结构体，实际是 %s", structType.Kind())
	}
	cols, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("db: 取列名失败: %w", err)
	}
	fields := structFields(structType)
	for rows.Next() {
		elem := reflect.New(structType).Elem()
		if err = scanIntoRow(rows, cols, elem, fields); err != nil {
			return err
		}
		if isPtr {
			slice.Set(reflect.Append(slice, elem.Addr()))
		} else {
			slice.Set(reflect.Append(slice, elem))
		}
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("db: 读取失败: %w", err)
	}
	return nil
}

// scanIntoRow 把当前行写进结构体
func scanIntoRow(rows *sql.Rows, cols []string, elem reflect.Value, fields map[string]fieldIndex) error {
	holders := make([]interface{}, len(cols))
	for i := range holders {
		var v interface{}
		holders[i] = &v
	}
	if err := rows.Scan(holders...); err != nil {
		return fmt.Errorf("db: 扫描失败: %w", err)
	}
	for i, col := range cols {
		raw := *(holders[i].(*interface{}))
		fi, ok := fields[strings.ToLower(col)]
		if ok == false {
			continue // 查询里多的列直接忽略
		}
		field, err := elem.FieldByIndexErr(fi.index)
		if err != nil {
			continue // 内嵌指针为 nil 时跳过
		}
		if err = assignValue(field, raw); err != nil {
			return fmt.Errorf("db: 列 %s 赋值失败: %w", col, err)
		}
	}
	return nil
}

// assignValue 把驱动返回的值转成目标字段类型
func assignValue(dst reflect.Value, src interface{}) error {
	if dst.CanAddr() && dst.Addr().Type().Implements(scannerType) {
		if src == nil {
			// 用 NULL 语义，交给 Scanner 自己处理
			return dst.Addr().Interface().(sql.Scanner).Scan(nil)
		}
		return dst.Addr().Interface().(sql.Scanner).Scan(src)
	}

	if src == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}

	// []byte / string 的互转
	if b, ok := src.([]byte); ok {
		switch dst.Kind() {
		case reflect.String:
			dst.SetString(string(b))
			return nil
		case reflect.Slice:
			if dst.Type().Elem().Kind() == reflect.Uint8 {
				dst.SetBytes(append([]byte(nil), b...))
				return nil
			}
		}
	}

	if dst.Type() == timeType {
		switch v := src.(type) {
		case time.Time:
			dst.Set(reflect.ValueOf(v))
			return nil
		case string:
			return assignTimeString(dst, v)
		case []byte:
			return assignTimeString(dst, string(v))
		}
		return fmt.Errorf("无法把 %T 转成 time.Time", src)
	}

	// 字符串目标：数字/布尔也能落进去
	if dst.Kind() == reflect.String {
		switch v := src.(type) {
		case string:
			dst.SetString(v)
			return nil
		case []byte:
			dst.SetString(string(v))
			return nil
		default:
			dst.SetString(fmt.Sprintf("%v", v))
			return nil
		}
	}

	// 布尔目标
	if dst.Kind() == reflect.Bool {
		switch v := src.(type) {
		case bool:
			dst.SetBool(v)
			return nil
		case int64:
			dst.SetBool(v != 0)
			return nil
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return err
			}
			dst.SetBool(b)
			return nil
		case []byte:
			b, err := strconv.ParseBool(string(v))
			if err != nil {
				return err
			}
			dst.SetBool(b)
			return nil
		}
	}

	// 数字目标：先按目标位宽做溢出检查，别让 int64 静默变成 int8
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if n, ok := asInt64(src); ok {
			if dst.OverflowInt(n) {
				return fmt.Errorf("db: 值 %v 超出 %s 的范围", n, dst.Type())
			}
			dst.SetInt(n)
			return nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if neg, ok := isNegative(src); ok && neg {
			return fmt.Errorf("db: 负数 %v 不能赋给无符号类型 %s", src, dst.Type())
		}
		if n, ok := asUint64(src); ok {
			if dst.OverflowUint(n) {
				return fmt.Errorf("db: 值 %v 超出 %s 的范围", n, dst.Type())
			}
			dst.SetUint(n)
			return nil
		}
	case reflect.Float32, reflect.Float64:
		if f, ok := asFloat64(src); ok {
			if dst.OverflowFloat(f) {
				return fmt.Errorf("db: 值 %v 超出 %s 的范围", f, dst.Type())
			}
			dst.SetFloat(f)
			return nil
		}
	}

	sv := reflect.ValueOf(src)
	if sv.Type().ConvertibleTo(dst.Type()) {
		dst.Set(sv.Convert(dst.Type()))
		return nil
	}

	// 兜底：按字符串再解析一次
	var text string
	switch v := src.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		text = fmt.Sprintf("%v", v)
	}
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return err
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return err
		}
		dst.SetUint(n)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return err
		}
		dst.SetFloat(f)
		return nil
	}
	return fmt.Errorf("无法把 %T 赋给 %s", src, dst.Type())
}

// asInt64 尽力把数据库驱动可能给出的数字类型转成 int64
func asInt64(src interface{}) (int64, bool) {
	switch v := src.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int16:
		return int64(v), true
	case int8:
		return int64(v), true
	case uint64:
		if v > math.MaxInt64 {
			return 0, false
		}
		return int64(v), true
	case uint:
		if uint64(v) > math.MaxInt64 {
			return 0, false
		}
		return int64(v), true
	case uint32:
		return int64(v), true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), true
	}
	return 0, false
}

func asUint64(src interface{}) (uint64, bool) {
	switch v := src.(type) {
	case uint64:
		return v, true
	case uint:
		return uint64(v), true
	case uint32:
		return uint64(v), true
	case uint16:
		return uint64(v), true
	case uint8:
		return uint64(v), true
	case int64:
		if v < 0 {
			return 0, false
		}
		return uint64(v), true
	case int:
		if v < 0 {
			return 0, false
		}
		return uint64(v), true
	case int32:
		if v < 0 {
			return 0, false
		}
		return uint64(v), true
	case float64:
		if v < 0 {
			return 0, false
		}
		return uint64(v), true
	}
	return 0, false
}

// isNegative 判断数字来源是否为负数，第二个返回值表示"这是不是数字"
func isNegative(src interface{}) (bool, bool) {
	switch v := src.(type) {
	case int64:
		return v < 0, true
	case int:
		return v < 0, true
	case int32:
		return v < 0, true
	case int16:
		return v < 0, true
	case int8:
		return v < 0, true
	case float64:
		return v < 0, true
	case float32:
		return v < 0, true
	}
	return false, false
}

func asFloat64(src interface{}) (float64, bool) {
	switch v := src.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int64:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case uint64:
		return float64(v), true
	}
	return 0, false
}

func assignTimeString(dst reflect.Value, s string) error {
	for _, layout := range []string{
		time.RFC3339Nano, time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			dst.Set(reflect.ValueOf(t))
			return nil
		}
	}
	return fmt.Errorf("无法解析时间 %q", s)
}
