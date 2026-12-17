# Insight 0+0

CoderG the 2016 project, Insight 0+0 [ 洞悉 0+0 ] restart in 2022

这是一个多 module 的 Go 仓库，每个子目录是一个独立 module：

| module | 作用 |
| --- | --- |
| `base` | 通用辅助函数：路径、随机、字符串/表单输入校验、命令行切分、AES-GCM 加解密 |
| `iendecode` | 结构体/切片/map 与字节流互转（gob、JSON、定长二进制） |
| `jconf` | JSON 配置读写，支持按 `a>b>c` 路径取值/设值 |
| `yconf` | YAML 配置读写，内部转成 JSON 后复用 `jconf` |
| `logs` | 文件日志与内存环形日志 |
| `nst` | 自定义 TCP 协议（短连接/长连接/多路复用 + TLS）的服务端与客户端 |
| `webs` | 基于节点树的 HTTP 服务框架（路由、门、静态文件、模板聚合、表单校验） |
| `db` | 数据库访问薄封装（连接池、超时、结构体扫描、事务、重试） |

## 构建与测试

要求 **Go 1.24 及以上**（`webs` 里用了 `os.Root` 做目录逃逸防护）。仓库根目录带 `go.work`，本地开发直接在其中任意目录执行即可：

```bash
go build ./...
```

`go.work` 覆盖本仓库的八个 module（`base`、`db`、`iendecode`、`jconf`、`logs`、`nst`、`webs`、`yconf`）。要构建或测试某个包请进入该目录，根目录执行 `go build ./...` 不会展开子 module：

```bash
cd webs && go build ./... && go test ./...
```

各 module 的 `go.mod` 里都写了 `replace github.com/idcsource/insight00-lib/xxx => ../xxx`，
因此不用 `go.work`（例如单独 `go get` 某个子包）也能在本地正确解析依赖：

```bash
cd webs && GOWORK=off go build ./...
```

`github.com/idcsource/insight00-lib/*` 这些 import 指向的就是本仓库内的目录，不需要联网拉取。
