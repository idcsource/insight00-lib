// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package logs

import (
	"fmt"
	"strings"
)

type LogsType uint8

const (
	LOGS_TYPE_IS_RUNTIME_LOG LogsType = iota
	LOGS_TYPE_IS_FILE_LOG
)

const (
	FILE_LOGER_MAX_LOG    uint64 = 1000
	FILE_LOGER_WRITE_CHAN int    = 10
	// 默认保留的轮转日志文件个数，防止长期运行把磁盘写满
	FILE_LOGER_KEEP_FILES uint64 = 32
)

// LogLevel 日志级别
type LogLevel uint8

const (
	LOG_LEVEL_DEBUG LogLevel = iota // 调试
	LOG_LEVEL_INFO                  // 普通信息
	LOG_LEVEL_WARN                  // 警告
	LOG_LEVEL_ERROR                 // 错误
	LOG_LEVEL_FATAL                 // 致命
)

// String 级别的文字表示
func (l LogLevel) String() string {
	switch l {
	case LOG_LEVEL_DEBUG:
		return "DEBUG"
	case LOG_LEVEL_INFO:
		return "INFO"
	case LOG_LEVEL_WARN:
		return "WARN"
	case LOG_LEVEL_ERROR:
		return "ERROR"
	case LOG_LEVEL_FATAL:
		return "FATAL"
	}
	return "UNKNOWN"
}

// ParseLogLevel 从字符串解析级别，兼容 debug/info/warn/warning/error/fatal
func ParseLogLevel(s string) (LogLevel, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug", "trace":
		return LOG_LEVEL_DEBUG, nil
	case "info", "", "notice":
		return LOG_LEVEL_INFO, nil
	case "warn", "warning":
		return LOG_LEVEL_WARN, nil
	case "error", "err":
		return LOG_LEVEL_ERROR, nil
	case "fatal", "panic", "critical":
		return LOG_LEVEL_FATAL, nil
	}
	return LOG_LEVEL_INFO, fmt.Errorf("logs: 未知的日志级别 %q", s)
}

// LogFormat 日志输出格式
type LogFormat uint8

const (
	LOG_FORMAT_TEXT LogFormat = iota // 文本，人读友好、方便 grep
	LOG_FORMAT_JSON                  // 一行一个 JSON 对象，方便日志采集
)
