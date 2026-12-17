// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package nst

import (
	"github.com/idcsource/insight00-lib/iendecode"
)

// 这组函数保留是为了兼容旧调用，实现已经统一委托给 iendecode，避免两处编码逻辑跑偏。
// 与 iendecode 的差别只有一个：解码前先判长度，长度不够返回 0 而不是 panic。
// 需要严格判断数据完整性时，请用 Transmission 的 GetXxx 方法（它们会返回 error）。

// Uint64转[]byte
func Uint64ToBytes(i uint64) []byte {
	return iendecode.Uint64ToBytes(i)
}

// []byte转uint64
func BytesToUint64(buf []byte) uint64 {
	if len(buf) < 8 {
		return 0
	}
	return iendecode.BytesToUint64(buf)
}

// Uint32转[]byte
func Uint32ToBytes(i uint32) []byte {
	return iendecode.Uint32ToBytes(i)
}

// []byte转uint32
func BytesToUint32(buf []byte) uint32 {
	if len(buf) < 4 {
		return 0
	}
	return iendecode.BytesToUint32(buf)
}

// Uint16转[]byte
func Uint16ToBytes(i uint16) []byte {
	return iendecode.Uint16ToBytes(i)
}

// []byte转uint16
func BytesToUint16(buf []byte) uint16 {
	if len(buf) < 2 {
		return 0
	}
	return iendecode.BytesToUint16(buf)
}

// Uint8转[]byte
func Uint8ToBytes(i uint8) []byte {
	return iendecode.Uint8ToBytes(i)
}

// []byte转uint8
func BytesToUint8(buf []byte) uint8 {
	if len(buf) < 1 {
		return 0
	}
	return iendecode.BytesToUint8(buf)
}
