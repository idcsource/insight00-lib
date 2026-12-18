// db 包的可运行示例：`go test -run Example -v ./db`。
// 这些示例用测试里那个最小的假驱动（"fakedb"）代替真实数据库，
// 所以不需要装 PostgreSQL/MySQL 就能跑；换成真库时只改 Driver 和 DSN。
//
// 注意：示例写在 db 包内部，所以下面直接写 NewDB/Config/IsRetryable；
// 你在自己的代码里引用时要加包名前缀，写成 NewDB、Config。
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

// 数据库里的行映射到结构体：用 db tag 对齐列名，没写 tag 就用字段名。
type exUser struct {
	ID      int64     `db:"id"`
	Name    string    `db:"name"`
	Age     int       `db:"age"`
	Score   float64   `db:"score"`
	Active  bool      `db:"active"`
	Created time.Time `db:"created_at"`
}

// 打开连接：一定要用 NewDBPing（会真的连一次），NewDB 只建池不连。
// 生产环境把 Driver 换成 "pgx" / "mysql"，DSN 换成真实连接串即可。
func ExampleNewDBPing() {
	cfg := DefaultConfig("fakedb", "user=app dbname=app")
	cfg.MaxOpenConns = 20
	cfg.MaxIdleConns = 10 // 留一点余量，不要和 MaxOpenConns 一样大
	cfg.QueryTimeout = 3 * time.Second
	cfg.Retry = 2

	d, err := NewDBPing(context.Background(), cfg)
	if err != nil {
		fmt.Println("连接失败:", err)
		return
	}
	defer d.Close()

	fmt.Println(d.Config().Driver, d.Config().MaxOpenConns, d.Config().MaxIdleConns)
	fmt.Println(d.Ping(context.Background()))

	// Output:
	// fakedb 20 10
	// <nil>
}

// Select：一次查多行，列多列少都不怕（多的忽略，缺的留零值）。
func ExampleDB_Select() {
	resetFake()
	now := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	setFake("select * from users order by id", &fakeScript{
		cols: []string{"id", "name", "age", "score", "active", "created_at"},
		rows: [][]driver.Value{
			{int64(1), "张三", int64(30), float64(88.5), true, now},
			{int64(2), "李四", int64(25), float64(91), false, now},
		},
	})

	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x"})
	defer d.Close()

	var users []exUser
	if err := d.Select(context.Background(), &users, "select * from users order by id"); err != nil {
		fmt.Println("查询失败:", err)
		return
	}
	for _, u := range users {
		fmt.Println(u.ID, u.Name, u.Age, u.Score, u.Active)
	}

	// Output:
	// 1 张三 30 88.5 true
	// 2 李四 25 91 false
}

// Get：只取第一行；一行都没有时返回 sql.ErrNoRows，用 errors.Is 判断。
func ExampleDB_Get() {
	resetFake()
	setFake("select id, name from users where id = ?", &fakeScript{
		cols: []string{"id", "name"},
		rows: [][]driver.Value{{int64(7), "王五"}},
	})
	// 同一个 SQL 第二次查询返回空：不用改 SQL，改脚本内容即可
	emptyQ := "select id, name from users where id = ?"

	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x"})
	defer d.Close()

	var u exUser
	if err := d.Get(context.Background(), &u, emptyQ, 7); err != nil {
		fmt.Println("查询失败:", err)
		return
	}
	fmt.Println(u.ID, u.Name)

	// 查不到
	setFake(emptyQ, &fakeScript{cols: []string{"id", "name"}, rows: nil})
	err := d.Get(context.Background(), &u, emptyQ, 8)
	fmt.Println("没查到:", errors.Is(err, sql.ErrNoRows))

	// Output:
	// 7 王五
	// 没查到: true
}

// ExecAffected：执行写语句并返回影响行数，省掉手工 Result.RowsAffected。
func ExampleDB_ExecAffected() {
	resetFake()
	setFake("update users set age = ? where id = ?", &fakeScript{execRows: 1})

	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x"})
	defer d.Close()

	n, err := d.ExecAffected(context.Background(), "update users set age = ? where id = ?", 31, 7)
	if err != nil {
		fmt.Println("执行失败:", err)
		return
	}
	fmt.Println("影响行数:", n)

	// Output:
	// 影响行数: 1
}

// RunTransaction：回调返回 nil 就提交，返回 error 或 panic 就回滚；
// 回滚之后 error 会原样抛给你，不会被包装成别的东西。
func ExampleDB_RunTransaction() {
	resetFake()
	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x"})
	defer d.Close()

	err := d.RunTransaction(context.Background(), func(ctx context.Context, tx *Transaction) error {
		if _, err := tx.ExecAffected(ctx, "insert into users(name) values(?)", "赵六"); err != nil {
			return err
		}
		return nil
	})
	fmt.Println("提交:", err)

	businessErr := errors.New("余额不足")
	err = d.RunTransaction(context.Background(), func(ctx context.Context, tx *Transaction) error {
		return businessErr
	})
	fmt.Println("回滚:", errors.Is(err, businessErr))
	b, c, r := counts()
	fmt.Printf("begin=%d commit=%d rollback=%d\n", b, c, r)

	// Output:
	// 提交: <nil>
	// 回滚: true
	// begin=2 commit=1 rollback=1
}

// RunTransactionWithRetry：事务里撞上死锁/连接断开这类"可重试错误"时自动重跑整个事务。
// 判断逻辑在 IsRetryable，MySQL 的 1213、PostgreSQL 的 40P01 都认。
func ExampleDB_RunTransactionWithRetry() {
	resetFake()
	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x", Retry: 2, RetryBackoff: time.Millisecond})
	defer d.Close()

	try := 0
	err := d.RunTransactionWithRetry(context.Background(), func(ctx context.Context, tx *Transaction) error {
		try++
		if try == 1 {
			return errors.New("Error 1213: Deadlock found when trying to get lock")
		}
		return nil
	})
	fmt.Println("结果:", err, "尝试次数:", try)
	fmt.Println("可重试:", IsRetryable(errors.New("Error 1213: Deadlock found")))

	// Output:
	// 结果: <nil> 尝试次数: 2
	// 可重试: true
}

// WithRetry：不是事务、只是想让这条语句在可重试错误时重来几遍。
func ExampleDB_WithRetry() {
	resetFake()
	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x", Retry: 2, RetryBackoff: time.Millisecond})
	defer d.Close()

	try := 0
	err := d.WithRetry(context.Background(), func(ctx context.Context) error {
		try++
		if try < 3 {
			return errors.New("driver: bad connection")
		}
		return nil
	})
	fmt.Println("结果:", err, "尝试次数:", try)

	// Output:
	// 结果: <nil> 尝试次数: 3
}

// Health：给 /healthz 这类探针用的，超时、统计一起看。
func ExampleDB_Health() {
	resetFake()
	d, _ := NewDB(Config{Driver: "fakedb", DSN: "x"})
	defer d.Close()

	fmt.Println(d.Health(context.Background()))
	st := d.Stats()
	fmt.Println(st.OpenConnections >= 0)

	// Output:
	// <nil>
	// true
}
