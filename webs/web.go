// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/idcsource/insight00-lib/base"
	"github.com/idcsource/insight00-lib/logs"
)

// 创建一个Web，log日志可以为nil（内部会建一个运行时日志）。
// config 不能为nil，它是站点的总配置。
func NewWeb(config Configer, log logs.Logser) (web *Web) {
	if config == nil {
		panic("webs[NewWeb]: config 不能为 nil")
	}
	if log == nil {
		log, _ = logs.NewRunLoger(100)
	}
	web = &Web{
		local:          base.LocalPath(""),
		static:         "",
		config:         config,
		MultiDB:        make(map[string]*sql.DB),
		ext:            make(map[string]interface{}),
		execpoint:      make(map[string]ExecPointer),
		viewpolymer:    make(map[string]ViewPolymerExecer),
		log:            log,
		visit_log:      true,
		trust_proxy:    false,
		page_lock_main: new(sync.Mutex),
		page_lock:      make(map[string]*PageLock),
		router:         newRouter(),
		max_polymer:    DEFAULT_MAX_POLYMER,
		stoponce:       new(sync.Once),
	}
	// 检查静态资源地址是不是有
	static, err := web.config.GetString("static")
	if err != nil || strings.TrimSpace(static) == "" {
		web.static = web.local
	} else {
		web.static = base.DirMustEnd(base.LocalPath(static))
	}
	// 检查是否配备了访问日志
	if visit_log, e := web.config.GetBool("visitlog"); e == nil {
		web.visit_log = visit_log
	}
	// 是否信任反向代理传来的客户端地址
	if trust, e := web.config.GetBool("trust_proxy"); e == nil {
		web.trust_proxy = trust
	}
	// X-Forwarded-For 取哪一端：right（默认，紧邻代理追加的那一跳）/ left（最左，兼容老行为）
	if mode, e := web.config.GetString("xff_mode"); e == nil {
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "left", "first":
			web.xff_mode = "left"
		case "right", "last", "":
			web.xff_mode = "right"
		default:
			web.xff_mode = "right"
		}
	}
	// 访问日志里是否附上完整来源链路
	if chain, e := web.config.GetBool("visitlog_chain"); e == nil {
		web.visitlog_chain = chain
	}
	// 请求体上限（单位 MB），不配置表示不限制。开了之后超出的请求会在读
	// Body 时直接失败，避免大文件把内存/临时目录占满。
	if maxBody, e := web.config.GetInt64("max_body"); e == nil && maxBody > 0 {
		if maxBody > 10240 {
			maxBody = 10240
		}
		web.max_body = maxBody << 20
	}

	// 准备最大并发
	max, e := web.config.GetInt64("max_routine")
	if e != nil || max <= 0 {
		max = int64(runtime.NumCPU()) * MAX_ROUTINE_RATIO
	}
	if max > 1000000 {
		max = 1000000
	}
	web.max_routine = make(chan bool, int(max))

	return web
}

// GetLocalPath 获取本地路径
func (web *Web) GetLocalPath() (path string) {
	return web.local
}

// GetStaticPath 获取静态文件路径
func (web *Web) GetStaticPath() (path string) {
	return web.static
}

// GetLog 获取运行日志
func (web *Web) GetLog() logs.Logser {
	return web.log
}

// GetConfig 获取站点总配置
func (web *Web) GetConfig() Configer {
	return web.config
}

// SetMaxRoutine 重新设置最大并发数，只能在Start之前调用
func (web *Web) SetMaxRoutine(max int) {
	if max <= 0 {
		return
	}
	web.lock.Lock()
	defer web.lock.Unlock()
	web.max_routine = make(chan bool, max)
}

// RegDB 注册主数据库
func (web *Web) RegDB(database *sql.DB) {
	web.lock.Lock()
	defer web.lock.Unlock()
	web.DB = database
}

// RegMultiDB 注册扩展数据库
func (web *Web) RegMultiDB(name string, db *sql.DB) {
	web.lock.Lock()
	defer web.lock.Unlock()
	web.MultiDB[name] = db
}

// RegExt 注册扩展
func (web *Web) RegExt(name string, ext interface{}) {
	web.lock.Lock()
	defer web.lock.Unlock()
	web.ext[name] = ext
}

// GetExt 获取扩展
func (web *Web) GetExt(name string) (ext interface{}, err error) {
	web.lock.RLock()
	defer web.lock.RUnlock()
	ext, find := web.ext[name]
	if find == false {
		return nil, fmt.Errorf("webs[Web]GetExt: 扩展 %v 没有注册", name)
	}
	return ext, nil
}

// ViewPolymer 注册视图聚合器
func (web *Web) ViewPolymer(name string, execer ViewPolymerExecer) {
	web.lock.Lock()
	defer web.lock.Unlock()
	web.viewpolymer[name] = execer
}

// RegExecPoint 注册执行点
func (web *Web) RegExecPoint(name string, point ExecPointer) {
	web.lock.Lock()
	defer web.lock.Unlock()
	web.execpoint[name] = point
}

// ExecPoint 执行执行点
func (web *Web) ExecPoint(name string, w http.ResponseWriter, r *http.Request, b *Web, rt Runtime) (err error) {
	web.lock.RLock()
	point, find := web.execpoint[name]
	web.lock.RUnlock()
	if find == false {
		return fmt.Errorf("webs[Web]ExecPoint: 找不到执行点 %v", name)
	}
	return point.ExecPoint(w, r, b, rt)
}

// InitRouter 创建路由，设置根节点，并返回根结点，之后所有的对节点的添加操作均是*NodeTree提供的方法
func (web *Web) InitRouter(f FloorInterface, config Configer) (root *NodeTree) {
	web.lock.Lock()
	defer web.lock.Unlock()
	return web.router.buildRouter(f, config)
}

// SetNotFound 修改默认的404处理，传nil则恢复系统默认
func (web *Web) SetNotFound(f FloorInterface) {
	web.lock.Lock()
	defer web.lock.Unlock()
	if f == nil {
		web.router.not_found = &NotFoundFloor{}
		return
	}
	web.router.not_found = f
}

// Start 启动服务。
// 端口占用、证书文件错误等问题会在本函数里直接返回，不会出现“启动成功但实际没监听”的情况。
func (web *Web) Start() (err error) {
	web.lock.Lock()
	defer web.lock.Unlock()

	if web.started == true {
		return fmt.Errorf("webs[Web]Start: 服务已经启动")
	}
	if web.router == nil || web.router.router_ok == false || web.router.node_tree == nil {
		err = fmt.Errorf("webs[Web]Start: 路由没有初始化")
		web.logf("%v", err)
		return err
	}

	port, err := web.config.GetString("port")
	if err != nil || strings.TrimSpace(port) == "" {
		err = fmt.Errorf("webs[Web]Start: 配置项 port 没有设置")
		web.logf("%v", err)
		return err
	}

	// 检查是http还是https
	ifHttps, e := web.config.GetBool("https")
	if e != nil {
		ifHttps = false
	}
	var tlsConfig *tls.Config
	if ifHttps == true {
		thecert, e1 := web.config.GetString("sslcert")
		thekey, e2 := web.config.GetString("sslkey")
		if e1 != nil || e2 != nil {
			err = fmt.Errorf("webs[Web]Start: 启用https时必须配置 sslcert 和 sslkey")
			web.logf("%v", err)
			return err
		}
		cert, e3 := tls.LoadX509KeyPair(base.LocalFile(thecert), base.LocalFile(thekey))
		if e3 != nil {
			err = fmt.Errorf("webs[Web]Start: 加载证书失败: %v", e3)
			web.logf("%v", err)
			return err
		}
		tlsConfig = &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
	}

	// 先监听，端口异常立刻返回给调用方
	addr := port
	if strings.Contains(addr, ":") == false {
		addr = ":" + addr
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		err = fmt.Errorf("webs[Web]Start: 监听 %s 失败: %v", addr, err)
		web.logf("%v", err)
		return err
	}
	if tlsConfig != nil {
		listener = tls.NewListener(listener, tlsConfig)
	}
	web.listener = listener
	web.server = &http.Server{
		Handler:           web,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	web.stopchan = make(chan struct{})
	web.serveDone = make(chan struct{})
	web.started = true

	go func() {
		defer close(web.serveDone)
		if serr := web.server.Serve(listener); serr != nil && serr != http.ErrServerClosed {
			web.logf("webs[Web]Serve: %v", serr)
		}
	}()

	go web.cleanPageLock() // 页面锁清理子进程

	return nil
}

// Addr 返回实际监听的地址（Start之后可用）
func (web *Web) Addr() string {
	web.lock.RLock()
	defer web.lock.RUnlock()
	if web.listener == nil {
		return ""
	}
	return web.listener.Addr().String()
}

// Shutdown 优雅退出：不再接受新连接，等待处理中的请求结束
func (web *Web) Shutdown(ctx context.Context) (err error) {
	web.lock.Lock()
	if web.started == false {
		web.lock.Unlock()
		return nil
	}
	web.started = false
	server := web.server
	stopchan := web.stopchan
	done := web.serveDone
	web.lock.Unlock()

	web.stoponce.Do(func() {
		if stopchan != nil {
			close(stopchan)
		}
	})
	if server != nil {
		err = server.Shutdown(ctx)
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			if err == nil {
				err = ctx.Err()
			}
		}
	}
	return err
}

// Close 直接关闭服务（最多等待5秒让处理中的请求结束）
func (web *Web) Close() (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return web.Shutdown(ctx)
}

// 页面锁清理
func (web *Web) cleanPageLock() {
	interval := time.NewTicker(DEFAULT_CLEAN_PAGE_LOCK_MAIN * time.Second)
	defer interval.Stop()
	for {
		select {
		case <-web.stopchan:
			return
		case <-interval.C:
			web.page_lock_main.Lock()
			web.purgePageLockLocked(time.Now())
			web.page_lock_main.Unlock()
		}
	}
}

// 清理已经过了错峰窗口的页面锁，调用方必须持有 page_lock_main
func (web *Web) purgePageLockLocked(now time.Time) {
	for k, v := range web.page_lock {
		v.Lock.Lock()
		d := now.Sub(v.Time).Seconds()
		v.Lock.Unlock()
		if d >= DEFAULT_PAGE_LOCK_OUTTIME {
			delete(web.page_lock, k)
		}
	}
}

// 页面锁的键：路径由请求方决定，太长的直接换成摘要，
// 免得一条 8KB 的 URL 在表里永久占一个 8KB 的键。
func pageLockKey(path string) string {
	if len(path) <= maxPageLockKeyLen {
		return path
	}
	sum := sha256.Sum256([]byte(path))
	return "sha256:" + hex.EncodeToString(sum[:16])
}

// 同一路径的请求错峰（沿用原有的页面锁机制，只是不再额外起协程）
func (web *Web) throttlePage(path string) {
	key := pageLockKey(path)

	web.page_lock_main.Lock()
	thelock, have := web.page_lock[key]
	if have == false {
		// 表满了先清一遍过期的；还满就放过这次错峰：
		// 错峰只是性能优化，不能为了它把内存交出去。
		if len(web.page_lock) >= maxPageLockEntries {
			web.purgePageLockLocked(time.Now())
			if len(web.page_lock) >= maxPageLockEntries {
				web.page_lock_main.Unlock()
				return
			}
		}
		thelock = &PageLock{Lock: new(sync.Mutex), Time: time.Now()}
		web.page_lock[key] = thelock
	}
	web.page_lock_main.Unlock()

	thelock.Lock.Lock()
	if DEFAULT_PAGE_LOCK_DELAY > 0 {
		time.Sleep(DEFAULT_PAGE_LOCK_DELAY * time.Microsecond)
	}
	thelock.Time = time.Now()
	thelock.Lock.Unlock()
}

// cloneFloor 复制一份控制器实例，让每个请求各用各的 W/R/Rt。
// 控制器以指针形式挂在路由节点上，正常写法都是无状态的（状态放在 Rt 和
// 请求自己身上），值拷贝一层就够；不是指针的控制器原样返回。
func cloneFloor(f FloorInterface) FloorInterface {
	if f == nil {
		return nil
	}
	v := reflect.ValueOf(f)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return f
	}
	elem := v.Elem()
	cp := reflect.New(elem.Type())
	cp.Elem().Set(elem)
	if nf, ok := cp.Interface().(FloorInterface); ok {
		return nf
	}
	return f
}

// 记录日志，日志为nil时退化为标准错误输出
func (web *Web) logf(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if web.log != nil {
		// 这里记的都是错误/异常，按 ERROR 级别写；老实现只实现了 WriteLog 也能正常工作
		if err := logs.WriteLogEntry(web.log, logs.LOG_LEVEL_ERROR, msg, nil); err == nil {
			return
		}
	}
	fmt.Fprintln(os.Stderr, msg)
}

// recorder 包一层 ResponseWriter，用来记录状态码以及是否已经开始写响应
type recorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *recorder) WriteHeader(code int) {
	if r.wrote {
		// 已经写过就忽略，重复下发会被 net/http 记一条
		// "superfluous response.WriteHeader call"，而且状态码也不会变。
		return
	}
	r.status = code
	r.wrote = true
	r.ResponseWriter.WriteHeader(code)
}

// statusText 返回用于访问日志的状态码文本。什么都没写时 net/http 会补 200。
func (r *recorder) statusText() string {
	if r.wrote == false {
		return "200"
	}
	return strconv.Itoa(r.status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.wrote == false {
		r.status = http.StatusOK
		r.wrote = true
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap 让 http.ResponseController 可以拿到底层的 ResponseWriter（保留Flush/Hijack能力）
func (r *recorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// HTTP的路由，提供给"net/http"包使用
func (web *Web) ServeHTTP(httpw http.ResponseWriter, httpr *http.Request) {
	//对进程数的控制
	if web.max_routine != nil {
		web.max_routine <- true
		defer func() { <-web.max_routine }()
	}

	rec := &recorder{ResponseWriter: httpw}

	// 请求体上限。超出时读取 Body 会返回错误（*http.MaxBytesError），
	// 各个 Floor 按自己的方式处理即可，至少不会把磁盘/内存吃满。
	if web.max_body > 0 {
		httpr.Body = http.MaxBytesReader(rec, httpr.Body, web.max_body)
	}

	//将获得的URL用斜线拆分成[]string
	urla, parameter := base.SplitUrl(httpr.URL.Path)
	//准备基本的RunTime
	rt := Runtime{
		AllRoutePath: httpr.URL.Path,
		NowRoutePath: urla,
		UrlRequest:   parameter,
		WebConfig:    web.config,
		Log:          web.log,
	}
	// 客户端地址与完整链路，Floor 里可以直接用，不用再自己解析代理头
	if ip, e := web.getIp(httpr); e == nil {
		rt.RemoteIp = ip
	}
	rt.IpChain = web.GetClientIpChain(httpr)

	// 访问日志：注册在 recover 之前、执行在 recover 之后，
	// 顺序不要调换（defer 是后进先出）。
	defer func() {
		web.ToVisitLog(httpr, rt, rec.statusText())
	}()
	defer func() {
		if e := recover(); e != nil {
			web.logf("webs[Web]ServeHTTP panic: %v\n%s", e, debug.Stack())
			if rec.wrote == false {
				http.Error(rec, "500 Internal Server Error", http.StatusInternalServerError)
			}
		}
	}()

	// 同一路径请求错峰
	web.throttlePage(rt.AllRoutePath)

	// 要运行的Floor
	var runfloor FloorInterface
	if len(urla) == 0 {
		// 处理首页，直接取出NodeTree的根节点
		rt.RealNode = ""
		if web.router == nil || web.router.node_tree == nil {
			web.toNotFoundHttp(rec, httpr, rt)
			return
		}
		runfloor = web.router.node_tree.floor
		rt.MyConfig = web.router.node_tree.config
	} else {
		runfloor, rt = web.router.getRunFloor(rt)
	}
	if runfloor == nil {
		web.toNotFoundHttp(rec, httpr, rt)
		return
	}

	// 每个请求拿一份控制器的副本：节点上挂的是单例，InitHTTP 会把
	// W/R/Rt 写进实例字段，共用实例时并发请求会互相覆盖 ResponseWriter，
	// 表现为响应串号（A 的结果写到 B 的连接上）。
	runfloor = cloneFloor(runfloor)

	//开始执行
	runfloor.InitHTTP(rec, httpr, web, rt)
	switchs := runfloor.ViewPolymer()
	if switchs == POLYMER_NO {
		runfloor.ExecHTTP()
		return
	}

	// the view polymer
	stream, order, data := runfloor.ViewStream()
	if order == "" {
		fmt.Fprint(rec, stream)
		return
	}
	for i := 0; i < web.max_polymer; i++ {
		web.lock.RLock()
		oneexec, have := web.viewpolymer[order]
		web.lock.RUnlock()
		if have == false {
			web.logf("webs[Web]ServeHTTP: 视图聚合器 %v 没有注册", order)
			if rec.wrote == false {
				http.Error(rec, "500 The ViewPolymer set is wrong", http.StatusInternalServerError)
			}
			return
		}
		stream, switchs, order, data = oneexec.Exec(switchs, rt, stream, data)
		if switchs == POLYMER_NO {
			fmt.Fprint(rec, stream)
			return
		}
		if order == "" {
			fmt.Fprint(rec, stream)
			return
		}
	}
	// 聚合链超过上限，避免死循环
	web.logf("webs[Web]ServeHTTP: 视图聚合超过 %d 次，可能存在循环", web.max_polymer)
	if rec.wrote == false {
		http.Error(rec, "500 Too many view polymer", http.StatusInternalServerError)
	}
	return
}

// 去执行NotFound，不要直接调用这个方法
func (web *Web) toNotFoundHttp(w http.ResponseWriter, r *http.Request, rt Runtime) {
	runfloor := cloneFloor(web.notFoundFloor())
	runfloor.InitHTTP(w, r, web, rt)
	runfloor.ExecHTTP()
	return
}

func (web *Web) notFoundFloor() FloorInterface {
	web.lock.RLock()
	defer web.lock.RUnlock()
	if web.router == nil || web.router.not_found == nil {
		return &NotFoundFloor{}
	}
	return web.router.not_found
}

// 获取IP的内部函数。只有配置了 trust_proxy 才会采信代理头，避免被伪造。
func (web *Web) getIp(r *http.Request) (string, error) {
	if web.trust_proxy == true {
		if ip := parseIpHeader(r.Header.Get("X-Real-IP")); ip != "" {
			return ip, nil
		}
		// X-Forwarded-For 是 "客户端, 代理1, 代理2" 这样一路追加出来的。
		// 右边是紧邻的代理追加的，左边完全由客户端自己写。
		if ip := web.pickFromXFF(r); ip != "" {
			return ip, nil
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", err
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), nil
	}
	return "", errors.New("no valid ip found")
}

// pickFromXFF 按 xff_mode 从 X-Forwarded-For 里挑一个地址
func (web *Web) pickFromXFF(r *http.Request) string {
	all := r.Header.Values("X-Forwarded-For")
	if web.xff_mode == "left" {
		// 兼容老行为：从左往右取第一个合法地址（可被客户端伪造）
		for _, one := range all {
			for _, part := range strings.Split(one, ",") {
				if ip := parseIpHeader(part); ip != "" {
					return ip
				}
			}
		}
		return ""
	}
	// 默认：从右往左取，第一个就是紧挨着我们的代理看到的客户端地址
	for i := len(all) - 1; i >= 0; i-- {
		parts := strings.Split(all[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if ip := parseIpHeader(parts[j]); ip != "" {
				return ip
			}
		}
	}
	return ""
}

// GetClientIpChain 返回完整的来源链路，顺序为从最左（客户端自称）到最右（直连对端）。
// 最后一项永远是 TCP 对端地址，前面的是各级代理追加的。
// 不信任代理头时只返回对端地址。
func (web *Web) GetClientIpChain(r *http.Request) (chain []string) {
	if web.trust_proxy {
		for _, one := range r.Header.Values("X-Forwarded-For") {
			for _, part := range strings.Split(one, ",") {
				if ip := parseIpHeader(part); ip != "" {
					chain = appendIpChain(chain, ip)
				}
			}
		}
		if ip := parseIpHeader(r.Header.Get("X-Real-IP")); ip != "" {
			chain = appendIpChain(chain, ip)
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			chain = appendIpChain(chain, ip.String())
		}
	}
	return chain
}

// appendIpChain 追加地址，连续重复的只留一个（多层代理常把同一地址写两遍）
func appendIpChain(chain []string, ip string) []string {
	if len(chain) > 0 && chain[len(chain)-1] == ip {
		return chain
	}
	return append(chain, ip)
}

func parseIpHeader(s string) string {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return ""
	}
	return ip.String()
}

// 执行记录访问日志
func (web *Web) ToVisitLog(r *http.Request, rt Runtime, stat string) {
	if web.visit_log == false {
		return
	}
	ip, err := web.getIp(r)
	if err != nil {
		ip = "0.0.0.0"
	}
	line := logField(ip) + " : " + logField(r.Proto) + " : " + logField(r.Method) +
		" : " + logField(r.Host) + " : " + logField(rt.AllRoutePath) +
		" : " + logField(r.UserAgent()) + " : " + logField(stat)
	if web.visitlog_chain {
		chain := web.GetClientIpChain(r)
		if len(chain) > 0 {
			line += " : chain=" + logField(strings.Join(chain, ">"))
		}
	}
	if web.log != nil {
		web.log.WriteLog(line)
	}
}

// 把访问日志里的一个字段处理成"一条日志里能安全放下"的样子。
// URL、Host、User-Agent 全都是请求方控制的，里面有换行就能伪造出额外的
// 日志行；过长还会把日志文件撑大。这里统一转义并截断。
func logField(s string) string {
	if len(s) > maxLogFieldLen {
		cut := maxLogFieldLen
		for cut > 0 && s[cut]&0xc0 == 0x80 { // 不要把 UTF-8 字符切一半
			cut--
		}
		s = s[:cut] + "..."
	}
	if !strings.ContainsAny(s, "\r\n\t\x00\x7f") {
		// 快路径：普通的可打印内容原样返回
		clean := true
		for i := 0; i < len(s); i++ {
			if s[i] < 0x20 {
				clean = false
				break
			}
		}
		if clean {
			return s
		}
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
