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
status  uint8   0=成功，1=处理出错（payload 是错误文本）
length  uint64  payload 长度
payload []byte
```

服务端：

```go
s.SetMuxHandler(func(ctx context.Context, data []byte) ([]byte, error) {
	return append([]byte("echo:"), data...), nil
})
```

客户端：

```go
m, err := nst.DialMux("127.0.0.1:9527", false, nil)   // 或 client.OpenMux()
defer m.Close()

ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()
resp, err := m.Call(ctx, []byte("hello"))
```

`Call` 是并发安全的，超时/取消后会把请求从待办表里摘掉，迟到的响应直接丢弃。
mux 是新的一种连接类型（握手时发 `SEND_STAT_CONN_MUX`），老客户端和老服务端不受影响；
服务端没设置 `MuxHandler` 时会回 `SEND_STAT_NOT_OK` 拒绝。

服务端单条连接上的并发处理数默认 64，可以用 `SetMuxMaxConcurrent(n)` 调整（`n<=0` 恢复默认）。
单条请求的处理超时默认 30 秒，`SetMuxTimeout(d)` 可改（`d<=0` 表示不限制）；超时会给客户端回错误帧，
迟到的结果直接丢弃，不会重复回包。

连接数上限默认 512，`SetMaxConn(n)` 可改（`n<=0` 不限制）。超出时新连接会被立即关闭并记一条警告，
避免连接洪泛把每个连接一个协程的开销直接换成内存压力。
写入侧有独立的锁保证一帧数据不会被其它协程插入；handler 里 panic 会被 recover 成错误帧回给客户端，
不会把整条连接带崩。

客户端侧：

| 方法 | 说明 |
| --- | --- |
| `DialMux(addr, iftls, *tls.Config)` | 直接建立一个 mux 连接 |
| `client.OpenMux()` | 用已有客户端的地址/TLS 配置开一条 mux 连接 |
| `m.Call(ctx, data)` | 一次请求-响应，并发安全 |
| `m.Inflight()` | 当前在途请求数，排查用 |
| `m.Addr()` | 连接的对端地址 |
| `m.Close()` | 关闭连接，会先断开再等读协程退出 |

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

```bash
go test -run Example -v ./nst
```
