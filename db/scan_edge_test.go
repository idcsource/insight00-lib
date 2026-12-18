package db

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// 传 nil ctx 不应该 panic（老代码里 context.WithCancel(nil) 会直接崩）
func TestRunTransactionNilContext(t *testing.T) {
	d := openFake(t)
	err := d.RunTransaction(nil, func(ctx context.Context, tx *Transaction) error {
		if ctx == nil {
			t.Fatal("事务函数拿到的 context 不应为 nil")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("nil ctx 的 RunTransaction 失败: %v", err)
	}
}

func TestRunTransactionNilFunc(t *testing.T) {
	d := openFake(t)
	if err := d.RunTransaction(context.Background(), nil); err == nil {
		t.Fatal("nil 事务函数应返回错误而不是 panic")
	}
}

// 数字赋值不能静默截断
func TestAssignValueOverflow(t *testing.T) {
	var i8 int8
	err := assignValue(reflect.ValueOf(&i8).Elem(), int64(300))
	if err == nil {
		t.Fatalf("int64(300) 赋给 int8 应报错，实际得到 %d", i8)
	}
	if !strings.Contains(err.Error(), "超出") {
		t.Fatalf("错误信息应说明溢出: %v", err)
	}

	var u uint8
	if err := assignValue(reflect.ValueOf(&u).Elem(), int64(-1)); err == nil {
		t.Fatalf("负数赋给 uint8 应报错")
	}

	var i64 int64
	if err := assignValue(reflect.ValueOf(&i64).Elem(), int64(42)); err != nil || i64 != 42 {
		t.Fatalf("正常赋值失败: %v %d", err, i64)
	}

	var f float32
	if err := assignValue(reflect.ValueOf(&f).Elem(), float64(1e300)); err == nil {
		t.Fatalf("超大 float 赋给 float32 应报错")
	}
}
