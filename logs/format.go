// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package logs

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// LogEntry 一条结构化日志
type LogEntry struct {
	Time   time.Time              // 时间，零值时用当前时间
	Level  LogLevel               // 级别
	Msg    string                 // 正文
	Fields map[string]interface{} // 结构化字段，可为空
}

// NewLogEntry 创建一条日志
func NewLogEntry(level LogLevel, msg string) LogEntry {
	return LogEntry{Time: time.Now(), Level: level, Msg: msg}
}

// WithField 追加一个字段（返回新对象，便于链式调用）
func (e LogEntry) WithField(key string, value interface{}) LogEntry {
	fields := make(map[string]interface{}, len(e.Fields)+1)
	for k, v := range e.Fields {
		fields[k] = v
	}
	fields[key] = value
	e.Fields = fields
	return e
}

// WithFields 批量追加字段
func (e LogEntry) WithFields(m map[string]interface{}) LogEntry {
	if len(m) == 0 {
		return e
	}
	fields := make(map[string]interface{}, len(e.Fields)+len(m))
	for k, v := range e.Fields {
		fields[k] = v
	}
	for k, v := range m {
		fields[k] = v
	}
	e.Fields = fields
	return e
}

// normalized 补默认值
func (e LogEntry) normalized() LogEntry {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	return e
}

// sortedKeys 保证文本输出顺序稳定，便于 diff 和 grep
func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func fieldValue(v interface{}) string {
	switch one := v.(type) {
	case string:
		if strings.ContainsAny(one, " \t\"=") {
			return fmt.Sprintf("%q", one)
		}
		return one
	case error:
		s := one.Error()
		if strings.ContainsAny(s, " \t\"=") {
			return fmt.Sprintf("%q", s)
		}
		return s
	}
	return fmt.Sprintf("%v", v)
}

// Text 文本格式：2026-12-17 10:00:00.123 [INFO] msg key=value
func (e LogEntry) Text() string {
	e = e.normalized()
	var b strings.Builder
	b.WriteString(e.Time.Format("2006-01-02 15:04:05.000"))
	b.WriteString(" [")
	b.WriteString(e.Level.String())
	b.WriteString("] ")
	b.WriteString(e.Msg)
	for _, k := range sortedKeys(e.Fields) {
		b.WriteString(" ")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(fieldValue(e.Fields[k]))
	}
	return b.String()
}

// Json 一行一个 JSON 对象：{"time":"...","level":"info","msg":"...","fields":{...}}
func (e LogEntry) Json() (string, error) {
	e = e.normalized()
	obj := map[string]interface{}{
		"time":  e.Time.Format(time.RFC3339Nano),
		"level": strings.ToLower(e.Level.String()),
		"msg":   e.Msg,
	}
	if len(e.Fields) > 0 {
		obj["fields"] = e.Fields
	}
	data, err := json.Marshal(obj)
	if err != nil {
		// 字段里有无法序列化的值（chan、func 等），退化成 Err 字段，不能因为日志把业务搞挂
		obj["fields"] = fmt.Sprintf("%v", e.Fields)
		obj["fields_error"] = err.Error()
		if data, err = json.Marshal(obj); err != nil {
			return "", err
		}
	}
	return string(data), nil
}

// Line 按指定格式生成一行日志（不含换行符）
func (e LogEntry) Line(f LogFormat) (string, error) {
	if f == LOG_FORMAT_JSON {
		return e.Json()
	}
	return e.Text(), nil
}

// Write 往任意 Logser 写一条结构化日志。
// 如果实现支持 StructuredLogser 就按级别/字段写，否则退化成纯文本。
func WriteLogEntry(l Logser, level LogLevel, msg string, fields map[string]interface{}) error {
	if l == nil {
		return nil
	}
	e := NewLogEntry(level, msg).WithFields(fields)
	if sl, ok := l.(StructuredLogser); ok {
		return sl.WriteLogEntry(e)
	}
	line, err := e.Line(LOG_FORMAT_TEXT)
	if err != nil {
		line = e.Msg
	}
	return l.WriteLog(line)
}
