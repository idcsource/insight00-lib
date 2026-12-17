# Package logs
一套简单的运行日志和错误日志的记录和处理。

## 基本用法

```go
fl, err := logs.NewFileLoger("/var/log/app.log")
defer fl.Close()

fl.WriteLog("服务启动")   // 等价于 INFO 级别
```

`RunLoger` 是内存里的环形日志，适合放"最近 100 条错误"给管理页面看。

`FileLoger` 按条数轮转（`SetCountPerFile`，默认 1000 条），默认保留最近 32 个轮转文件
（`SetKeepFiles(n)`，`n<=0` 表示不清理）。清理只针对严格符合 `<日志名>_YYYY-MM-DD_HH-MM-SS[_序号]`
命名的文件，同目录下的其他文件不会被删。`Flush()` 只是等队列写完，不会多写空行，也不占日志条数。

## 级别与结构化字段

`FileLoger` 和 `RunLoger` 都实现了 `logs.StructuredLogser`：

```go
fl.SetLevel(logs.LEVEL_INFO)          // 低于 INFO 的直接丢弃
fl.SetFormat(logs.FORMAT_JSON)        // 一行一个 JSON，方便采集

fl.LogEntry(logs.NewEntry(logs.LEVEL_ERROR, "连接失败").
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

`Write` 可以直接用在只实现了老 `Logser` 接口的日志实现上，会自动退化成纯文本：

```go
logs.Write(anyLogser, logs.LEVEL_WARN, "磁盘快满了", map[string]interface{}{"percent": 91})
```

`Level` 可以从配置读：`logs.ParseLevel("warn")`。
