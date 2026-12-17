// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Insight 0+0各包共同使用的辅助函数
package base

import (
	"crypto/aes"
	"crypto/cipher"
	crand "crypto/rand"
	"errors"
	"fmt"
	"io"
)

// 支持的AES密钥长度
var aesKeySizes = []int{16, 24, 32}

// NewAESKey 生成指定长度的随机AES密钥（16/24/32字节），传0则默认32字节
func NewAESKey(size int) ([]byte, error) {
	if size == 0 {
		size = 32
	}
	ok := false
	for _, one := range aesKeySizes {
		if one == size {
			ok = true
			break
		}
	}
	if ok == false {
		return nil, fmt.Errorf("base: AES密钥长度只能是16、24、32，收到 %d", size)
	}
	key := make([]byte, size)
	if _, err := io.ReadFull(crand.Reader, key); err != nil {
		return nil, fmt.Errorf("base: 生成密钥失败: %v", err)
	}
	return key, nil
}

// EncryptGCM 使用AES-GCM加密，返回值是 nonce 前缀 + 密文（含校验标签），同一明文每次结果都不同
func EncryptGCM(key, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(crand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("base: 生成nonce失败: %v", err)
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// DecryptGCM 解密 EncryptGCM 的结果，密钥不对或密文被篡改都会返回错误
func DecryptGCM(key, ciphertext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("base: 密文长度不足")
	}
	nonce, data := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, data, nil)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("base: 密钥不合法: %v", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("base: 初始化GCM失败: %v", err)
	}
	return gcm, nil
}
