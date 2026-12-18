// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> stephenfmqin@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

package logs

import (
	"sync"
	"sync/atomic"
)

// 一个符合logs.Logser接口的runtimelog，内部是固定长度的环形缓冲
type RunLoger struct {
	max    int64
	now    int64 // 这是下次要写的位置
	count  int64 // 已经写入的条数，最多等于max
	logs   []string
	lock   *sync.RWMutex
	level  int32 // 原子变量，最低输出级别
	format int32 // 原子变量，输出格式
}

// 一个符合logs.Logser接口的runtimelog实例的创建，max为最大记录log的条数。
// max 不大于 0 时按 1 处理（旧实现会直接panic）。
func NewRunLoger(max int64) (rl *RunLoger, err error) {
	if max <= 0 {
		max = 1
	}
	rl = &RunLoger{
		max:  max,
		now:  0,
		logs: make([]string, max),
		lock: new(sync.RWMutex),
	}
	return
}

// WriteLog 追加一条Log，按 INFO 级别处理
func (rl *RunLoger) WriteLog(l string) (err error) {
	return rl.WriteLogEntry(NewLogEntry(LOG_LEVEL_INFO, l))
}

// LogEntry 追加一条结构化日志
func (rl *RunLoger) WriteLogEntry(e LogEntry) (err error) {
	if e.Level < rl.GetLevel() {
		return nil
	}
	line, ferr := e.Line(LogFormat(atomic.LoadInt32(&rl.format)))
	if ferr != nil {
		line = e.Text()
	}

	rl.lock.Lock()
	defer rl.lock.Unlock()

	rl.logs[rl.now] = line
	rl.now++
	if rl.now == rl.max {
		rl.now = 0
	}
	if rl.count < rl.max {
		rl.count++
	}
	return
}

// SetLevel 设置最低输出级别
func (rl *RunLoger) SetLevel(l LogLevel) {
	atomic.StoreInt32(&rl.level, int32(l))
}

// GetLevel 查看最低输出级别
func (rl *RunLoger) GetLevel() LogLevel {
	return LogLevel(atomic.LoadInt32(&rl.level))
}

// SetFormat 设置输出格式
func (rl *RunLoger) SetFormat(f LogFormat) {
	atomic.StoreInt32(&rl.format, int32(f))
}

// ReadLogs 按写入顺序读取所有log
func (rl *RunLoger) ReadLogs() (logs []string, err error) {
	rl.lock.RLock()
	defer rl.lock.RUnlock()

	logs = make([]string, 0, rl.count)
	// 缓冲写满后，最老的一条在 now 的位置
	start := rl.now
	if rl.count < rl.max {
		start = 0
	}
	for i := int64(0); i < rl.count; i++ {
		idx := (start + i) % rl.max
		logs = append(logs, rl.logs[idx])
	}
	return
}

// ReadLast 读最后一条log
func (rl *RunLoger) ReadLast() (l string, err error) {
	rl.lock.RLock()
	defer rl.lock.RUnlock()

	if rl.count == 0 {
		return "", nil
	}
	idx := rl.now - 1
	if idx < 0 {
		idx = rl.max - 1
	}
	return rl.logs[idx], nil
}

// Close 关闭清空
func (rl *RunLoger) Close() {
	rl.lock.Lock()
	defer rl.lock.Unlock()
	rl.now = 0
	rl.count = 0
	rl.logs = make([]string, rl.max)
}
