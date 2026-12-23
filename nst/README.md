# Package nst
一个TCP的服务和客户端实现，包含发送和接收数据的一系列方法。

## 如何使用

### 服务端的使用

准备一个 logs 包的 Logser，作为服务端运行时可以发送错误日志的地方（可以传 nil）。

准备一个符合 `nst.ConnExecer` 接口的执行器，这个执行器将接收 `*nst.ConnExec` 所传来的客户端数据。

使用 `nst.NewServer()` 或 `nst.NewServerAddr()` 建立服务器，返回 `*Server`。需要 TLS 时用 `*Server.ToTLS(pem, key)` 或 `SetTLSConfig()`。最后用 `*Server.Start()` 打开监听。

可使用 `ConnExec.GetData()` 接收数据，`ConnExec.SendData()` 发送数据，直到服务端或客户端使用了 `ConnExec.SendClose()`。

最终使用 `*Server.Close()` 关闭服务器（会关闭监听、断开在途连接并等待处理协程退出）。

### 客户端的使用

使用 `NewClient()` 或 `NewClientL()` 创建一个客户端，都是 `*Client`。
`OpenConnect()` 取一条连接（`*CConnect`），`SendAndReturn()` 收发改完就还回去。
短连接的 `Close()` 会真正断开，长连接的 `Close()` 只是把连接还给池子，`Client.Close()` 才会真正断开。

## 多路复用（mux）

老协议是一问一答：一条连接同一时刻只能跑一个请求，并发只能靠连接池摊开。
mux 模式在帧头加了 `msgID`，一条 TCP 连接上可以同时挂多个请求，响应按 `msgID` 派发回各自的调用方。

帧格式（两个方向一致）：

```
msgID   uint32  请求编号，由客户端分配，同一连接内唯一
status  uint8   按位解释：bit0=1 出错（payload 是错误文本），bit1=1 表示后面还有帧
length  uint64  payload 长度
payload []byte
```

握手分两个版本：

| 连接类型 | 含义 |
| --- | --- |
| `SEND_STAT_CONN_MUX` | 老版（v1），一个请求只能回一帧 |
| `SEND_STAT_CONN_MUX2` | 新版（v2），一个请求可以分多次回，多出来的帧带 bit1 |

客户端先按 v2 握手，服务端不认识会回 `SEND_STAT_NOT_OK`，客户端自动退回 v1；
所以新版客户端连老服务端、老客户端连新服务端都能跑，不用两边同时升级。

### 用法一：只开开关，业务代码一份（推荐）

服务端照旧实现 `ConnExecer`，客户端照旧 `SendStruct`/`GetStruct`，两边各开一个开关就切过去了：

```go
// 服务端：只多这一行
server.SetMux(true)   // 自动把上面的 ConnExecer 适配成 mux 处理器

// 客户端：只多这一行
client.SetMux(true)   // 之后 OpenConnect 拿到的还是 CConnect，方法一点没变
```

`SetMux` 默认都是关的，关着的时候行为和以前完全一致（老客户端、老服务端互不影响）。
两端要一起开：客户端开了 mux 而服务端没开，`OpenConnect` 会返回带 `ErrConnectNotOK` 的错误。

适配是这么做的：每个 mux 请求造一个只装着一包请求的"假连接"（`ConnExec`），
业务处理器的 `GetData`/`GetStruct`/`SendData`/`SendStruct` 照常调用，第一次 `GetData` 拿到请求，
第二次开始返回 `io.EOF`（所以带 `for` 循环的老处理器也能正常退出）。
对端地址通过 ctx 传进去，处理器里的 `RemoteAddr()` 仍然有效。

这种写法下，处理器每调一次 `SendData` 就立刻发一帧出去（真流式，不用自己攒）。
客户端那边对应的是"一次 `GetData` 取一帧"，一轮读完之后下一次 `GetData` 才换到下一个请求。

还剩两条限制，用之前得知道：

- **连接级共享状态不成立**。老模型一条连接上的多次 `NSTexec` 是串行、状态连续的（比如连上先认证）；
  mux 下同一连接的多个请求是并发、各拿一个假连接，认证状态带不过去。
  需要这种语义就把 `SetMuxMaxConcurrent(1)` 打开（同一条连接回到串行），或者别开 mux。
- **对端是老客户端时只能回一帧**。老客户端走 v1 握手，`out.Stream()` 为 false，
  处理器回第二包会报"老连接只能回一包"。要真流式，客户端也得是新版（`MuxClient.Stream()` 为 true）。

`max_count` 在 mux 模式下的含义不变，还是"最多存在几条 TCP"：设 1 就是所有请求共用一条，
设大一点可以让几个大包并行、避免互相堵。

### 用法二：自己写 mux 处理器（要精细控制时）

一次回完，用 `SetMuxHandler`：

```go
s.SetMuxHandler(func(ctx context.Context, data []byte) ([]byte, error) {
	return append([]byte("echo:"), data...), nil
})
```

要分多次回，用 `SetMuxStreamHandler`：

```go
s.SetMuxStreamHandler(func(ctx context.Context, data []byte, out *MuxOut) error {
	for i := 0; i < 3; i++ {
		if !out.Stream() {            // 对端是老客户端，只能回一帧
			return out.SendLast([]byte("不支持流式"))
		}
		if err := out.Send([]byte(fmt.Sprintf("chunk-%d", i))); err != nil {
			return err
		}
	}
	return nil                        // 引擎自动补结束帧
})
```

客户端：

```go
m, err := nst.DialMux("127.0.0.1:9527", false, nil)   // 或 client.OpenMux()
defer m.Close()

ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()

// 一次回完
resp, err := m.Call(ctx, []byte("hello"))

// 分多次回：每来一帧调一次 fn
err = m.CallStream(ctx, []byte("hello"), func(frame []byte) error {
	fmt.Printf("收到 %s\n", frame)
	return nil
})
```

这条路上载荷就是裸字节，怎么编码自己定（`iendecode.StructGobBytes` 可以复用）。
显式设过的 `SetMuxHandler` / `SetMuxStreamHandler` 优先，`SetMux(true)` 不会覆盖。
两个都设了的时候流式处理器生效。

`Call` 是并发安全的，超时/取消后会把请求从待办表里摘掉，迟到的响应直接丢弃。
服务端没设置任何 mux 处理器时，两种握手都会回 `SEND_STAT_NOT_OK` 拒绝。

服务端单条连接上的并发处理数默认 64，可以用 `SetMuxMaxConcurrent(n)` 调整（`n<=0` 恢复默认）。
单条请求的处理超时默认 30 秒，`SetMuxTimeout(d)` 可改（`d<=0` 表示不限制）；超时会给客户端回错误帧，
处理器此后的输出直接丢弃，不会重复回包。

连接数上限默认 512，`SetMaxConn(n)` 可改（`n<=0` 不限制）。超出时新连接会被立即关闭并记一条警告，
避免连接洪泛把每个连接一个协程的开销直接换成内存压力。
写入侧有独立的锁保证一帧数据不会被其它协程插入；handler 里 panic 会被 recover 成错误帧回给客户端，
不会把整条连接带崩。

客户端侧：

| 方法 | 说明 |
| --- | --- |
| `DialMux(addr, iftls, *tls.Config)` | 直接建立一个 mux 连接（先 v2，失败退回 v1） |
| `client.OpenMux()` | 用已有客户端的地址/TLS 配置开一条 mux 连接 |
| `m.Call(ctx, data)` | 一次请求-响应，只取第一帧；并发安全 |
| `m.CallStream(ctx, data, fn)` | 一次请求，逐帧取完 |
| `m.Send(data)` | 发起请求，返回 `*MuxStream`，可 `Next(ctx)` 逐帧读 |
| `m.Stream()` | 这条连接是不是 v2（能分多次回） |
| `m.Inflight()` | 当前在途请求数，排查用 |
| `m.Addr()` / `m.RemoteAddr()` | 连接的对端地址 |
| `m.Close()` | 关闭连接，会先断开再等读协程退出 |
| `MuxHandlerFromExec(execer)` | 把老 `ConnExecer` 适配成流式处理器（`SetMux(true)` 内部用的就是它） |

## 字节转换

`nst` 里的 `Uint64ToBytes`、`BytesToInt64` 等函数保留是为了兼容旧调用，实现已经统一委托给 `iendecode`，
只多了一个"长度不够返回 0"的守卫（`iendecode` 的版本直接交给 `binary.BigEndian`，长度不够会 panic）。
需要严格判断数据完整性的场景，请用 `Transmission` 的 `GetXxx` 方法，它们会返回 `error`。

## 可运行示例

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewServer` | 起一个短连接服务端 + 客户端一问一答 |
| `ExampleNewClientL` | 长连接池化复用，NowCount 恒为 1 |
| `ExampleConnExec_SendStruct` | 收发结构体（gob 编码） |
| `ExampleServer_SetMuxHandler` | 多路复用：并发 Call 各自配对 |
| `TestMuxAutoOneByOne` | 只开开关，老的 `SendStruct/GetStruct` 原样跑在 mux 上 |
| `TestMuxAutoPipeline` | 同一连接连发三个再连收三个，先进先出 |
| `TestMuxAutoMultiFrame` | mux2 下一个请求回两帧，客户端按顺序收到 |
| `TestMuxAutoV1MultiReplyRejected` | 老握手下回两包被明确拒绝 |
| `TestMuxStreamHandler` | 自定义流式处理器：三帧 + `Call` 只取第一帧 |

```bash
go test -run Example -v ./nst
```
