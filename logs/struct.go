// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

package logs

// 接口实现
type Logser interface {
	WriteLog(log string) (err error)      // 写一条log
	ReadLogs() (logs []string, err error) // 读全部log
	ReadLast() (l string, err error)      // 读最后一条
	Close()                               //关闭
}

// StructuredLogser 支持级别和结构化字段的日志实现（FileLoger、RunLoger 都实现了它）。
// Logser 保持原样，老的调用方不受影响。
type StructuredLogser interface {
	Logser
	WriteLogEntry(e LogEntry) (err error) // 写一条结构化日志
	SetLevel(l LogLevel)                  // 设置最低输出级别
	GetLevel() LogLevel                   // 查看最低输出级别
	SetFormat(f LogFormat)                // 设置输出格式（文本/JSON）
}
