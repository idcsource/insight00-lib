// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> stephenfmqin@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

package logs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/idcsource/insight00-lib/base"
)

// 写日志的命令，done不为nil时需要把结果回传（用于Flush）
type fileLogCmd struct {
	line string
	done chan error
}

// 一个符合logs.Logser接口的文件log
type FileLoger struct {
	filename     string
	max          uint64 // 单文件最大日志条目数
	now          uint64
	file         *os.File
	lock         *sync.RWMutex
	writechannel chan fileLogCmd
	stop         chan struct{}
	closeonce    *sync.Once
	wg           *sync.WaitGroup
	closed       int32  // 原子变量
	lasterr      error  // 由lock保护
	level        int32  // 原子变量，最低输出级别
	format       int32  // 原子变量，输出格式
	keep         uint64 // 保留的轮转文件个数，0 表示不清理
}

// 一个符合logs.Logser接口的文件log实例的创建
func NewFileLoger(filename string) (fl *FileLoger, err error) {
	filename = base.LocalFile(filename)

	fl = &FileLoger{
		filename:     filename,
		max:          FILE_LOGER_MAX_LOG,
		now:          0,
		lock:         new(sync.RWMutex),
		writechannel: make(chan fileLogCmd, FILE_LOGER_WRITE_CHAN),
		stop:         make(chan struct{}),
		closeonce:    new(sync.Once),
		wg:           new(sync.WaitGroup),
		keep:         FILE_LOGER_KEEP_FILES,
	}
	if fl.file, err = openLogFile(filename); err != nil {
		return nil, fmt.Errorf("logs: %v", err)
	}
	// 查看当前日志文件里面的条目数
	fi, err := fl.file.Stat()
	if err != nil {
		fl.file.Close()
		return nil, fmt.Errorf("logs: %v", err)
	}
	if fi.Size() > 0 {
		if _, err = fl.file.Seek(0, 0); err != nil {
			fl.file.Close()
			return nil, fmt.Errorf("logs: %v", err)
		}
		buf := bufio.NewScanner(fl.file)
		buf.Split(bufio.ScanLines)
		for buf.Scan() {
			fl.now++
		}
		if err = buf.Err(); err != nil {
			fl.file.Close()
			return nil, fmt.Errorf("logs: %v", err)
		}
	}
	// 如果文件大了，就新建
	if fl.now >= fl.max {
		if err = fl.newLogFile(); err != nil {
			fl.file.Close()
			return nil, fmt.Errorf("logs: %v", err)
		}
	}

	fl.wg.Add(1)
	go fl.goToLog() // 非堵塞的写日志

	return fl, nil
}

func openLogFile(filename string) (*os.File, error) {
	return os.OpenFile(filename, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0660)
}

// 写log的go
func (fl *FileLoger) goToLog() {
	defer fl.wg.Done()
	for {
		select {
		case <-fl.stop:
			// 退出前把队列里剩下的日志写完
			for {
				select {
				case cmd := <-fl.writechannel:
					var e error
					if cmd.line != "" {
						e = fl.toWriteLog(cmd.line)
					}
					if cmd.done != nil {
						cmd.done <- e
					}
				default:
					return
				}
			}
		case cmd := <-fl.writechannel:
			var e error
			if cmd.line != "" {
				e = fl.toWriteLog(cmd.line)
			}
			if cmd.done != nil {
				cmd.done <- e
			}
		}
	}
}

// 实际的写日志函数
func (fl *FileLoger) toWriteLog(thelog string) (err error) {
	fl.lock.Lock()
	defer fl.lock.Unlock()

	// 如果文件大了，就新建
	if fl.now >= fl.max {
		if err = fl.newLogFile(); err != nil {
			err = fmt.Errorf("logs: %v", err)
			fl.lasterr = err
			return err
		}
	}

	if _, err = fl.file.WriteString(thelog); err != nil {
		err = fmt.Errorf("logs: %v", err)
		fl.lasterr = err
		return err
	}
	fl.now++
	return nil
}

// 新建一个log文件（调用方需持有写锁）
func (fl *FileLoger) newLogFile() (err error) {
	if fl.file != nil {
		if err = fl.file.Close(); err != nil {
			return fmt.Errorf("logs: %v", err)
		}
	}
	// 文件名里不能出现冒号，否则在Windows上会失败
	rename := fl.filename + "_" + time.Now().Format("2006-01-02_15-04-05")
	// 同一秒内轮转多次时加序号，避免覆盖
	for i := 1; ; i++ {
		if _, serr := os.Stat(rename); os.IsNotExist(serr) {
			break
		}
		rename = fmt.Sprintf("%s_%s_%d", fl.filename, time.Now().Format("2006-01-02_15-04-05"), i)
	}
	if err = os.Rename(fl.filename, rename); err != nil {
		// 改名失败时重新打开原文件，保证后续日志还能写
		if f, oerr := openLogFile(fl.filename); oerr == nil {
			fl.file = f
		}
		return fmt.Errorf("logs: %v", err)
	}
	if fl.file, err = openLogFile(fl.filename); err != nil {
		return fmt.Errorf("logs: %v", err)
	}
	fl.now = 0
	fl.cleanOldFiles()
	return nil
}

// SetKeepFiles 设置保留多少个轮转出来的日志文件，<=0 表示不清理（全部保留）。
// 不清理的话长期运行会把磁盘写满，所以默认保留 FILE_LOGER_KEEP_FILES 个。
func (fl *FileLoger) SetKeepFiles(n int) {
	fl.lock.Lock()
	defer fl.lock.Unlock()
	if n < 0 {
		n = 0
	}
	fl.keep = uint64(n)
}

// cleanOldFiles 删掉超出保留数量的轮转文件（调用方需持有写锁）。
// 只删严格符合 "<日志名>_YYYY-MM-DD_HH-MM-SS[_序号]" 命名、且确实是普通文件的，
// 不会误删同目录下的其他文件。
func (fl *FileLoger) cleanOldFiles() {
	if fl.keep == 0 {
		return
	}
	dir := filepath.Dir(fl.filename)
	prefix := filepath.Base(fl.filename) + "_"
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type oldFile struct {
		path string
		mod  time.Time
	}
	olds := make([]oldFile, 0, len(ents))
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, prefix) == false {
			continue
		}
		if isRotatedName(name[len(prefix):]) == false {
			continue
		}
		info, ierr := ent.Info()
		if ierr != nil {
			continue
		}
		olds = append(olds, oldFile{path: filepath.Join(dir, name), mod: info.ModTime()})
	}
	if uint64(len(olds)) <= fl.keep {
		return
	}
	sort.Slice(olds, func(i, j int) bool { return olds[i].mod.Before(olds[j].mod) })
	for i := 0; i < len(olds)-int(fl.keep); i++ {
		_ = os.Remove(olds[i].path)
	}
}

// isRotatedName 判断后缀是否是轮转时生成的时间戳
func isRotatedName(suffix string) bool {
	// 形如 2006-01-02_15-04-05 或 2006-01-02_15-04-05_2
	const layoutLen = len("2006-01-02_15-04-05")
	if len(suffix) < layoutLen {
		return false
	}
	base := suffix[:layoutLen]
	rest := suffix[layoutLen:]
	for i, r := range base {
		switch i {
		case 4, 7:
			if r != '-' {
				return false
			}
		case 10:
			if r != '_' {
				return false
			}
		case 13, 16:
			if r != '-' {
				return false
			}
		default:
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	if rest == "" {
		return true
	}
	if rest[0] != '_' || len(rest) == 1 {
		return false
	}
	for _, r := range rest[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// 设置每个日志文件最多存储的日志条数，默认是1000
func (fl *FileLoger) SetCountPerFile(max_count uint64) {
	fl.lock.Lock()
	defer fl.lock.Unlock()
	if max_count == 0 {
		max_count = 1
	}
	fl.max = max_count
}

// 追加一条Log（异步写入），按 INFO 级别处理
func (fl *FileLoger) WriteLog(l string) (err error) {
	return fl.WriteLogEntry(NewLogEntry(LOG_LEVEL_INFO, l))
}

// LogEntry 写一条结构化日志（异步写入）
func (fl *FileLoger) WriteLogEntry(e LogEntry) (err error) {
	if atomic.LoadInt32(&fl.closed) == 1 {
		return fmt.Errorf("logs: 日志已经关闭")
	}
	if e.Level < fl.GetLevel() {
		return nil
	}
	line, ferr := e.Line(LogFormat(atomic.LoadInt32(&fl.format)))
	if ferr != nil {
		// 格式化失败也不能丢日志，退回纯文本
		line = e.Text()
	}
	line += "\n"
	select {
	case fl.writechannel <- fileLogCmd{line: line}:
		return nil
	case <-fl.stop:
		return fmt.Errorf("logs: 日志已经关闭")
	}
}

// SetLevel 设置最低输出级别，低于它的日志直接丢弃
func (fl *FileLoger) SetLevel(l LogLevel) {
	atomic.StoreInt32(&fl.level, int32(l))
}

// GetLevel 查看最低输出级别
func (fl *FileLoger) GetLevel() LogLevel {
	return LogLevel(atomic.LoadInt32(&fl.level))
}

// SetFormat 设置输出格式（文本或一行一个JSON）
func (fl *FileLoger) SetFormat(f LogFormat) {
	atomic.StoreInt32(&fl.format, int32(f))
}

// Flush 等待队列里的日志全部落盘
func (fl *FileLoger) Flush() (err error) {
	if atomic.LoadInt32(&fl.closed) == 1 {
		return fmt.Errorf("logs: 日志已经关闭")
	}
	done := make(chan error, 1)
	select {
	case fl.writechannel <- fileLogCmd{done: done}: // 空 line + done 即"前面的都写完了"的栅栏
	case <-fl.stop:
		return fmt.Errorf("logs: 日志已经关闭")
	}
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		err = fmt.Errorf("logs: 等待写入超时")
	}
	return
}

// LastError 返回最近一次写日志失败的错误，写成功时会被清空
func (fl *FileLoger) LastError() error {
	fl.lock.RLock()
	defer fl.lock.RUnlock()
	return fl.lasterr
}

// ReadLogs 读取当前日志文件的所有log
func (fl *FileLoger) ReadLogs() (logs []string, err error) {
	fl.lock.RLock()
	defer fl.lock.RUnlock()

	logs = make([]string, 0)
	data, err := os.ReadFile(fl.filename)
	if err != nil {
		return nil, fmt.Errorf("logs: %v", err)
	}
	for _, one := range strings.Split(string(data), "\n") {
		if one == "" {
			continue
		}
		logs = append(logs, one)
	}
	return logs, nil
}

// ReadLast 读最后一条log
func (fl *FileLoger) ReadLast() (l string, err error) {
	logs, err := fl.ReadLogs()
	if err != nil {
		return "", err
	}
	if len(logs) == 0 {
		return "", nil
	}
	return logs[len(logs)-1], nil
}

// Close 关闭日志，退出前会把队列里的日志写完
func (fl *FileLoger) Close() {
	fl.closeonce.Do(func() {
		atomic.StoreInt32(&fl.closed, 1)
		close(fl.stop)
		fl.wg.Wait()
		fl.lock.Lock()
		defer fl.lock.Unlock()
		if fl.file != nil {
			fl.file.Close()
			fl.file = nil
		}
	})
}
