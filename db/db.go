// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

// Package db 是一层很薄的数据库访问封装：
// 连接池参数、上下文超时、结构体扫描、事务、重试、健康检查。
// 它不是 ORM，也不生成SQL：SQL 仍然手写，这里只负责把 database/sql 用得不容易出错。
//
// 用法：
//
//	import (
//		_ "github.com/jackc/pgx/v5/stdlib"   // 或 go-sql-driver/mysql、modernc.org/sqlite
//		"github.com/idcsource/insight00-lib/db"
//	)
//
//	d, err := db.NewDBPing(ctx, db.Config{Driver: "pgx", DSN: dsn, MaxOpenConns: 20})
//	defer d.Close()
//
//	type User struct {
//		ID   int64  `db:"id"`
//		Name string `db:"name"`
//	}
//	var users []User
//	err = d.Select(ctx, &users, "select id, name from users where age > $1", 18)
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Config 连接配置。
//
// 带 json/yaml tag，所以既能手写构造，也能直接从一个配置节点读出来：
//
//	var dbconf db.Config
//	conf.GetStruct("database", &dbconf)   // jconf / yconf 都适用
//
// 时长字段（ConnMaxLifetime 等）单位是纳秒，写 10 秒就是 10000000000；
// 配置里不方便写长数字的话，读完再在代码里覆盖成 time.Second 的倍数。
type Config struct {
	Driver          string        `json:"driver" yaml:"driver"`                         // 驱动名，如 pgx / mysql / sqlite
	DSN             string        `json:"dsn" yaml:"dsn"`                               // 连接串
	MaxOpenConns    int           `json:"max_open_conns" yaml:"max_open_conns"`         // 最大连接数，0 表示用默认值
	MaxIdleConns    int           `json:"max_idle_conns" yaml:"max_idle_conns"`         // 最大空闲连接数，0 表示跟 MaxOpenConns 一样
	ConnMaxLifetime time.Duration `json:"conn_max_lifetime" yaml:"conn_max_lifetime"`   // 连接最长存活时间，纳秒
	ConnMaxIdleTime time.Duration `json:"conn_max_idle_time" yaml:"conn_max_idle_time"` // 连接最长空闲时间，纳秒
	QueryTimeout    time.Duration `json:"query_timeout" yaml:"query_timeout"`           // 单条语句默认超时，0 表示不限
	PingTimeout     time.Duration `json:"ping_timeout" yaml:"ping_timeout"`             // 连接检查超时
	Retry           int           `json:"retry" yaml:"retry"`                           // 可重试错误的额外重试次数
	RetryBackoff    time.Duration `json:"retry_backoff" yaml:"retry_backoff"`           // 重试基础间隔（指数退避），纳秒
}

const (
	defaultMaxOpenConns    = 20
	defaultConnMaxLifetime = 30 * time.Minute
	defaultConnMaxIdleTime = 5 * time.Minute
	defaultQueryTimeout    = 10 * time.Second
	defaultPingTimeout     = 5 * time.Second
	defaultRetryBackoff    = 50 * time.Millisecond
)

// DefaultConfig 用默认参数生成配置
func DefaultConfig(driver, dsn string) Config {
	return Config{
		Driver:          driver,
		DSN:             dsn,
		MaxOpenConns:    defaultMaxOpenConns,
		MaxIdleConns:    defaultMaxOpenConns / 2,
		ConnMaxLifetime: defaultConnMaxLifetime,
		ConnMaxIdleTime: defaultConnMaxIdleTime,
		QueryTimeout:    defaultQueryTimeout,
		PingTimeout:     defaultPingTimeout,
		Retry:           2,
		RetryBackoff:    defaultRetryBackoff,
	}
}

// Validate 检查必填项
func (c Config) Validate() error {
	if c.Driver == "" {
		return errors.New("db: Driver 不能为空")
	}
	if c.DSN == "" {
		return errors.New("db: DSN 不能为空")
	}
	return nil
}

// normalize 把零值补成默认值
func (c Config) normalize() Config {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = defaultMaxOpenConns
	}
	if c.MaxIdleConns < 0 {
		c.MaxIdleConns = 0
	}
	if c.MaxIdleConns == 0 {
		c.MaxIdleConns = c.MaxOpenConns
	}
	if c.MaxIdleConns > c.MaxOpenConns {
		c.MaxIdleConns = c.MaxOpenConns
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = defaultConnMaxLifetime
	}
	if c.ConnMaxIdleTime <= 0 {
		c.ConnMaxIdleTime = defaultConnMaxIdleTime
	}
	if c.QueryTimeout <= 0 {
		c.QueryTimeout = defaultQueryTimeout
	}
	if c.PingTimeout <= 0 {
		c.PingTimeout = defaultPingTimeout
	}
	if c.Retry < 0 {
		c.Retry = 0
	}
	if c.RetryBackoff <= 0 {
		c.RetryBackoff = defaultRetryBackoff
	}
	return c
}

// DB 数据库连接
type DB struct {
	db  *sql.DB
	cfg Config
}

// Open 按配置打开数据库（不会主动 Ping）
func NewDB(cfg Config) (*DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg = cfg.normalize()
	raw, err := sql.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("db: 打开 %s 失败: %w", cfg.Driver, err)
	}
	raw.SetMaxOpenConns(cfg.MaxOpenConns)
	raw.SetMaxIdleConns(cfg.MaxIdleConns)
	raw.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	raw.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	return &DB{db: raw, cfg: cfg}, nil
}

// OpenPing 打开并做一次连通性检查，失败会关闭连接。
// 启动时用它，可以避免"服务起来了但数据库连不上"。
func NewDBPing(ctx context.Context, cfg Config) (*DB, error) {
	d, err := NewDB(cfg)
	if err != nil {
		return nil, err
	}
	if err = d.Ping(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Config 返回生效的配置（已补默认值）
func (d *DB) Config() Config {
	return d.cfg
}

// Unwrap 取出底层 *sql.DB，需要特殊操作时用
func (d *DB) Unwrap() *sql.DB {
	return d.db
}

// Close 关闭连接池
func (d *DB) Close() error {
	if d.db == nil {
		return nil
	}
	return d.db.Close()
}

// Ping 连接检查
func (d *DB) Ping(ctx context.Context) error {
	if d.db == nil {
		return errors.New("db: 连接未初始化")
	}
	ctx, cancel := context.WithTimeout(ctx, d.cfg.PingTimeout)
	defer cancel()
	if err := d.db.PingContext(ctx); err != nil {
		return fmt.Errorf("db: 连接检查失败: %w", err)
	}
	return nil
}

// Stats 连接池统计，接监控时用
func (d *DB) Stats() sql.DBStats {
	return d.db.Stats()
}

// Health 健康检查，给 /healthz 用
func (d *DB) Health(ctx context.Context) error {
	return d.Ping(ctx)
}

// withTimeout 给每条语句套默认超时，调用方自己的 deadline 更早时会被保留
func (d *DB) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if d.cfg.QueryTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d.cfg.QueryTimeout {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d.cfg.QueryTimeout)
}

// Exec 执行一条语句
func (d *DB) Exec(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	ctx, cancel := d.withTimeout(ctx)
	defer cancel()
	res, err := d.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("db: 执行失败: %w", err)
	}
	return res, nil
}

// ExecAffected 执行并返回影响行数
func (d *DB) ExecAffected(ctx context.Context, query string, args ...interface{}) (int64, error) {
	res, err := d.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db: 取影响行数失败: %w", err)
	}
	return n, nil
}

// Rows 查询结果。
// 它包了一层 context 的 cancel：Close 时才取消超时定时器，
// 否则 defer cancel() 会把还没读完的 rows 直接掐断。
type Rows struct {
	*sql.Rows
	cancel context.CancelFunc
}

// Close 关闭结果集并释放超时定时器
func (r *Rows) Close() error {
	err := r.Rows.Close()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	return err
}

// Query 查询，返回的 rows 必须由调用方关闭
func (d *DB) Query(ctx context.Context, query string, args ...interface{}) (*Rows, error) {
	qctx, cancel := d.withTimeout(ctx)
	rows, err := d.db.QueryContext(qctx, query, args...)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("db: 查询失败: %w", err)
	}
	return &Rows{Rows: rows, cancel: cancel}, nil
}

// Get 查询一行并扫描到 dest（dest 必须是结构体指针）
func (d *DB) Get(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	rows, err := d.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	return scanOne(rows.Rows, dest)
}

// Select 查询多行并扫描到 dest（dest 必须是 *[]T 或 *[]*T）
func (d *DB) Select(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	rows, err := d.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	return scanAll(rows.Rows, dest)
}

// Transaction 事务对象
type Transaction struct {
	tx  *sql.Tx
	cfg Config
}

// RunTransaction 在一个事务里执行 fn：
// fn 返回 nil 则提交，返回错误则回滚；fn 里 panic 会先回滚再把 panic 抛出去。
func (d *DB) RunTransaction(ctx context.Context, fn func(ctx context.Context, tx *Transaction) error) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return errors.New("db: 事务函数不能为 nil")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sqlTx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("db: 开启事务失败: %w", err)
	}
	tx := &Transaction{tx: sqlTx, cfg: d.cfg}
	committed := false
	defer func() {
		if r := recover(); r != nil {
			_ = sqlTx.Rollback()
			panic(r)
		}
		if committed == false {
			_ = sqlTx.Rollback()
		}
	}()

	if err = fn(ctx, tx); err != nil {
		return err
	}
	if err = sqlTx.Commit(); err != nil {
		return fmt.Errorf("db: 提交事务失败: %w", err)
	}
	committed = true
	return nil
}

// RunTransactionWithRetry 带重试的事务，只有可重试错误（死锁、序列化冲突等）才会重跑整个事务
func (d *DB) RunTransactionWithRetry(ctx context.Context, fn func(ctx context.Context, tx *Transaction) error) error {
	var last error
	for i := 0; i <= d.cfg.Retry; i++ {
		err := d.RunTransaction(ctx, fn)
		if err == nil {
			return nil
		}
		last = err
		if IsRetryable(err) == false {
			return err
		}
		if e := sleepBackoff(ctx, d.cfg.RetryBackoff, i); e != nil {
			return fmt.Errorf("db: 等待重试被取消: %w (最后一次错误: %v)", e, last)
		}
	}
	return last
}

// transactionWithTimeout 事务内的单条语句也要有超时，否则一条卡住的 SQL 会一直占着锁
func transactionWithTimeout(ctx context.Context, cfg Config) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.QueryTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= cfg.QueryTimeout {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, cfg.QueryTimeout)
}

// Exec 在事务里执行
func (t *Transaction) Exec(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ectx, cancel := transactionWithTimeout(ctx, t.cfg)
	defer cancel()
	res, err := t.tx.ExecContext(ectx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("db[tx]: 执行失败: %w", err)
	}
	return res, nil
}

// ExecAffected 在事务里执行并返回影响行数
func (t *Transaction) ExecAffected(ctx context.Context, query string, args ...interface{}) (int64, error) {
	res, err := t.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("db[tx]: 取影响行数失败: %w", err)
	}
	return n, nil
}

// Query 在事务里查询
func (t *Transaction) Query(ctx context.Context, query string, args ...interface{}) (*Rows, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	qctx, cancel := transactionWithTimeout(ctx, t.cfg)
	rows, err := t.tx.QueryContext(qctx, query, args...)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("db[tx]: 查询失败: %w", err)
	}
	return &Rows{Rows: rows, cancel: cancel}, nil
}

// Get 在事务里查询一行
func (t *Transaction) Get(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	rows, err := t.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	return scanOne(rows.Rows, dest)
}

// Select 在事务里查询多行
func (t *Transaction) Select(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	rows, err := t.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	return scanAll(rows.Rows, dest)
}
