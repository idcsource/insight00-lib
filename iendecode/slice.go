// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package iendecode

// SliceStringToBytes 把[]string编码成[]byte（格式与 SliceToBytes("[]string", ...) 一致）
func SliceStringToBytes(s []string) (b []byte) {
	b, err := SliceToBytes("[]string", s)
	if err != nil {
		return nil
	}
	return b
}

// BytesToSliceString 把[]byte还原成[]string，数据损坏时返回nil而不是panic
func BytesToSliceString(b []byte) (s []string) {
	data, err := BytesToSlice("[]string", b)
	if err != nil {
		return nil
	}
	s, _ = data.([]string)
	return s
}
