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

## 文档与示例

每个 module 目录下都有一份 `README.md`，写清了该包的定位、API 速查、常见坑，以及
`example_test.go` 里每个可运行示例演示的东西。示例带 `// Output:` 注释，`go test` 会逐字比对输出，
所以它们既是文档也是回归测试：

```bash
cd base && go test -run Example -v      # 只看示例
cd base && go test -race -count=1 ./... # 全部用例
```

| module | 示例数量 | 覆盖内容 |
| --- | --- | --- |
| `base` | 10 | 输入校验、路径、命令行切分、随机与散列、AES-GCM |
| `iendecode` | 6 | 定长转换、切片/map 带类型名转换、gob、JSON |
| `jconf` | 6 | 读写节点、枚举、子树、整树映射结构体 |
| `yconf` | 4 | 同 jconf，外加 YAML 输出 |
| `logs` | 6 | 文件日志、级别、格式、结构化字段、环形日志 |
| `nst` | 4 | 短连接、长连接、结构体收发、多路复用 |
| `webs` | 3 | 最小站点、静态目录、客户端 IP 与来源链路 |
| `db` | 8 | 建池、查询、扫描、事务、重试、健康检查 |

## 在你自己的项目里引用

这些 import 路径就是本仓库内的目录，不需要联网：

```go
import (
	"github.com/idcsource/insight00-lib/base"
	"github.com/idcsource/insight00-lib/webs"
)
```

工程目录通常长这样（`insight00-lib` 与业务工程 `insight00` 同级）：

```
Insight00/
├── insight00/           业务工程
│   ├── src/little_web/  源码
│   ├── build_xxx.sh     构建脚本
│   └── bin/             产物
└── insight00-lib/       本库
```

业务工程的 `go.mod` 里用 `replace` 指过去即可，主版本号不影响：

```go
require github.com/idcsource/insight00-lib/webs v0.0.0

replace (
	github.com/idcsource/insight00-lib/base      => ../../insight00-lib/base
	github.com/idcsource/insight00-lib/iendecode => ../../insight00-lib/iendecode
	github.com/idcsource/insight00-lib/jconf     => ../../insight00-lib/jconf
	github.com/idcsource/insight00-lib/logs      => ../../insight00-lib/logs
	github.com/idcsource/insight00-lib/nst       => ../../insight00-lib/nst
	github.com/idcsource/insight00-lib/webs      => ../../insight00-lib/webs
)
```

只 `require` 你实际用到的包；没用到的不用写。

