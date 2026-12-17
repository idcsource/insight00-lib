// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// random包提供一套生成随机字符串的方法。
// 包括根据字符串生成sha1和sha256散列值，生成40位或成倍的Unid的方法。
package base

import (
	crand "crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	mrand "math/rand"
	"strconv"
	"strings"
	"time"
)

// GetSha1Sum 获取字符串的Sha1散列值。
func GetSha1Sum(text string) string {
	t := sha1.New()
	t.Write([]byte(text))
	return hex.EncodeToString(t.Sum(nil))
}

// GetSha1SumBytes 获取字节切片的Sha1散列值。
func GetSha1SumBytes(b []byte) string {
	t := sha1.New()
	t.Write(b)
	return hex.EncodeToString(t.Sum(nil))
}

// GetSha256Sum 获取字符串的Sha256散列值。
func GetSha256Sum(text string) string {
	s256 := sha256.Sum256([]byte(text))
	return hex.EncodeToString(s256[:])
}

// GetSha512Sum 获取字符串的Sha512散列值。
func GetSha512Sum(text string) string {
	s512 := sha512.Sum512([]byte(text))
	return hex.EncodeToString(s512[:])
}

// GetRand 获取长度为 n 的十六进制随机字符串（内部使用 crypto/rand）。
// 注意：返回值长度就是 n，旧实现返回 2n，与注释不符。
// 出于兼容考虑本函数不返回错误，需要区分失败时请使用 GetRandSafe。
func GetRand(n int) string {
	s, _ := GetRandSafe(n)
	return s
}

// GetRandSafe 获取长度为 n 的十六进制随机字符串，并返回可能出现的错误。
func GetRandSafe(n int) (string, error) {
	if n <= 0 {
		return "", nil
	}
	b := make([]byte, (n+1)/2)
	if _, err := crand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b)[:n], nil
}

// GetRandNum 获取 [0, max) 的随机正整数，max 不大于 0 时返回 0。
func GetRandNum(max int) int {
	if max <= 0 {
		return 0
	}
	return mrand.Intn(max)
}

// unid_one 根据输入的text生成40字符长度的（最终是sha1）随机字符串。
func unid_one(text ...string) string {
	var rt strings.Builder
	rt.WriteString(strconv.Itoa(GetRandNum(1000)))
	rt.WriteString(GetRand(GetRandNum(100)))
	for _, thet := range text {
		rt.WriteString(GetSha512Sum(thet))
	}
	rt.WriteString(strconv.FormatInt(time.Now().UnixNano(), 10))
	return GetSha1Sum(rt.String())
}

// Unid 根据输入的text生成唯一ID。length为1时返回40个字符，为length时返回 length*40 个字符（length个sha1串联）。
func Unid(length uint, text ...string) string {
	if length == 0 {
		return ""
	}
	var allstring strings.Builder
	allstrings := make([]string, 0, length)
	for i := uint(0); i < length; i++ {
		allstrings = append(allstrings, unid_one(text...))
	}
	allstring.WriteString(strings.Join(allstrings, ""))
	return allstring.String()
}
