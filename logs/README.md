# Package logs

一套简单的运行日志和错误日志的记录和处理，两个实现，接口一致：

- `FileLoger`：追加写文件，按条数轮转、保留若干份、可切文本/JSON 格式、可按级别过滤。
- `RunLoger`：内存环形日志，只保留最近 N 条，重启即失，适合放"最近 100 条"给管理页面看。

两者都满足 `logs.Logser`，`FileLoger` / `RunLoger` 还额外实现 `logs.StructuredLogser`（带级别和字段的写入）。

## 基本用法

```go
fl, err := logs.NewFileLoger("/var/log/app.log")
if err != nil {
	log.Fatal(err)
}
defer fl.Close()

fl.WriteLog("服务启动")   // 裸写一行，不受级别过滤影响
```

`FileLoger` 按条数轮转（`SetCountPerFile`，默认 1000 条），默认保留最近 32 个轮转文件
（`SetKeepFiles(n)`，`n<=0` 表示不清理）。清理只针对严格符合 `<日志名>_YYYY-MM-DD_HH-MM-SS[_序号]`
命名的文件，同目录下的其他文件不会被删。`Flush()` 只是等队列写完，不会多写空行，也不占日志条数。

`RunLoger` 用 `logs.NewRunLoger(100)` 创建，写满之后最旧的被挤掉；它没有 `Flush`，
写完立刻能 `ReadLogs()` / `ReadLast()` 读到。

## 级别与结构化字段

`FileLoger` 和 `RunLoger` 都实现了 `logs.StructuredLogser`：

```go
fl.SetLevel(logs.LOG_LEVEL_INFO)          // 低于 INFO 的直接丢弃
fl.SetFormat(logs.LOG_FORMAT_JSON)        // 一行一个 JSON，方便采集

fl.WriteLogEntry(logs.NewLogEntry(logs.LOG_LEVEL_ERROR, "连接失败").
	WithField("db", "main").
	WithField("err", err))
```

文本格式：

```
2026-12-17 10:00:00.123 [ERROR] 连接失败 db=main err="dial tcp: timeout"
```

JSON 格式：

```json
{"time":"2026-12-17T10:00:00.123+08:00","level":"error","msg":"连接失败","fields":{"db":"main","err":"..."}}
```

只想给任意 `Logser` 写一条结构化日志，用包级函数，不支持级别的实现会自动退化成纯文本：

```go
logs.WriteLogEntry(anyLogser, logs.LOG_LEVEL_WARN, "磁盘快满了", map[string]interface{}{"percent": 91})
```

级别可以从配置读：`logs.ParseLogLevel("warn")`，大小写不敏感，认 `debug/trace`、`info/notice`、
`warn/warning`、`error/err`、`fatal/panic/critical`，空串当 `INFO`，认不出来返回错误并回落到 `INFO`。

## 需要注意

- 日志器内部有锁，多个 goroutine 同时写是安全的；`Close` 之后不要再写。
- `WriteLog` 是裸写，不受 `SetLevel` 影响；要级别过滤就用 `WriteLogEntry`。
- 日志内容里的换行会被转义，避免伪造日志行（log injection）。
- 两个日志器的 `ReadLogs()` 返回按行拆好的切片，`ReadLast()` 返回最后一行，管理页面直接用。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewFileLoger` | 写文件、ReadLogs / ReadLast 读回来 |
| `ExampleFileLoger_SetLevel` | 低于级别的条目被丢弃 |
| `ExampleFileLoger_SetFormat` | 文本 key=value 与单行 JSON 的差别 |
| `ExampleWriteLogEntry` | 带 fields 的结构化写入，nil 日志器安全 |
| `ExampleNewRunLoger` | 环形日志挤掉最旧的一条 |
| `ExampleParseLogLevel` | 字符串别名解析与非法值处理 |

```bash
go test -run Example -v ./logs
```