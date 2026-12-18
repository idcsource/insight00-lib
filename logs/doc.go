// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ]
// Stephen Fire Meditation Qin [ 火志溟 ] -> stephenfmqin@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package logs 提供两种日志器，一个写文件、一个放内存，接口一致可以互换。
//
//   - FileLoger：追加写文件，支持按大小切分、保留份数、级别过滤、文本/JSON 两种格式。
//   - RunLoger：只保留最近 N 条在内存里，进程重启就没了，适合给管理页面看。
//
// 两者都实现 Logser（WriteLog / ReadLogs / ReadLast / Close 等），
// 所以 server_template 之类的地方只依赖接口，换实现不用改业务代码。
//
// # 基本用法
//
//	fl, err := logs.NewFileLoger("/var/log/myapp/app.log")
//	if err != nil {
//		log.Fatal(err)
//	}
//	defer fl.Close()
//
//	fl.SetLevel(logs.LOG_LEVEL_INFO)      // 低于 INFO 的丢弃
//	fl.SetFormat(logs.LOG_FORMAT_JSON)    // 文本 key=value 或单行 JSON
//
//	fl.WriteLog("普通一行日志")                                  // 不带级别，总是写
//	fl.WriteLogEntry(logs.NewLogEntry(logs.LOG_LEVEL_ERROR, "查询失败").
//		WithField("user", 7).WithField("cost_ms", 12))
//
//	// 结构化写法（带 fields 的便捷函数）
//	logs.WriteLogEntry(fl, logs.LOG_LEVEL_WARN, "磁盘快满了",
//		map[string]interface{}{"free_mb": 120})
//
// # 读取
//
//	all, err := fl.ReadLogs()   // 当前文件全文，按行拆好
//	last, err := fl.ReadLast()  // 最后一行
//
// # 需要留意的地方
//
//   - 日志器内部有锁，可以被多个 goroutine 同时写；但 Close 之后不能再写。
//   - RunLoger 没有 Flush，写进去立刻就能读到；FileLoger 有缓冲，关键日志可调 Flush。
//   - 级别过滤只作用于 WriteLogEntry；WriteLog 是裸写，不受级别影响。
//   - 日志内容里的换行会被转义，避免伪造日志行（log injection）。
//   - ParseLogLevel 大小写不敏感，除标准五级外还认 trace/notice/warning/err/panic/critical 这些别名；
//     空字符串当 INFO，认不出来时返回错误并回落到 INFO。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package logs
