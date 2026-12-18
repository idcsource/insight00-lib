# Package webs

一个 Web 服务器的实现。基于标准库 `net/http`，提供路由树、节点化执行、静态文件、表单字段校验、视图聚合。

**需要 Go 1.24 及以上**：静态文件与文件上传落盘用了 `os.Root`，符号链接也跳不出指定根目录。

## 更新注意

2025年4月25日更新：因为本项目实现了 YAML 风格的配置包 `yconf`，`webs` 的配置改成了 `Configer` 接口，同时支持 `jconf`（JSON）和 `yconf`（YAML）。文档中所有提到 `jconf` 的地方，换成 `yconf` 同样成立。少数 `jconf`/`yconf` 独有的方法不在接口里（如 `OutputJson`、`OutputYaml`、`Has`、`GetNode`）。

## 准备工作

需要准备一个配置和一个日志（配置见 `jconf` / `yconf`，日志见 `logs`）。日志传 `nil` 也可以，内部会建一个缓冲区 100 行的运行时日志。

配置中**必须**有的项：

| 配置项 | 类型 | 说明 |
| --- | --- | --- |
| `port` | 字符串 | 监听端口，如 `"8080"`；不含冒号会自动补成 `:8080` |
| `https` | 布尔 | 是否启用 HTTPS |
| `sslcert` / `sslkey` | 字符串 | 启用 HTTPS 时必填，证书与私钥文件路径 |

可选项：

| 配置项 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `static` | 字符串 | 程序所在目录 | 静态资源总根目录，建议写绝对路径 |
| `max_routine` | 整数 | CPU 数 × 10 | 最大并发数 |
| `visitlog` | 布尔 | 开启 | 是否记录访问日志 |
| `trust_proxy` | 布尔 | **关闭** | 是否采信 `X-Forwarded-For` / `X-Real-IP`。只有确实在可信反向代理后面才开 |
| `max_body` | 整数 | 不限制 | 请求体上限，单位 MB（上限 10240）。超出后读 `Body` 返回 `*http.MaxBytesError` |
| `xff_mode` | 字符串 | `right` | `X-Forwarded-For` 取哪一端：`right` 取最右（紧邻代理追加的那一跳），`left` 取最左（兼容老行为） |
| `visitlog_chain` | 布尔 | 关闭 | 访问日志末尾是否追加 `chain=a>b>c` 形式的完整来源链路 |

> `trust_proxy` 默认关闭是有意的：旧实现无条件采信 `X-Forward-For`（拼写也是错的），任何人都能伪造访问者 IP。现在只有显式开启才读这些头，`X-Real-IP` 优先，其次取 `X-Forwarded-For` **最右侧**那一跳（最左侧是客户端自己写的，可以随便伪造）。

> `trust_proxy` 开启后，客户端地址的取值顺序是：`X-Real-IP` → `X-Forwarded-For`（按 `xff_mode` 取一端）→ TCP 对端。
> 需要"谁经过哪些代理"这种完整信息时，别自己去解析头，直接用 `GetClientIpChain(r)` 或 `Runtime.IpChain`：
>
> ```go
> // 在 Floor 里
> fmt.Println(f.Rt.RemoteIp)   // 按规则选出的客户端地址
> fmt.Println(f.Rt.IpChain)    // []string{"1.1.1.1","2.2.2.2","10.1.2.3"}，最后一项是直连对端
> ```
>
> `IpChain` 只在 `trust_proxy` 开启时包含代理头里的内容，否则只有对端地址；连续重复的地址会合并。
> 想让访问日志也带上整条链路，配 `visitlog_chain: true`。

> `max_body` 建议在有上传接口时配一个值。不配的话 `ParseMultipartForm(32MB)` 只限制内存部分，超出的大文件会落到临时目录，磁盘会被写满。

访问日志（`visitlog` 开启时）在请求结束时统一记录，状态码取自实际写出的响应，而不是处理前猜的 `200`；`Host`、`URL`、`User-Agent` 这些请求方可控的字段会先转义换行/制表符并截断到 512 字节，避免用 `%0A` 往日志里插假行。

## 创建实例

```go
one_web := webs.NewWeb(conf, log)
```

`config` 不能为 `nil`（会 panic），`log` 可以为 `nil`。此时还不能启动，需要先初始化路由。

## 后续配置

**必须**：

```go
noderoot := one_web.InitRouter(floor, config)
```

`floor` 是符合 `FloorInterface` 的实例，作为根节点；`config` 是这个节点的配置。返回的 `noderoot` 用来继续挂子节点。

**可选**：

| 方法 | 用途 |
| --- | --- |
| `RegDB(*sql.DB)` | 注册主数据库，节点里用 `f.B.DB`。也可以用 `db` 包拿到的 `*sql.DB` |
| `RegMultiDB(name, *sql.DB)` | 注册多个数据库，节点里用 `f.B.MultiDB[name]` |
| `RegExt(name, interface{})` | 注册任意扩展（连接池、缓存、第三方客户端），`GetExt(name)` 取回 |
| `RegExecPoint(name, ExecPointer)` | 注册执行点，任何地方 `ExecPoint(name)` 调用，只返回错误 |
| `ViewPolymer(name, ViewPolymerExecer)` | 注册视图聚合器 |
| `SetNotFound(FloorInterface)` | 替换默认 404 处理，传 `nil` 恢复默认 |

## 启动与退出

```go
if err := one_web.Start(); err != nil {   // 端口占用、证书错误会直接返回，不会"假启动"
    log.Fatal(err)
}
defer one_web.Close()                     // 最多等 5 秒让处理中的请求结束

fmt.Println("listen on", one_web.Addr())  // 实际监听地址
```

| 方法 | 说明 |
| --- | --- |
| `Start()` | 先 `net.Listen` 再起服务，监听失败会把错误返回给调用方 |
| `Addr()` | 实际监听地址（`Start` 之后可用，端口传 `0` 时可用来拿系统分配的端口） |
| `Shutdown(ctx)` | 优雅退出，不再接受新连接，等处理中的请求结束 |
| `Close()` | `Shutdown` 加 5 秒超时，适合 `defer` |

`Start` 重复调用会返回错误。服务端已设置 `ReadHeaderTimeout`、`IdleTimeout`、`MaxHeaderBytes`，避免慢速攻击把连接占死。

## 配置路由

`InitRouter()` 返回根节点后，通过增加门节点、普通节点、空节点逐级构建，或在末尾挂静态文件节点。

**不存在默认首页**，`http://domain/index` 这类地址不会自动生效，除非你显式注册。想让 `/` 跳到某个页面，把 `MoveToFloor` 配成根节点：

```go
noderoot := one_web.InitRouter(&webs.MoveToFloor{Url: "/Index"}, config)
noderoot.AddNode("默认的首页", "Index", floor, config)
```

### 普通节点

```go
noderoot.AddNode(name, mark, floor, config)
```

`mark` 是相对路径。根节点下 `mark="NewsList"` → `http://domain/NewsList`；再在其返回的节点树上加 `mark="SoftIntroduce"` → `http://domain/NewsList/SoftIntroduce`。

### 门节点

```go
noderoot.AddDoor(name, mark, floordoor, config)
```

门节点记录一组平级的执行实例：

```go
type ProductsDoor struct{}

func (f *ProductsDoor) FloorList() (list webs.FloorDoor) {
    list = make(map[string]webs.FloorInterface)
    list["Index"] = &IndexNode{}
    list["List"] = &ListNode{}
    list["Detail"] = &DetailNode{}
    return
}
```

注册后访问路径为 `/Products/Index`、`/Products/List`、`/Products/Detail`。**门节点没有默认项**，`/Products` 直接访问是 404。门节点下面还可以继续挂子节点，但 `mark` 不要和门里的名字重名。

### 空节点

```go
noderoot.AddEmpty(name, mark)
```

只是个路径占位，直接访问 404，必须在它下面挂普通节点/门节点/静态文件节点。

### 静态文件节点

```go
noderoot.AddStatic(mark, path, candir)
```

`path` 是相对于配置里 `static` 的路径。例如 `static` 为 `/home/web/static/`，其下有 `abc`、`bcd` 两个目录：

```go
noderoot.AddStatic("abc", "st1", true)   // /st1/xxx
noderoot.AddStatic("bcd", "st2", false)  // /st2/xxx
```

**`candir` 的语义（已变更）**：

- `false`：请求到目录直接 404。
- `true`：请求到目录时**只尝试返回该目录下的 `index.html`**，没有就 404。**不再输出目录列表**——旧实现会把目录里的文件名列给访问者，等于免费泄露结构。

路径处理用 `os.OpenRoot` + `http.ServeContent`，`../` 和符号链接都无法跳出静态根目录（有专门的测试用例覆盖）。

### GET 风格

URL 用 `http://domain/Page1/Page2/:key1=value1/:key2=value2/` 的形式带参数，通过 `f.Rt.UrlRequest` 取用。

## POST 与字段校验

可以直接用 `f.R`（`*http.Request`）自己 `ParseForm()` / `ParseMultipartForm()`，再用 `base.InputProcessor` 校验。

更省事的是用本包的表单字段工具 `FormData`。它在 `base.InputProcessor` 之上加了三件事：**从配置读字段定义**、**按类型分发到对应的校验方法**、**从表单/文件里取值**。

### 字段定义

字段的静态定义（`StaticFields`）在代码里写好，节点配置只声明"用不用、什么类型、显示名、说明、范围"：

```go
sfc := webs.StaticFields{
    "title":  {Name: "title", DisName: "标题"},
    "price":  {Name: "price"},
    "cover":  {Name: "cover", Accept: []string{".jpg", ".png"}, MaxSize: 2 << 20},
}
```

节点配置里每个字段一行，**逗号分隔 6 项**：

```
"true, text, 标题, 请填写标题, 0, 100"
```

| 位置 | 含义 | 说明 |
| --- | --- | --- |
| 0 | 是否启用 | `true` / `1` / `yes` / `on` 为启用 |
| 1 | 类型 | 见下表，留空则用静态定义里的类型 |
| 2 | 显示名 | 用于错误提示 |
| 3 | 说明信息 | 提示文案 |
| 4 | 最小值 | 长度或数值，整数 |
| 5 | 最大值 | 长度或数值，整数；**`0` 表示不限制** |

（旧文档里写的 `"ture, 类型, ..."` 是 5 项且拼错了，现在的解析按上表 6 项；`ture` 这种拼写不再被当成启用。）

### 支持的 22 种类型

| 类型名 | 别名 | 校验方法 | `OneFormData` 里有效的字段 |
| --- | --- | --- | --- |
| `text` | `test` | `Text` | `String` |
| `textarea` | `testara` | `Text` | `String`（保留换行） |
| `markdown` | | `EditorIn` | `String` |
| `editor` | | `EditorIn` | `String`（`EditorHTML()` 还原） |
| `mark` | | `Mark` | `String`（`A-Za-z0-9_-`） |
| `path` | | `Text` | `String` |
| `link` | | `Url` | `String`（协议白名单） |
| `email` | | `Email` | `String` |
| `regular` | `regex` / `regexp` | `Regular` | `String`（正则来自 `FieldConfig.Regular`） |
| `json` | | `json.Valid` | `String`（原样保留，不转义） |
| `int` | | `Int` | `Int` |
| `float` | | `Float` | `Float` |
| `money` | | 内置 | `Float`（元）、`Int`（分）、`String`（两位小数） |
| `time` | | 内置 | `Int`（当天秒数）、`String`（`15:04:05`） |
| `date` | | 内置 | `Int`（当天 0 点的 unix）、`String`（`2006-01-02`） |
| `bool` | `checkbox` / `switch` | 内置 | `Bool` |
| `password` | | `Password` | `String`（40 位十六进制 sha1） |
| `passwordt` | `password2` / `password_2` | `PasswordTwo` | `String` |
| `enum` | `enums` / `emun` | `Enum` | `String`（取值在 `EnumString`） |
| `enumi` | | `Int` + 范围 | `Int`（取值在 `EnumInt`） |
| `enumf` | | `Float` + 范围 | `Float`（取值在 `EnumFloat`） |
| `file` | | 内置 | `File`（`*multipart.FileHeader`） |

补充说明：

- `regular` 类型如果在静态定义里没写 `Regular`，`NewFormData` 会直接报错，不会静默放过。
- `json` 只校验合法性，内容**不做 HTML 转义**——JSON 转义了就没法用了。
- `money` 不接受负数，小数超过两位会四舍五入到分。
- `time` 接受 `09:30`、`09:30:05` 和 0–86399 的纯秒数；`date` 接受 `2026-12-17`、`2026/12/17`、RFC3339 和 unix 时间戳。
- `passwordt` 需要提交两个同名值（两遍输入），只提交一个会被判错，不会越界。
- 类型名写错会返回"未知字段类型"错误，不会退化成 `text`。

### 取值的四种方式

```go
fd, err := webs.NewFormData(config, sfc, f.R, 0)  // 最后一个是内存上限(MB)，0 = 32MB
if err != nil { ... }

// 1. 单个字段
title, check := fd.Get("title", false)
if check != webs.CHECK_STATUS_OK {
    // title.Err 是 InputProcessor 的错误码，可以翻译成中文
}

// 2. 同名多值（多选框、多文件）
tags, check := fd.GetAll("tag", true)

// 3. 一次取一批，任一不合格即整体失败
data, check := fd.Fields(map[string]bool{"title": false, "price": true})

// 4. 一次校验，拿到"字段名 → 中文错误"的 map，适合回显到模板
errs := fd.CheckAll(map[string]bool{"title": false, "price": true})
```

`CheckStatus` 的含义：

| 状态 | 含义 |
| --- | --- |
| `CHECK_STATUS_OK` | 通过（字段标注为不使用时也返回这个） |
| `CHECK_STATUS_NULL` | 允许为空且确实为空 |
| `CHECK_STATUS_NO` | 不允许为空但为空 |
| `CHECK_STATUS_ERROR` / `ERROR2` / `ERROR3` | 格式、范围、长度不符合要求；字段名或类型未定义时也返回 `ERROR` |

### 输出

`OneFormData` 提供几个输出助手，避免自己在模板里拼转义：

```go
{{ .Title.HTML }}          {{/* 转义 + 换行转 <br> */}}
{{ .Body.Multiline true }} {{/* 换行转 <p> */}}
{{ .Content.EditorHTML }}  {{/* 编辑器内容还原成可再编辑形态 */}}
{{ .Cover.FileName }}      {{/* 原始文件名（已清理路径） */}}
```

### 文件上传

```go
fh, check := fd.GetFile("cover")             // *multipart.FileHeader
path, err := fd.SaveFile("cover", "./upload", "", false)
```

`SaveFile` 的行为：

- 文件名会经过 `safeFileName` 清理（去掉目录、控制字符、`.` / `..`）。
- 落盘用 `os.OpenRoot` + `root.OpenFile`，**文件名再奇怪也写不出目标目录**。
- `overwrite=false`（推荐）时用 `O_EXCL`，同名文件直接报错而不是覆盖。
- `name` 传空则用原始文件名。

大小与扩展名在 `GetFile` 阶段就校验：`MaxSize` 未设时默认 16MB，`Accept` 为空表示不限制扩展名。

### 两个开关

```go
fd.SetEscape(false)     // 接口/入库场景关掉转义，改在输出环节做
fd.SetRuneCount(true)   // 长度按字符算，中文场景建议开
```

`NewFormData` 里如果 `request` 或 `config` 为 `nil` 会返回错误（旧实现会 panic）。表单只解析一次，重复调用 `NewFormData` 不会覆盖已解析的内容。

## 运行时数据

节点里通过 `f` 的内嵌 `Floor` 拿到：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `W` | `http.ResponseWriter` | 输出 |
| `R` | `*http.Request` | 请求 |
| `Rt` | `Runtime` | 运行时数据（值类型，见下表） |
| `B` | `*Web` | Web 实例本身 |

`Runtime` 的主要字段：

| 字段 | 说明 |
| --- | --- |
| `AllRoutePath` | 完整路径（除域名） |
| `NowRoutePath []string` | 层级路由之后剩余的部分 |
| `RealNode` | 当前节点的 `mark`，如 `/node1/node2` |
| `WebConfig` | `Configer`，站点总配置 |
| `MyConfig` | `Configer`，当前节点的配置 |
| `UrlRequest map[string]string` | `:id=1/:type=notype` 整理后的参数 |
| `Log` | 日志实例 |

## 视图聚合

用于页面中重复出现的部件（页头、页脚、侧栏）。

路由找到普通节点后，先问 `FloorInterface.ViewPolymer()`：

- 返回 `POLYMER_NO`：正常执行 `ExecHTTP()`。
- 返回其它值：**不再调用 `ExecHTTP`**，改为执行 `ViewStream()`，把数据流和要求使用的聚合器名交给聚合器；聚合器还可以要求交给下一个聚合器继续处理。

聚合器只负责"接数据流、返回数据流"，具体格式由你自己定义，框架不规定。

## 如何写节点

```go
type OneNode struct {
    webs.Floor
}

func (f *OneNode) ExecHTTP() {
    fmt.Fprint(f.W, "这是一个测试")
}

noderoot.AddNode("一个普通节点", "One", &OneNode{}, config)
```

`Floor.InitHTTP` 会自动初始化 `W`、`R`、`Rt`、`B` 四个字段，不需要自己赋值。404 节点也这样写，然后 `SetNotFound()` 注册。

### 控制器实例与并发

注册到节点上的控制器是一个**模板**。框架在每次请求进入时会把它的值复制一份，`InitHTTP` 写在副本上，
所以两个并发请求不会互相覆盖 `W` / `R` / `Rt`。

这条很重要：在修复之前，节点上的控制器是全局单例，`InitHTTP` 直接把当前请求的 `ResponseWriter` 写到
实例字段上。单线程访问看不出来，一旦并发（浏览器并发、压测、多个客户端），后一个请求会把前一个的
`W` 覆盖掉，现象是「A 的响应发到了 B 的连接上 / 某个响应变成空的」。现在每个请求各用各的副本。

写控制器时遵守两条就不会踩坑：

- **请求级状态放副本上**（用 `f.XXX` 定义字段都可以），每个请求独立；
- **进程级共享状态**（缓存、连接池、计数器）通过指针字段引用，自己加锁；副本是浅拷贝，指针仍然共享。

```go
type CounterFloor struct {
    webs.Floor
    total *int64 // 指向共享状态，多个副本共用，需要自己保证并发安全
}

func (f *CounterFloor) ExecHTTP() {
    n := atomic.AddInt64(f.total, 1)
    fmt.Fprintf(f.W, "第 %d 次", n)
}
```


## 节点复用

不同路径功能类似时（比如不同类型的新闻列表），用同一份节点代码，靠节点的 `config` 区分行为即可——每个请求都会拿到属于自己的 `Rt.MyConfig`。

注意：`StaticFields` 是 unit 级别的共享数据，`webs` 内部会在每个请求复制一份再叠加节点配置，不会并发写同一份定义。

## 自动跳转节点

```go
route_tree.AddNode("自动跳转", "jump", &webs.MoveToFloor{Url: "/Admin/login"}, nil)
```

执行到该节点时直接给浏览器发 303。多数情况下用不到，主要是给"根路径跳到登录页"这类需求准备的。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewWeb` | 最小站点：根节点 + 子节点，`port:"0"` 让系统分配端口 |
| `ExampleNodeTree_AddStatic` | 挂静态目录，`/static/../etc/passwd` 被挡成 404 |
| `ExampleWeb_GetClientIpChain` | trust_proxy + xff_mode 下 RemoteIp 与完整链路 |

```bash
go test -run Example -v ./webs
```
