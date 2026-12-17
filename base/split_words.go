// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Insight 0+0各包共同使用的辅助函数
package base

import (
	"fmt"
	"strings"
)

// CommandSplit 把一个命令行字符串拆成参数切片，双引号内的内容会作为一个整体。
// trim为true时会丢掉空白产生的空参数；为false时连续空格会保留为空参数（便于还原原始的参数个数）。
// 括号未闭合时返回错误。
func CommandSplit(command string, trim bool) (split []string, err error) {
	split = make([]string, 0)
	crune := []rune(command)
	cur := make([]rune, 0, 16)
	inquot := false
	hastoken := false // cur 是否是一个“正在处理的参数”

	flush := func() {
		split = append(split, string(cur))
		cur = cur[:0]
		hastoken = false
	}

	for i := 0; i < len(crune); i++ {
		one := crune[i]
		if inquot == true {
			switch {
			case one == '\\' && i+1 < len(crune) && (crune[i+1] == '"' || crune[i+1] == '\\'):
				cur = append(cur, crune[i+1])
				i++
			case one == '"':
				inquot = false
				flush() // 引号闭合，引号内的内容自成一个参数
			default:
				cur = append(cur, one)
			}
			continue
		}
		switch {
		case one == '"':
			inquot = true
			hastoken = true
		case one == ' ' || one == '\t':
			if hastoken == true {
				flush()
			} else if trim == false {
				// 连续空格或行首空格，在保留模式下产生一个空参数
				flush()
			}
		default:
			cur = append(cur, one)
			hastoken = true
		}
	}
	if inquot == true {
		return nil, fmt.Errorf("CommandSplit: 引号没有闭合")
	}
	if hastoken == true {
		flush()
	}
	return split, nil
}

// 段落分隔符（同时作为断句标点）
var subsectionPun = map[rune]bool{
	'。': true, '　': true, '·': true, '，': true, '！': true, '；': true,
	';': true, '？': true, '：': true, '、': true, '“': true, '”': true,
	'"': true, '\'': true, '<': true, '>': true, '《': true, '》': true,
	'(': true, ')': true, '（': true, '）': true, '…': true, '}': true,
	'{': true, '\n': true, '\r': true, '\t': true,
}

// 词语尾部需要剔除的标点
const wordTrimCutset = ".,!?;:、，" + "。！？；："

// SplitWords 将提供的字符串进行拆分词语处理，返回按段落分组的词语切片。
func SplitWords(str string) (normal [][]string) {
	normal = make([][]string, 0)
	tmpstring := make([]rune, 0, 16)
	tempslice := make([]string, 0, 8)

	pushWord := func() {
		if len(tmpstring) == 0 {
			return
		}
		word := strings.TrimRight(string(tmpstring), wordTrimCutset)
		tmpstring = tmpstring[:0]
		if len(word) == 0 {
			return
		}
		tempslice = append(tempslice, word)
	}
	pushSlice := func() {
		if len(tempslice) == 0 {
			return
		}
		normal = append(normal, tempslice)
		tempslice = make([]string, 0, 8)
	}

	for _, one := range str {
		if subsection(one) == true {
			pushWord()
			pushSlice()
			continue
		}
		// 空格只断开单词，不另起段落
		if one == ' ' {
			pushWord()
			continue
		}
		// 单字节（ASCII）字符累积成英文单词
		if one < 0x80 {
			tmpstring = append(tmpstring, one)
			continue
		}
		pushWord()
		tempslice = append(tempslice, string(one))
	}
	pushWord()
	pushSlice()
	return normal
}

// subsection 判断是否为段落/断句分隔符
func subsection(str rune) bool {
	return subsectionPun[str]
}

// strpos 返回子串在字符串中的字符（rune）位置，找不到返回 -1
func strpos(str, substr string) int {
	bytePos := strings.Index(str, substr)
	if bytePos < 0 {
		return -1
	}
	return len([]rune(str[:bytePos]))
}

// EncodeSalt 加盐（对称替换式混淆）
//
// Deprecated: 该算法是替换式混淆，不具备加密强度，新代码请使用 EncryptGCM。
func EncodeSalt(str, stream, salt string) string {
	if len(str) == 0 || len(stream) == 0 {
		return ""
	}
	salt = GetSha1Sum(salt)
	streamb := []byte(stream)
	strb := []byte(str)
	saltb := []byte(salt)
	lockLen := len(stream)

	out := make([]byte, 0, len(strb))
	for i := 0; i < len(strb); i++ {
		k := i % len(saltb)
		pos := strpos(stream, string(strb[i]))
		if pos < 0 {
			pos = 0 // 字符不在stream里时按0处理，旧实现会直接负下标panic
		}
		j := (pos + int(saltb[k])) % lockLen
		out = append(out, streamb[j])
	}
	return string(out)
}

// DecodeSalt 解盐
//
// Deprecated: 该算法是替换式混淆，不具备加密强度，新代码请使用 DecryptGCM。
func DecodeSalt(str, stream, salt string) string {
	if len(str) == 0 || len(stream) == 0 {
		return ""
	}
	salt = GetSha1Sum(salt)
	streamb := []byte(stream)
	strb := []byte(str)
	saltb := []byte(salt)
	lockLen := len(stream)

	out := make([]byte, 0, len(strb))
	for i := 0; i < len(strb); i++ {
		k := i % len(saltb)
		pos := strpos(stream, string(strb[i]))
		if pos < 0 {
			pos = 0
		}
		j := pos - int(saltb[k])
		for j < 0 {
			j += lockLen
		}
		for j >= lockLen {
			j -= lockLen
		}
		out = append(out, streamb[j])
	}
	return string(out)
}
