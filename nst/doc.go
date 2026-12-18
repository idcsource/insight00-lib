// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package nst 是 Insight 0+0 自己的一套 C/S 长连接协议，基于 TCP（可选 TLS）。
//
// 它解决三件事：
//
//   - 短连接：一问一答，服务端处理完就断，适合查询类接口。
//   - 长连接：一条 TCP 上反复收发，客户端池化复用，适合高频交互。
//   - 多路复用：一条 TCP 上并发多个请求，帧头带 msgID 配对，适合大量小请求。
//
// 包体格式、状态字（SendStat）全在这层，业务只管实现自己的 ConnExecer。
//
// # 服务端
//
//	type myExecer struct{}
//
//	func (e *myExecer) NSTexec(ce *nst.ConnExec) (nst.SendStat, error) {
//		data, err := ce.GetData()
//		if err != nil {
//			return nst.SEND_STAT_NOT_OK, err
//		}
//		return nst.SEND_STAT_OK, ce.SendData(bytes.ToUpper(data))
//	}
//
//	s, err := nst.NewServerAddr(&myExecer{}, "127.0.0.1:9000", nil) // nil 表示不写日志
//	if err != nil {
//		log.Fatal(err)
//	}
//	s.SetMaxConn(1024)          // 并发连接上限，超过直接拒
//	if err := s.Start(); err != nil { // 内部起 goroutine
//		log.Fatal(err)
//	}
//	defer s.Close()
//
//	NSTexec 每次连接至少被调用一次。想在同一条连接上继续等下一包，
//	在 NSTexec 里调 ce.SetLong()（或者直接返回 SEND_STAT_CONN_LONG）；
//	想断开就 SetShort 或返回 SEND_STAT_CONN_CLOSE。
//
// # 客户端
//
//	// 短连接：OpenConnect 一次，用完 Close
//	c, _ := nst.NewClient("127.0.0.1:9000", 8, false)
//	cc, err := c.OpenConnect()
//	ret, err := cc.SendAndReturn([]byte("hello"))
//	cc.Close()
//
//	// 长连接：NewClientL 建出来的池子是长连接池，OpenConnect 拿到的连接用完放回池子
//	cl, _ := nst.NewClientL("127.0.0.1:9000", 8, false)
//	cc2, _ := cl.OpenConnect()
//	cc2.SendStruct(&req)     // gob 编码，收发两端字段要一致
//	cc2.GetStruct(&resp)
//
//	// 多路复用
//	mc, _ := nst.DialMux("127.0.0.1:9000", false, nil)
//	out, err := mc.Call(ctx, []byte("ping"))
//
// # 需要留意的地方
//
//   - 单包默认上限 DefaultMaxDataLen = 64MB，超了按协议错误断开。想改小要在
//     Transmission 上 SetMaxDataLen，服务端目前没有透出的开关。
//   - Client 的 max_count 是"池子里最多同时存在几条连接"，超过会报 ErrTooManyConnect。
//   - 服务端回调是并发的，NSTexec 里访问共享状态要自己加锁。
//   - TLS 只做加密不做证书校验的默认配置，生产环境请用 SetTLSConfig 传入自己的 tls.Config。
//   - mux 的 MuxHandler 返回 nil 字节切片表示"没有响应体"，不是出错。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package nst
