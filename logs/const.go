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

// Level 日志级别
type Level uint8

const (
	LEVEL_DEBUG Level = iota // 调试
	LEVEL_INFO               // 普通信息
	LEVEL_WARN               // 警告
	LEVEL_ERROR              // 错误
	LEVEL_FATAL              // 致命
)

// String 级别的文字表示
func (l Level) String() string {
	switch l {
	case LEVEL_DEBUG:
		return "DEBUG"
	case LEVEL_INFO:
		return "INFO"
	case LEVEL_WARN:
		return "WARN"
	case LEVEL_ERROR:
		return "ERROR"
	case LEVEL_FATAL:
		return "FATAL"
	}
	return "UNKNOWN"
}

// ParseLevel 从字符串解析级别，兼容 debug/info/warn/warning/error/fatal
func ParseLevel(s string) (Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug", "trace":
		return LEVEL_DEBUG, nil
	case "info", "", "notice":
		return LEVEL_INFO, nil
	case "warn", "warning":
		return LEVEL_WARN, nil
	case "error", "err":
		return LEVEL_ERROR, nil
	case "fatal", "panic", "critical":
		return LEVEL_FATAL, nil
	}
	return LEVEL_INFO, fmt.Errorf("logs: 未知的日志级别 %q", s)
}

// Format 日志输出格式
type Format uint8

const (
	FORMAT_TEXT Format = iota // 文本，人读友好、方便 grep
	FORMAT_JSON               // 一行一个 JSON 对象，方便日志采集
)
