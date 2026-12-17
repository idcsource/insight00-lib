// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Insight 0+0各包共同使用的辅助函数
package base

// IsOdd 判断是否为奇数
func IsOdd(num int) bool {
	return num%2 != 0
}

// StringInSlice 判断切片里是否包含指定字符串。
// 注意：本函数不会修改调用方传入的切片（旧实现会就地 sort，带副作用且并发不安全）。
func StringInSlice(list []string, s string) bool {
	for _, one := range list {
		if one == s {
			return true
		}
	}
	return false
}
