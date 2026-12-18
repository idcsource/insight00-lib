// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package webs 是一个自带路由树的 HTTP 服务器，用来搭 B/S 程序的骨架。
//
// 它把"URL 树 + 控制器 + 表单字段校验 + 静态文件 + 页面锁"打包在一起，
// 业务只写控制器（Floor），路由、并发上限、访问日志、客户端 IP 解析这些都由包来做。
//
// # 配置
//
// 配置对象是 Configer 接口（方法集和 *jconf.JsonConf 一致），键名如下：
//
//	port            string  监听端口，"8080"；测试时可写 "0" 由系统分配
//	https           bool    是否启用 HTTPS，开启时 sslcert/sslkey 必填
//	static          string  静态文件根目录，不填等于可执行文件所在目录
//	visitlog        bool    是否写访问日志，默认 true
//	trust_proxy     bool    是否信任 X-Forwarded-For，默认 false
//	xff_mode        string  XFF 取哪一端：right（默认，紧邻代理追加的那跳）/ left（最左）
//	visitlog_chain  bool    访问日志里是否附完整来源链路，默认 false
//	max_body        int     请求体上限，单位 MB，不填表示不限制（上限 10240）
//	max_routine     int     同时处理的请求数上限，默认 CPU 数 × 10
//	sslcert/sslkey  string  证书与私钥路径，启用 https 时用
//
// # 最小可用服务
//
//	type helloFloor struct {
//		webs.Floor   // 内嵌，自动获得 InitHTTP / ViewPolymer / ViewStream
//	}
//
//	func (f *helloFloor) ExecHTTP() {
//		f.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
//		f.W.Write([]byte("hello"))
//	}
//
//	conf := jconf.NewJsonConf()
//	conf.ReadString(`{"port":"8080","static":"/srv/app/static"}`)
//
//	web := webs.NewWeb(conf, nil)                    // nil 日志 → 内部建一个运行时日志
//	root := web.InitRouter(&helloFloor{}, conf)      // 根节点，处理 "/"
//	root.AddNode("关于", "about", &aboutFloor{}, conf) // 处理 "/about"
//	web.Start()
//	defer web.Close()
//
// # 路由树
//
// 每个节点挂一个控制器，子节点的 mark 拼在父节点路径后面：
//
//	root.AddNode(name, mark, floor, conf)   // 普通页面
//	root.AddStatic(mark, dir, candir)       // 目录挂到 /mark/ 下，自带穿越防护
//	root.AddDoor(name, mark, door, conf)    // 门：把 /mark/ 之后的部分交给参数
//	root.AddEmpty(name, mark)               // 占位，只做分组
//
// 命中的节点会把"剩下没被消费的路径"放进 Runtime.NowRoutePath，
// 控制器可以据此做二次分发。
//
// # 控制器能拿到什么
//
// 控制器内嵌 webs.Floor 后，可以用：
//
//	f.W        http.ResponseWriter
//	f.R        *http.Request
//	f.B        当前 *webs.Web（取配置、日志、数据库）
//	f.Rt       Runtime：AllRoutePath / NowRoutePath / RealNode / UrlRequest /
//	           RemoteIp（可信的客户端 IP） / IpChain（完整来源链路） /
//	           MyConfig（当前节点的配置对象）
//
// # 控制器实例与并发
//
// 注册到节点上的控制器只是模板。框架在每次请求进入时复制一份，InitHTTP 写在
// 副本上，所以并发请求之间不会互相覆盖 W/R/Rt（修复前是共享单例，并发时会
// 出现响应串号）。请求级状态放控制器字段没问题；进程级共享状态请用指针字段
// 引用并自己加锁。
//
// 表单和 URL 参数的校验在 FormData 里（对应 field.go 的字段类型表），
// 见 README 的"表单处理"一节。
//
// # 需要留意的地方
//
//   - Web.Start 内部起 goroutine 后就返回，不会阻塞；要等信号自己 select。
//   - 并发上限是信号量，超出的请求排队而不是立刻拒绝。
//   - 页面锁 PageLock 用来挡"同一个用户连点两次提交"，不是分布式锁。
//   - trust_proxy 只在确实有反向代理时打开，否则客户端可以伪造 XFF。
//   - 静态文件走 Join 后再校验前缀，任何解析后越出目录的请求都返回 404。
//
// 更多可运行的例子见 example_test.go，执行：
//
//	go test -run Example -v
package webs
