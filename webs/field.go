// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/idcsource/insight00-lib/base"
)

const (
	defaultMaxMemory   = 32 << 20 // 表单默认内存上限 32MB
	defaultMaxFileSize = 16 << 20 // 单个上传文件默认上限 16MB
)

// FieldType 表单字段类型
type FieldType uint

const (
	// 表单输入项内容
	FIELD_FORM_OTHER        FieldType = iota // 未知类型
	FIELD_FORM_TEXT                          // 文本：test
	FIELD_FORM_TEXTAREA                      // 文本域：testara
	FIELD_FORM_MARKDOWN                      // Markdown文本：markdown
	FIELD_FORM_EDITOR                        // 编辑器：editor
	FIELD_FORM_MARK                          // 也就是A-Za-z0-9_-：mark
	FIELD_FORM_PATH                          // 路径：path
	FIELD_FORM_LINK                          // 链接：也就是http://或https://或ftp://开头：link
	FIELD_FORM_EMAIL                         // 邮箱：email
	FIELD_FORM_FILE                          // 文件：file
	FIELD_FORM_TIME                          // 时间：time
	FIELD_FORM_DATE                          // 日期：date
	FIELD_FORM_INT                           // 数字:int
	FIELD_FORM_FLOAT                         // 浮点:float
	FIELD_FORM_MONEY                         // 钱:money
	FIELD_FORM_PASSWORD                      // 密码:password（约定为40位十六进制，即sha1散列）
	FIELD_FORM_PASSWORD_TWO                  // 密码两遍输入:passwordt
	FIELD_FORM_ENUM_STRING                   // 字符串类枚举:enums
	FIELD_FORM_ENUM_INT                      // 数字类枚举:enumi
	FIELD_FORM_ENUM_FLOAT                    // 浮点型枚举:enumf
	FIELD_FORM_BOOL                          // 布尔（复选框/开关）:bool
	FIELD_FORM_REGULAR                       // 自定义正则:regular
	FIELD_FORM_JSON                          // JSON文本（原样保留，只校验合法性）:json
)

// 字段类型名到类型的映射，兼容旧配置里的一些写法
var fieldTypeNames = map[string]FieldType{
	"text": FIELD_FORM_TEXT, "test": FIELD_FORM_TEXT,
	"textarea": FIELD_FORM_TEXTAREA, "testara": FIELD_FORM_TEXTAREA,
	"markdown":   FIELD_FORM_MARKDOWN,
	"editor":     FIELD_FORM_EDITOR,
	"mark":       FIELD_FORM_MARK,
	"path":       FIELD_FORM_PATH,
	"link":       FIELD_FORM_LINK,
	"email":      FIELD_FORM_EMAIL,
	"file":       FIELD_FORM_FILE,
	"time":       FIELD_FORM_TIME,
	"date":       FIELD_FORM_DATE,
	"int":        FIELD_FORM_INT,
	"float":      FIELD_FORM_FLOAT,
	"money":      FIELD_FORM_MONEY,
	"password":   FIELD_FORM_PASSWORD,
	"password_2": FIELD_FORM_PASSWORD_TWO, "password2": FIELD_FORM_PASSWORD_TWO,
	"passwordt": FIELD_FORM_PASSWORD_TWO,
	"enum":      FIELD_FORM_ENUM_STRING, "enums": FIELD_FORM_ENUM_STRING,
	"emun":  FIELD_FORM_ENUM_STRING, // 旧版本拼错的写法
	"enumi": FIELD_FORM_ENUM_INT,
	"enumf": FIELD_FORM_ENUM_FLOAT,
	"bool":  FIELD_FORM_BOOL, "checkbox": FIELD_FORM_BOOL, "switch": FIELD_FORM_BOOL,
	"regular": FIELD_FORM_REGULAR, "regex": FIELD_FORM_REGULAR, "regexp": FIELD_FORM_REGULAR,
	"json": FIELD_FORM_JSON,
}

// 字段类型名（用于错误提示）
var fieldTypeText = map[FieldType]string{
	FIELD_FORM_OTHER: "未知", FIELD_FORM_TEXT: "文本", FIELD_FORM_TEXTAREA: "文本域",
	FIELD_FORM_MARKDOWN: "Markdown", FIELD_FORM_EDITOR: "编辑器", FIELD_FORM_MARK: "标记",
	FIELD_FORM_PATH: "路径", FIELD_FORM_LINK: "链接", FIELD_FORM_EMAIL: "邮箱",
	FIELD_FORM_FILE: "文件", FIELD_FORM_TIME: "时间", FIELD_FORM_DATE: "日期",
	FIELD_FORM_INT: "整数", FIELD_FORM_FLOAT: "浮点", FIELD_FORM_MONEY: "金额",
	FIELD_FORM_PASSWORD: "密码", FIELD_FORM_PASSWORD_TWO: "两遍密码",
	FIELD_FORM_ENUM_STRING: "字符串枚举", FIELD_FORM_ENUM_INT: "整数枚举",
	FIELD_FORM_ENUM_FLOAT: "浮点枚举", FIELD_FORM_BOOL: "布尔",
	FIELD_FORM_REGULAR: "正则", FIELD_FORM_JSON: "JSON",
}

// LogFormat 返回类型的可读名字
func (f FieldType) String() string {
	if s, ok := fieldTypeText[f]; ok {
		return s
	}
	return "未知"
}

type CheckStatus uint8

const (
	// 检查状态
	CHECK_STATUS_NO     CheckStatus = iota // 检查状态不对
	CHECK_STATUS_OK                        // 检查OK
	CHECK_STATUS_NULL                      // 为空
	CHECK_STATUS_ERROR                     // 错误
	CHECK_STATUS_ERROR2                    // 错误2
	CHECK_STATUS_ERROR3                    // 错误3
)

// String 状态的文字说明，便于排查
func (c CheckStatus) String() string {
	switch c {
	case CHECK_STATUS_OK:
		return "OK"
	case CHECK_STATUS_NULL:
		return "NULL"
	case CHECK_STATUS_ERROR:
		return "ERROR"
	case CHECK_STATUS_ERROR2:
		return "ERROR2"
	case CHECK_STATUS_ERROR3:
		return "ERROR3"
	}
	return "NO"
}

// 单个字段信息
type FieldConfig struct {
	Name          string    // 字段名
	DisName       string    // 显示名称
	DatabaseField string    // 对应数据库字段名
	RoleField     string    // 对应角色内字段名
	UseIt         bool      // 是否启用
	Type          FieldType // 类型
	CanNull       bool      // 是否可以为空
	Info          string    // 说明信息
	Min           int64     // 最小长度或最小数字
	Max           int64     // 最大长度或最大数字
	EnumString    []string  // 字符串枚举的限定值范围
	EnumInt       []int64   // 数字型枚举的限定值范围
	EnumFloat     []float64 // 浮点型枚举的限定值范围
	Other         string    // 其他状态

	Regular string   // FIELD_FORM_REGULAR 使用的正则
	Accept  []string // FIELD_FORM_FILE 允许的扩展名，如 []string{".jpg", ".png"}，空表示不限制
	MaxSize int64    // FIELD_FORM_FILE 单文件字节上限，0 表示用 defaultMaxFileSize
}

// 静态字段设置
type StaticFields map[string]*FieldConfig

// 运行时字段设置
type RuntimeFields map[string]*FieldConfig

type FormData struct {
	FieldsConfig RuntimeFields
	R            *http.Request
	Ip           *base.InputProcessor
}

// OneFormData 一个字段的值。
// 同一个结构体里按字段类型只有对应的那一个值有意义，其余为零值。
type OneFormData struct {
	Int    int64                 // INT / ENUM_INT / TIME(秒) / DATE(unix) / MONEY(分)
	Float  float64               // FLOAT / MONEY(元)
	String string                // 文本类字段（已按 Ip 的转义设置处理）
	Bool   bool                  // BOOL
	Null   bool                  // 是否为空
	File   *multipart.FileHeader // FILE
	Err    int                   // InputProcessor 的错误码，0 表示正常
}

// HTML 把文本类字段按 HTML 方式输出（转义 + 换行）
func (o OneFormData) HTML() string {
	ip := base.NewInputProcessor()
	return ip.TextareaOut(base.EscapeHTML(o.String), false)
}

// Multiline 把文本域内容转成段落或换行
func (o OneFormData) Multiline(paragraph bool) string {
	ip := base.NewInputProcessor()
	return ip.TextareaOut(o.String, paragraph)
}

// EditorHTML 把编辑器字段还原成可再次编辑的内容
func (o OneFormData) EditorHTML() string {
	ip := base.NewInputProcessor()
	return ip.EditorRe(o.String)
}

// FileName 文件字段的原始文件名（文件名已做过路径清理）
func (o OneFormData) FileName() string {
	if o.File == nil {
		return ""
	}
	return o.File.Filename
}

// NewFormData 准备运行时字段设置
//
// sfc 是 unit 级别的全部字段定义，config 是针对当前节点的字段设定
// （形如 "true, text, 标题, 说明, 0, 100"），sfc 会按 config 生成一份运行时副本。
//
// maxmemory 是上传表单占用的内存上限（单位 MB），传 0 使用默认的 32MB。
func NewFormData(config Configer, sfc StaticFields, r *http.Request, maxmemory int64) (fd *FormData, err error) {
	if r == nil {
		return nil, errors.New("webs[NewFormData]: request 不能为 nil")
	}
	if config == nil {
		return nil, errors.New("webs[NewFormData]: config 不能为 nil")
	}
	fd = &FormData{
		R:  r,
		Ip: base.NewInputProcessor(),
	}
	afc, err := fd.prepareRuntimeFields(config, sfc)
	if err != nil {
		return nil, err
	}
	fd.FieldsConfig = afc

	// 表单只解析一次，重复解析会覆盖已解析的内容
	if fd.R.PostForm == nil {
		if maxmemory <= 0 || maxmemory > 1024 {
			maxmemory = defaultMaxMemory >> 20
		}
		if err = fd.R.ParseMultipartForm(maxmemory << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
			return nil, fmt.Errorf("webs[NewFormData]: 解析表单失败: %v", err)
		}
	}
	if fd.R.PostForm == nil {
		fd.R.PostForm = make(map[string][]string)
	}
	return fd, nil
}

// SetEscape 设置是否对文本做 HTML 转义（默认开启）。
// 做接口/入库时建议关闭，转义放到输出环节做。
func (fd *FormData) SetEscape(escape bool) {
	fd.Ip.SetEscape(escape)
}

// SetRuneCount 设置长度是否按字符计算（默认按字节）
func (fd *FormData) SetRuneCount(useRune bool) {
	fd.Ip.SetRuneCount(useRune)
}

// 准备运行时字段设置
func (fd *FormData) prepareRuntimeFields(config Configer, sfc StaticFields) (rfc RuntimeFields, err error) {
	rfc = make(map[string]*FieldConfig, len(sfc))
	for k, sf := range sfc {
		if sf == nil {
			continue
		}
		// 这里必须复制一份：StaticFields 是 unit 级别的共享数据，
		// 直接在原对象上改会让并发请求互相踩，也是数据竞争。
		field := *sf
		field.EnumString = append([]string(nil), sf.EnumString...)
		field.EnumInt = append([]int64(nil), sf.EnumInt...)
		field.EnumFloat = append([]float64(nil), sf.EnumFloat...)
		field.Accept = append([]string(nil), sf.Accept...)
		if field.Name == "" {
			field.Name = k
		}

		cf, errs := config.GetEnum(k)
		if errs != nil {
			// 配置里没有这个字段就按不使用处理
			field.UseIt = false
		} else if err = fd.getOneFieldConfig(&field, cf); err != nil {
			return nil, fmt.Errorf("webs[FormData]: 字段 %v 的配置有误: %v", k, err)
		}
		rfc[k] = &field
	}
	return rfc, nil
}

// getOneFieldConfig 解析形如 "true, text, 显示名, 说明, 最小值, 最大值" 的配置
func (fd *FormData) getOneFieldConfig(field *FieldConfig, config []string) (err error) {
	for i, ocf := range config {
		ocf = strings.TrimSpace(ocf)
		switch i {
		case 0:
			field.UseIt = (ocf == "true" || ocf == "1" || ocf == "yes" || ocf == "on")
		case 1:
			if ocf == "" {
				continue
			}
			ft, ok := fieldTypeNames[strings.ToLower(ocf)]
			if ok == false {
				return fmt.Errorf("未知字段类型 %q", ocf)
			}
			field.Type = ft
		case 2:
			field.DisName = ocf
		case 3:
			field.Info = ocf
		case 4:
			if ocf == "" {
				continue
			}
			min, e := strconv.ParseInt(ocf, 10, 64)
			if e != nil {
				return fmt.Errorf("最小值 %q 不是整数: %v", ocf, e)
			}
			field.Min = min
		case 5:
			if ocf == "" {
				continue
			}
			max, e := strconv.ParseInt(ocf, 10, 64)
			if e != nil {
				return fmt.Errorf("最大值 %q 不是整数: %v", ocf, e)
			}
			field.Max = max
		}
	}
	if field.UseIt == true && field.Type == FIELD_FORM_OTHER {
		return fmt.Errorf("启用的字段没有指定类型")
	}
	if field.Type == FIELD_FORM_REGULAR && field.Regular == "" {
		return fmt.Errorf("regular 类型必须设置 Regular 正则")
	}
	return nil
}

// Get 获取一个的值。
// 任何不符合要求的输入值，check 都会返回 CHECK_STATUS_ERROR 或 CHECK_STATUS_NO。
// 允许为空且实际为空时返回 CHECK_STATUS_NULL。
// 字段在运行时标注为不使用，则不做检查直接返回 CHECK_STATUS_OK。
func (fd *FormData) Get(field string, cannull bool) (fdata OneFormData, check CheckStatus) {
	f, have := fd.FieldsConfig[field]
	if have == false || f == nil {
		return OneFormData{}, CHECK_STATUS_ERROR
	}
	if f.UseIt == false {
		return OneFormData{}, CHECK_STATUS_OK
	}
	if f.Type == FIELD_FORM_FILE {
		return fd.checkOneFile(f, 0, cannull)
	}
	formd, find := fd.R.PostForm[field]
	if find == false || len(formd) == 0 {
		return OneFormData{}, CHECK_STATUS_ERROR
	}
	return fd.checkOne(formd, 0, f, cannull)
}

// GetAll 获取一个的值的集合（post 的同名情况）
func (fd *FormData) GetAll(field string, cannull bool) (data []OneFormData, check CheckStatus) {
	f, have := fd.FieldsConfig[field]
	if have == false || f == nil {
		return nil, CHECK_STATUS_ERROR
	}
	if f.UseIt == false {
		return []OneFormData{{}}, CHECK_STATUS_OK
	}
	if f.Type == FIELD_FORM_FILE {
		files := fd.fileList(field)
		if len(files) == 0 {
			if cannull {
				return nil, CHECK_STATUS_NULL
			}
			return nil, CHECK_STATUS_NO
		}
		data = make([]OneFormData, 0, len(files))
		for i := range files {
			one, c := fd.checkOneFile(f, i, cannull)
			if c != CHECK_STATUS_OK && c != CHECK_STATUS_NULL {
				return nil, c
			}
			data = append(data, one)
		}
		return data, CHECK_STATUS_OK
	}
	formd, find := fd.R.PostForm[field]
	if find == false {
		return nil, CHECK_STATUS_ERROR
	}
	data = make([]OneFormData, len(formd))
	for i := range formd {
		fdata, c := fd.checkOne(formd, i, f, cannull)
		if c != CHECK_STATUS_OK && c != CHECK_STATUS_NULL {
			return nil, c
		}
		data[i] = fdata
	}
	return data, CHECK_STATUS_OK
}

// Fields 获取 fields 指定的全部字段的值，内部使用 Get 而不是 GetAll。
// 只要有一个输入不符合要求就整体失败。
func (fd *FormData) Fields(fields map[string]bool) (data map[string]OneFormData, check CheckStatus) {
	data = make(map[string]OneFormData, len(fields))
	for name, cannull := range fields {
		fdata, c := fd.Get(name, cannull)
		if c != CHECK_STATUS_OK && c != CHECK_STATUS_NULL {
			return nil, c
		}
		data[name] = fdata
	}
	return data, CHECK_STATUS_OK
}

// CheckAll 一次检查多个字段，返回"字段显示名 -> 错误说明"的map，方便模板回显。
// 全部通过时返回空 map。
func (fd *FormData) CheckAll(fields map[string]bool) map[string]string {
	errs := make(map[string]string)
	for name, cannull := range fields {
		f := fd.FieldsConfig[name]
		fdata, c := fd.Get(name, cannull)
		if c == CHECK_STATUS_OK || c == CHECK_STATUS_NULL {
			continue
		}
		dis := name
		if f != nil && f.DisName != "" {
			dis = f.DisName
		}
		if fdata.Err != 0 {
			errs[dis] = fd.Ip.ErrText(fdata.Err)
		} else {
			errs[dis] = CheckText(c, f)
		}
	}
	return errs
}

// GetFile 获取一个上传文件
func (fd *FormData) GetFile(field string) (fh *multipart.FileHeader, check CheckStatus) {
	f, have := fd.FieldsConfig[field]
	if have == false || f == nil {
		return nil, CHECK_STATUS_ERROR
	}
	if f.UseIt == false {
		return nil, CHECK_STATUS_OK
	}
	if f.Type != FIELD_FORM_FILE {
		return nil, CHECK_STATUS_ERROR
	}
	one, c := fd.checkOneFile(f, 0, f.CanNull)
	return one.File, c
}

// SaveFile 把上传的文件存到 dir 下。
// name 为空时使用原始文件名（已清理过路径）；overwrite=false 时遇到同名文件会报错。
// 返回落盘后的完整路径。
func (fd *FormData) SaveFile(field, dir, name string, overwrite bool) (path string, err error) {
	fh, check := fd.GetFile(field)
	if check == CHECK_STATUS_NULL {
		return "", errors.New("webs[FormData]SaveFile: 没有上传文件")
	}
	if check != CHECK_STATUS_OK {
		return "", fmt.Errorf("webs[FormData]SaveFile: 文件校验失败(%s)", check)
	}
	if name == "" {
		name = fh.Filename
	}
	name = safeFileName(name)
	if name == "" {
		return "", errors.New("webs[FormData]SaveFile: 文件名为空")
	}
	if dir == "" {
		dir = "."
	}
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("webs[FormData]SaveFile: %v", err)
	}
	path = filepath.Join(dir, name)
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if overwrite == false {
		flag = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	// os.Root 保证就算文件名里有奇怪的东西也写不出 dir 之外
	root, rerr := os.OpenRoot(dir)
	if rerr != nil {
		return "", fmt.Errorf("webs[FormData]SaveFile: %v", rerr)
	}
	defer root.Close()
	dst, err := root.OpenFile(name, flag, 0o644)
	if err != nil {
		return "", fmt.Errorf("webs[FormData]SaveFile: %v", err)
	}
	defer dst.Close()

	src, err := fh.Open()
	if err != nil {
		return "", fmt.Errorf("webs[FormData]SaveFile: %v", err)
	}
	defer src.Close()

	if _, err = io.Copy(dst, src); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("webs[FormData]SaveFile: %v", err)
	}
	return path, nil
}

// fileList 取某个字段的全部上传文件
func (fd *FormData) fileList(field string) []*multipart.FileHeader {
	if fd.R.MultipartForm == nil {
		return nil
	}
	return fd.R.MultipartForm.File[field]
}

// checkOneFile 检查第 i 个上传文件（大小与扩展名）
func (fd *FormData) checkOneFile(fc *FieldConfig, i int, cannull bool) (now OneFormData, check CheckStatus) {
	files := fd.fileList(fc.Name)
	if len(files) == 0 {
		now.Null = true
		if cannull {
			return now, CHECK_STATUS_NULL
		}
		return now, CHECK_STATUS_NO
	}
	if i < 0 || i >= len(files) {
		return now, CHECK_STATUS_ERROR
	}
	fh := files[i]
	if code := checkFileHeader(fc, fh); code != 0 {
		now.Err = code
		return now, CHECK_STATUS_ERROR
	}
	now.File = fh
	return now, CHECK_STATUS_OK
}

// checkFileHeader 返回 0 表示通过，2 表示超大小，4 表示扩展名不被允许
func checkFileHeader(fc *FieldConfig, fh *multipart.FileHeader) int {
	maxsize := fc.MaxSize
	if maxsize <= 0 {
		maxsize = defaultMaxFileSize
	}
	if fh.Size > maxsize {
		return 2
	}
	if len(fc.Accept) > 0 {
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		ok := false
		for _, one := range fc.Accept {
			one = strings.ToLower(strings.TrimSpace(one))
			if one == "" {
				continue
			}
			if strings.HasPrefix(one, ".") == false {
				one = "." + one
			}
			if ext == one {
				ok = true
				break
			}
		}
		if ok == false {
			return 4
		}
	}
	return 0
}

// safeFileName 只保留文件名本身，去掉目录与危险字符
func safeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.TrimSpace(name)
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	return name
}

// checkOne 检查第 i 个同名值
func (fd *FormData) checkOne(s []string, i int, fc *FieldConfig, cannull bool) (now OneFormData, check CheckStatus) {
	now = OneFormData{}
	if i < 0 || i >= len(s) {
		return now, CHECK_STATUS_ERROR
	}
	s1 := strings.TrimSpace(s[i])
	if fc.UseIt == false {
		return now, CHECK_STATUS_OK
	}
	if len(s1) == 0 {
		now.Null = true
		if cannull == true {
			return now, CHECK_STATUS_NULL
		}
		return now, CHECK_STATUS_NO
	}

	var ec int
	switch fc.Type {
	case FIELD_FORM_TEXT, FIELD_FORM_PATH:
		now.String, ec = fd.Ip.Text(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_TEXTAREA:
		// 文本域保留换行，只做转义与长度检查
		now.String, ec = fd.Ip.Text(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_MARKDOWN, FIELD_FORM_EDITOR:
		now.String, ec = fd.Ip.EditorIn(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_MARK:
		now.String, ec = fd.Ip.Mark(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_LINK:
		now.String, ec = fd.Ip.Url(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_EMAIL:
		now.String, ec = fd.Ip.Email(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_REGULAR:
		// 正则校验通过后原样返回：自定义格式再做HTML转义容易把语义改坏
		now.String, ec = fd.Ip.Regular(s[i], cannull, fc.Regular)
	case FIELD_FORM_JSON:
		if json.Valid([]byte(s1)) == false {
			ec = 4
		} else {
			// JSON 要原样使用，不能做 HTML 转义
			now.String = s1
		}
	case FIELD_FORM_TIME:
		now.Int, now.String, ec = parseTimeField(s1)
	case FIELD_FORM_DATE:
		now.Int, now.String, ec = parseDateField(s1)
	case FIELD_FORM_INT:
		now.Int, ec = fd.Ip.Int(s[i], cannull, fc.Min, fc.Max)
	case FIELD_FORM_FLOAT:
		now.Float, ec = fd.Ip.Float(s[i], cannull, float64(fc.Min), float64(fc.Max))
	case FIELD_FORM_MONEY:
		now.Float, now.Int, now.String, ec = parseMoneyField(s1, fc)
	case FIELD_FORM_PASSWORD:
		now.String, ec = fd.Ip.Password(s[i], cannull)
	case FIELD_FORM_PASSWORD_TWO:
		// 需要两遍输入，值不足时直接判定为错误（旧实现会越界 panic）
		if i+1 >= len(s) {
			return now, CHECK_STATUS_ERROR
		}
		now.String, ec = fd.Ip.PasswordTwo(s[i], s[i+1], cannull)
	case FIELD_FORM_ENUM_STRING:
		now.String, ec = fd.Ip.Enum(s[i], cannull, fc.EnumString)
	case FIELD_FORM_ENUM_INT:
		v, e := fd.Ip.Int(s[i], cannull, 0, 0)
		if e == 0 && containsInt64(fc.EnumInt, v) == false {
			e = 2
		}
		now.Int, ec = v, e
	case FIELD_FORM_ENUM_FLOAT:
		v, e := fd.Ip.Float(s[i], cannull, 0, 0)
		if e == 0 && containsFloat64(fc.EnumFloat, v) == false {
			e = 2
		}
		now.Float, ec = v, e
	case FIELD_FORM_BOOL:
		now.Bool, ec = parseBoolField(s1)
	case FIELD_FORM_FILE:
		// 文件字段走 checkOneFile，这里只兜底
		return fd.checkOneFile(fc, 0, cannull)
	default:
		// 未定义类型不接收任何内容
		return now, CHECK_STATUS_ERROR
	}

	now.Err = ec
	if ec == 1 {
		// 不能为空
		now.Null = true
		return now, CHECK_STATUS_NO
	}
	if ec != 0 {
		return now, CHECK_STATUS_ERROR
	}
	return now, CHECK_STATUS_OK
}

// parseBoolField 复选框/开关：1/0、true/false、on/off、yes/no、checked 都认
func parseBoolField(s string) (v bool, err int) {
	switch strings.ToLower(s) {
	case "1", "true", "on", "yes", "y", "checked":
		return true, 0
	case "0", "false", "off", "no", "n", "":
		return false, 0
	}
	return false, 4
}

// parseTimeField 时间：支持 "15:04"、"15:04:05" 与纯数字（0-86399 秒）
// 返回当天的秒数与规范化的 "15:04:05"
func parseTimeField(s string) (sec int64, out string, err int) {
	if strings.Contains(s, ":") {
		var t time.Time
		var e error
		for _, layout := range []string{"15:04:05", "15:04"} {
			t, e = time.Parse(layout, s)
			if e == nil {
				break
			}
		}
		if e != nil {
			return 0, "", 4
		}
		sec = int64(t.Hour()*3600 + t.Minute()*60 + t.Second())
		return sec, fmt.Sprintf("%02d:%02d:%02d", t.Hour(), t.Minute(), t.Second()), 0
	}
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n < 0 || n > 86399 {
		return 0, "", 4
	}
	return n, fmt.Sprintf("%02d:%02d:%02d", n/3600, n%3600/60, n%60), 0
}

// parseDateField 日期：支持 "2006-01-02"、"2006/01/02" 与纯数字（unix 时间戳）
// 返回当天 00:00 的 unix 时间与规范化的 "2006-01-02"
func parseDateField(s string) (unix int64, out string, err int) {
	for _, layout := range []string{"2006-01-02", "2006/01/02", time.RFC3339} {
		if t, e := time.ParseInLocation(layout, s, time.Local); e == nil {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
			return t.Unix(), t.Format("2006-01-02"), 0
		}
	}
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil {
		return 0, "", 4
	}
	t := time.Unix(n, 0).In(time.Local)
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	return t.Unix(), t.Format("2006-01-02"), 0
}

// parseMoneyField 金额：最多两位小数，负数不接收。
// Float 是元，Int 是分（便于入库做整数运算），String 是保留两位的字符串。
func parseMoneyField(s string, fc *FieldConfig) (yuan float64, cent int64, out string, err int) {
	v, e := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if e != nil {
		return 0, 0, "", 2
	}
	if v < 0 {
		return 0, 0, "", 4
	}
	if v < float64(fc.Min) || (fc.Max > 0 && v > float64(fc.Max)) {
		return 0, 0, "", 3
	}
	cent = int64(v*100 + 0.5)
	yuan = float64(cent) / 100
	return yuan, cent, strconv.FormatFloat(yuan, 'f', 2, 64), 0
}

// CheckText 把检查状态转换成便于展示的说明
func CheckText(c CheckStatus, field *FieldConfig) string {
	name := "字段"
	if field != nil && field.DisName != "" {
		name = field.DisName
	}
	switch c {
	case CHECK_STATUS_OK:
		return name + "检查通过"
	case CHECK_STATUS_NULL:
		return name + "为空"
	case CHECK_STATUS_NO:
		return name + "不能为空"
	case CHECK_STATUS_ERROR:
		return name + "的内容不符合要求"
	}
	return fmt.Sprintf("%s检查失败(%s)", name, c.String())
}

func containsInt64(list []int64, v int64) bool {
	for _, one := range list {
		if one == v {
			return true
		}
	}
	return false
}

func containsFloat64(list []float64, v float64) bool {
	for _, one := range list {
		if one == v {
			return true
		}
	}
	return false
}
