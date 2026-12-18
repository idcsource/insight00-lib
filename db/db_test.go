package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func openFake(t *testing.T) *DB {
	t.Helper()
	d, err := NewDB(Config{Driver: "fakedb", DSN: "x", QueryTimeout: time.Second, Retry: 1, RetryBackoff: time.Millisecond})
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestConfigValidateAndNormalize(t *testing.T) {
	if _, err := NewDB(Config{Driver: "", DSN: "x"}); err == nil {
		t.Fatal("缺 Driver 应报错")
	}
	if _, err := NewDB(Config{Driver: "fakedb"}); err == nil {
		t.Fatal("缺 DSN 应报错")
	}
	d := openFake(t)
	c := d.Config()
	if c.MaxOpenConns != defaultMaxOpenConns || c.MaxIdleConns > c.MaxOpenConns {
		t.Fatalf("默认值不对: %+v", c)
	}
	if c.ConnMaxLifetime != defaultConnMaxLifetime || c.ConnMaxIdleTime != defaultConnMaxIdleTime {
		t.Fatalf("连接存活时间默认值不对: %+v", c)
	}
	// 空闲连接数不能超过最大连接数
	d2, _ := NewDB(Config{Driver: "fakedb", DSN: "x", MaxOpenConns: 5, MaxIdleConns: 50})
	defer d2.Close()
	if d2.Config().MaxIdleConns != 5 {
		t.Fatalf("MaxIdleConns 应被夹到 5，实际 %d", d2.Config().MaxIdleConns)
	}
}

func TestPingAndHealth(t *testing.T) {
	resetFake()
	d := openFake(t)
	if err := d.Ping(context.Background()); err != nil {
		t.Fatalf("Ping 失败: %v", err)
	}
	fake.mu.Lock()
	fake.pingErr = errors.New("连接断了")
	fake.mu.Unlock()
	if err := d.Health(context.Background()); err == nil {
		t.Fatal("Ping 出错时 Health 应报错")
	}
	resetFake()
}

type user struct {
	ID      int64     `db:"id"`
	Name    string    `db:"name"`
	Age     int       `db:"age"`
	Score   float64   `db:"score"`
	Active  bool      `db:"active"`
	Created time.Time `db:"created_at"`
	Raw     []byte    `db:"raw"`
	Note    string    `db:"note"`
}

func TestSelectAndGet(t *testing.T) {
	resetFake()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)
	setFake("select * from users", &fakeScript{
		cols: []string{"id", "name", "age", "score", "active", "created_at", "raw", "note"},
		rows: [][]driver.Value{
			{int64(1), "张三", int64(30), float64(88.5), true, now, []byte("bin"), nil},
			{int64(2), "李四", int64(25), float64(91.0), false, now, []byte("x"), "备注"},
		},
	})
	d := openFake(t)
	var users []user
	if err := d.Select(context.Background(), &users, "select * from users"); err != nil {
		t.Fatalf("Select 失败: %v", err)
	}
	if len(users) != 2 || users[0].Name != "张三" || users[1].Age != 25 {
		t.Fatalf("结果不对: %+v", users)
	}
	if users[0].Created != now {
		t.Fatalf("时间解析不对: %v", users[0].Created)
	}
	if string(users[0].Raw) != "bin" || users[0].Note != "" {
		t.Fatalf("字节/NULL 处理不对: %+v", users[0])
	}

	var one user
	if err := d.Get(context.Background(), &one, "select * from users"); err != nil {
		t.Fatalf("Get 失败: %v", err)
	}
	if one.ID != 1 {
		t.Fatalf("Get 结果不对: %+v", one)
	}
}

func TestGetNoRows(t *testing.T) {
	resetFake()
	setFake("empty", &fakeScript{cols: []string{"id"}, rows: nil})
	d := openFake(t)
	var one user
	err := d.Get(context.Background(), &one, "empty")
	if errors.Is(err, sql.ErrNoRows) == false {
		t.Fatalf("应返回 sql.ErrNoRows，实际 %v", err)
	}
}

// 字符串形式的数字、多余列、指针切片都要能处理
func TestScanFlexible(t *testing.T) {
	resetFake()
	setFake("flex", &fakeScript{
		cols: []string{"id", "age", "extra"},
		rows: [][]driver.Value{{"42", "18", "忽略我"}},
	})
	d := openFake(t)
	var list []*user
	if err := d.Select(context.Background(), &list, "flex"); err != nil {
		t.Fatalf("Select 失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != 42 || list[0].Age != 18 {
		t.Fatalf("字符串数字转换失败: %+v", list[0])
	}
}

func TestExecAffected(t *testing.T) {
	resetFake()
	setFake("update users", &fakeScript{execRows: 3})
	d := openFake(t)
	n, err := d.ExecAffected(context.Background(), "update users")
	if err != nil || n != 3 {
		t.Fatalf("影响行数 %d %v", n, err)
	}
}

func TestRunTransactionCommitAndRollback(t *testing.T) {
	resetFake()
	d := openFake(t)

	if err := d.RunTransaction(context.Background(), func(ctx context.Context, tx *Transaction) error {
		_, err := tx.Exec(ctx, "insert into t values(1)")
		return err
	}); err != nil {
		t.Fatalf("事务提交失败: %v", err)
	}
	b, c, r := counts()
	if b != 1 || c != 1 || r != 0 {
		t.Fatalf("提交计数不对 begin=%d commit=%d rollback=%d", b, c, r)
	}

	resetFake()
	want := errors.New("业务失败")
	if err := d.RunTransaction(context.Background(), func(ctx context.Context, tx *Transaction) error {
		return want
	}); err != want {
		t.Fatalf("应原样返回业务错误，实际 %v", err)
	}
	b, c, r = counts()
	if b != 1 || c != 0 || r != 1 {
		t.Fatalf("回滚计数不对 begin=%d commit=%d rollback=%d", b, c, r)
	}
}

func TestRunTransactionPanicRollback(t *testing.T) {
	resetFake()
	d := openFake(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic 应该继续抛出去")
			}
		}()
		d.RunTransaction(context.Background(), func(ctx context.Context, tx *Transaction) error {
			panic("boom")
		})
	}()
	_, c, r := counts()
	if c != 0 || r != 1 {
		t.Fatalf("panic 后应回滚 begin/commit/rollback: %d/%d", c, r)
	}
}

func TestRunTransactionWithRetryOnDeadlock(t *testing.T) {
	resetFake()
	d := openFake(t) // Retry=1
	calls := 0
	err := d.RunTransactionWithRetry(context.Background(), func(ctx context.Context, tx *Transaction) error {
		calls++
		if calls == 1 {
			return errors.New("Error 1213: Deadlock found when trying to get lock")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("重试后应成功: %v", err)
	}
	if calls != 2 {
		t.Fatalf("应执行2次，实际 %d", calls)
	}
}

func TestWithRetry(t *testing.T) {
	resetFake()
	d := openFake(t)
	calls := 0
	if err := d.WithRetry(context.Background(), func(ctx context.Context) error {
		calls++
		if calls < 2 {
			return errors.New("connection reset by peer")
		}
		return nil
	}); err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	if calls != 2 {
		t.Fatalf("应重试1次，实际调用 %d 次", calls)
	}

	// 不可重试的错误应立即返回
	calls = 0
	bad := errors.New("syntax error")
	if err := d.WithRetry(context.Background(), func(ctx context.Context) error {
		calls++
		return bad
	}); err != bad {
		t.Fatalf("应原样返回，实际 %v", err)
	}
	if calls != 1 {
		t.Fatalf("不可重试的错误不应重试，实际 %d 次", calls)
	}
}

func TestIsRetryable(t *testing.T) {
	cases := map[string]bool{
		"ERROR: deadlock detected":                                   true,
		"Error 1213: Deadlock found":                                 true,
		"connection reset by peer":                                   true,
		"database is locked":                                         true,
		"server has gone away":                                       true,
		"syntax error at or near":                                    false,
		"duplicate key value":                                        false,
		"context deadline exceeded":                                  false,
		"sql: transaction has already been committed or rolled back": false,
	}
	for msg, want := range cases {
		if got := IsRetryable(errors.New(msg)); got != want {
			t.Fatalf("%q => %v，期望 %v", msg, got, want)
		}
	}
	if IsRetryable(nil) {
		t.Fatal("nil 不应可重试")
	}
	if IsRetryable(driver.ErrBadConn) == false {
		t.Fatal("ErrBadConn 应可重试")
	}
}

func TestQueryErrorWrapped(t *testing.T) {
	resetFake()
	setFake("bad query", &fakeScript{queryErr: errors.New("syntax error"), errTimes: 1})
	d := openFake(t)
	_, err := d.Query(context.Background(), "bad query")
	if err == nil || strings.Contains(err.Error(), "查询失败") == false {
		t.Fatalf("错误应被包装，实际 %v", err)
	}
}

func TestCanceledContext(t *testing.T) {
	resetFake()
	d := openFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.Query(ctx, "select 1"); err == nil {
		t.Fatal("已取消的 ctx 应返回错误")
	}
}

func TestConfigFromJSON(t *testing.T) {
	// 配置文件里的 database 节点：键名是 snake_case，时长是纳秒整数
	raw := `{"driver":"pgx","dsn":"postgres://x","max_open_conns":30,"max_idle_conns":15,
		"conn_max_lifetime":1800000000000,"conn_max_idle_time":300000000000,
		"query_timeout":10000000000,"ping_timeout":5000000000,"retry":3,"retry_backoff":50000000}`
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if cfg.Driver != "pgx" || cfg.MaxOpenConns != 30 || cfg.MaxIdleConns != 15 || cfg.Retry != 3 {
		t.Fatalf("基础字段不对: %+v", cfg)
	}
	if cfg.ConnMaxLifetime != 30*time.Minute || cfg.ConnMaxIdleTime != 5*time.Minute {
		t.Fatalf("时长字段不对: %v / %v", cfg.ConnMaxLifetime, cfg.ConnMaxIdleTime)
	}
	if cfg.QueryTimeout != 10*time.Second || cfg.PingTimeout != 5*time.Second || cfg.RetryBackoff != 50*time.Millisecond {
		t.Fatalf("超时字段不对: %v / %v / %v", cfg.QueryTimeout, cfg.PingTimeout, cfg.RetryBackoff)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("归一化后应合法: %v", err)
	}
}
