// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Insight 0+0各包共同使用的辅助函数
package base

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 文本转义表，替换时按出现顺序单遍扫描，不会对替换结果二次转义
var textReplacer = strings.NewReplacer(
	"&", "&amp;", // 必须放在最前面，否则会把后面生成的实体再次转义
	"<", "&lt;",
	">", "&gt;",
	"\"", "&quot;", // 旧实现误写成 &guot;，是个真实生成的坏实体
	"'", "&#039;",
	"|", "&brvbar;",
	"`", "&acute;",
)

// 编辑器输入需要剔除的危险标签
var (
	reScriptBlock = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`)
	reScriptOnce  = regexp.MustCompile(`(?is)</?script\b[^>]*>`)
	reDangerTag   = regexp.MustCompile(`(?is)</?(iframe|frame|object|embed|applet|style|form|meta|link|base)\b[^>]*>`)
)

// 允许输出的连接协议
var urlSchemes = map[string]bool{
	"http":   true,
	"https":  true,
	"ftp":    true,
	"ftps":   true,
	"mailto": true,
}

// InputProcessor 输入处理器
type InputProcessor struct {
	reScript *regexp.Regexp
	reMark   *regexp.Regexp
	reEmail  *regexp.Regexp
	reUrl    *regexp.Regexp
	reScheme *regexp.Regexp

	useRune bool // 长度是否按字符（rune）计算，默认按字节
	escape  bool // 是否对文本做HTML转义，默认开启
}

// NewInputProcessor 创建输入处理
func NewInputProcessor() (ip *InputProcessor) {
	ip = &InputProcessor{
		reScript: regexp.MustCompile(`(?is)<script`),
		reMark:   regexp.MustCompile(`^[A-Za-z0-9_-]+$`),
		reEmail:  regexp.MustCompile(`^[A-Za-z0-9]+([._%+-][A-Za-z0-9]+)*@[A-Za-z0-9]+([.-][A-Za-z0-9]+)*\.[A-Za-z]{2,63}$`),
		reUrl:    regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`),
		reScheme: regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*)://`),
		useRune:  false,
		escape:   true,
	}
	return
}

// SetRuneCount 设置长度校验是按字符（rune）还是按字节计算，默认按字节（与旧版本行为一致）
func (ip *InputProcessor) SetRuneCount(useRune bool) {
	ip.useRune = useRune
}

// SetEscape 设置是否需要做HTML转义，默认开启。
// 如果输入是给接口（JSON）或要原样入库，建议关闭转义，转义应当发生在输出环节。
func (ip *InputProcessor) SetEscape(escape bool) {
	ip.escape = escape
}

// EscapeHTML 对文本做HTML实体转义，不裁剪、不判长度，供输出环节使用
func EscapeHTML(text string) string {
	return textReplacer.Replace(text)
}

// replaceText 替换危险字符
func (ip *InputProcessor) replaceText(text string) string {
	if ip.escape == false {
		return text
	}
	return textReplacer.Replace(text)
}

// textLen 按当前设定的口径计算长度
func (ip *InputProcessor) textLen(text string) int64 {
	if ip.useRune {
		return int64(utf8.RuneCountInString(text))
	}
	return int64(len(text))
}

// minOrMax 按要求判断字符长度是否符合要求，max 不大于 0 视为不限制
func (ip *InputProcessor) minOrMax(text string, min, max int64) (err int) {
	textLen := ip.textLen(text)
	if textLen < min {
		return 2
	}
	if max > 0 && textLen > max {
		return 3
	}
	return 0
}

// Text 处理简单文本输入，替换可能引起注入的字符、判断长度等。
// 长度判断针对原始输入（转义前），避免转义把 & 变成 &amp; 之后超长误判。
func (ip *InputProcessor) Text(text string, cannull bool, min, max int64) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if err = ip.minOrMax(text, min, max); err != 0 {
		return "", err
	}
	return ip.replaceText(text), 0
}

// Mark 处理作为标记的的字符串，只能由字母数字和连字符组成
func (ip *InputProcessor) Mark(text string, cannull bool, min, max int64) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if err = ip.minOrMax(text, min, max); err != 0 {
		return "", err
	}
	if ip.reMark.MatchString(text) == false {
		return "", 4
	}
	return text, 0
}

// EditorIn 处理编辑器的输入，除了字数检测外，主要是过滤危险标签。
// 说明：这里只处理最常见的注入形态，不是完整的HTML净化器，输出仍应配合CSP等前端手段。
func (ip *InputProcessor) EditorIn(text string, cannull bool, min, max int64) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if err = ip.minOrMax(text, min, max); err != 0 {
		return "", err
	}
	text = reScriptBlock.ReplaceAllString(text, "")
	text = reScriptOnce.ReplaceAllString(text, "")
	text = reDangerTag.ReplaceAllString(text, "")
	if ip.escape {
		text = strings.ReplaceAll(text, "`", "&acute;")
	}
	text = strings.ReplaceAll(text, "'", "''")
	return text, 0
}

// EditorRe 处理编辑器的重新编辑，把入库时的转义还原
func (ip *InputProcessor) EditorRe(text string) string {
	text = strings.ReplaceAll(text, "&acute;", "`")
	text = strings.ReplaceAll(text, "&#039;", "''")
	return text
}

// TextareaOut 处理文本域的输出，主要就是对换行符进行处理，
// thetype为true则转成<p>，为false则转为<br>
func (ip *InputProcessor) TextareaOut(text string, thetype bool) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if thetype == true {
		text = strings.ReplaceAll(text, "\n", "</p><p>")
		return "<p>" + text + "</p>"
	}
	return strings.ReplaceAll(text, "\n", "<br>")
}

// Int 输入是否为整数，max 不大于 0 视为不限制最大值
func (ip *InputProcessor) Int(text string, cannull bool, min, max int64) (num int64, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return 0, 1
		}
		return 0, 0
	}
	num, e := strconv.ParseInt(text, 10, 64)
	if e != nil {
		return 0, 2
	}
	if num < min || (max > 0 && num > max) {
		return 0, 3
	}
	return num, 0
}

// Float 输入是否为浮点，max 不大于 0 视为不限制最大值
func (ip *InputProcessor) Float(text string, cannull bool, min, max float64) (num float64, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return 0, 1
		}
		return 0, 0
	}
	num, e := strconv.ParseFloat(text, 64)
	if e != nil {
		return 0, 2
	}
	if num < min || (max > 0 && num > max) {
		return 0, 3
	}
	return num, 0
}

// Enum 枚举，判断提供的字符串是否出现在字符串切片里
func (ip *InputProcessor) Enum(text string, cannull bool, enum []string) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	for _, v := range enum {
		if text == v {
			return text, 0
		}
	}
	return "", 2
}

// StringEnum 字符串枚举，与Enum行为一致（保留该名字以兼容旧调用）
func (ip *InputProcessor) StringEnum(text string, cannull bool, enum []string) (textc string, err int) {
	return ip.Enum(text, cannull, enum)
}

// Email 查看格式是不是邮箱地址
func (ip *InputProcessor) Email(text string, cannull bool, min, max int64) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if err = ip.minOrMax(text, min, max); err != 0 {
		return "", err
	}
	if ip.reEmail.MatchString(text) == false {
		return "", 4
	}
	return text, 0
}

// Url 处理连接，如果没有协议就加上http://，协议不在白名单内则报错（err=4）
func (ip *InputProcessor) Url(text string, cannull bool, min, max int64) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if err = ip.minOrMax(text, min, max); err != 0 {
		return "", err
	}
	if ip.reUrl.MatchString(text) == false {
		text = "http://" + text
	} else {
		// 只允许明确列出的协议，避免 javascript:// 之类的注入
		pa := ip.reScheme.FindStringSubmatch(text)
		if pa == nil || urlSchemes[strings.ToLower(pa[1])] == false {
			return "", 4
		}
	}
	return text, 0
}

// Regular 正则判断，提供一个正则表达，如果匹配则返回字符串
func (ip *InputProcessor) Regular(text string, cannull bool, rg string) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	therp, ther := regexp.MatchString(rg, text)
	if ther != nil {
		return "", 2
	}
	if therp == false {
		return "", 3
	}
	return text, 0
}

// Password 处理密码，约定密码是40位十六进制（即sha1散列值）
func (ip *InputProcessor) Password(text string, cannull bool) (textc string, err int) {
	text = strings.TrimSpace(text)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if len(text) != 40 {
		return "", 2
	}
	for _, one := range text {
		if (one >= '0' && one <= '9') || (one >= 'a' && one <= 'f') || (one >= 'A' && one <= 'F') {
			continue
		}
		return "", 2
	}
	return text, 0
}

// PasswordTwo 查看两遍密码
func (ip *InputProcessor) PasswordTwo(text, text2 string, cannull bool) (textc string, err int) {
	text = strings.TrimSpace(text)
	text2 = strings.TrimSpace(text2)
	if len(text) == 0 {
		if cannull == false {
			return "", 1
		}
		return "", 0
	}
	if textc, err = ip.Password(text, cannull); err != 0 {
		return "", err
	}
	if text != text2 {
		return "", 3
	}
	return text, 0
}

// ErrText 把各个检查函数返回的错误码翻译成更容易读的说明
func (ip *InputProcessor) ErrText(err int) string {
	switch err {
	case 0:
		return "ok"
	case 1:
		return "不能为空"
	case 2:
		return "长度不足或格式不正确"
	case 3:
		return "超过最大长度或超出范围"
	case 4:
		return "格式不合法"
	}
	return fmt.Sprintf("未知错误码 %d", err)
}
