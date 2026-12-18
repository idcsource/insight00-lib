# Package db
一层很薄的数据库访问封装：连接池参数、上下文超时、结构体扫描、事务、重试、健康检查。

它不是 ORM，也不生成 SQL —— SQL 仍然手写，这里只负责把 `database/sql` 用得不容易出错。

## 用法

驱动自己引，例如 PostgreSQL 用 `pgx/v5/stdlib`，MySQL 用 `go-sql-driver/mysql`，SQLite 用 `modernc.org/sqlite`：

```go
import (
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/idcsource/insight00-lib/db"
)

d, err := db.NewDBPing(ctx, db.Config{
	Driver:       "pgx",
	DSN:          "postgres://user:pass@127.0.0.1:5432/app?sslmode=disable",
	MaxOpenConns: 20,
	MaxIdleConns: 10,
	QueryTimeout: 10 * time.Second,
	Retry:        2,
})
defer d.Close()
```

配置也可以直接从 jconf 读出来：

```go
var dbconf db.Config
conf.GetStruct("database", &dbconf)
d, err := db.NewDBPing(ctx, dbconf)
```

## 查询

```go
type User struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

var users []User
err := d.Select(ctx, &users, `select id, name, created_at from users where age > $1`, 18)

var one User
err = d.Get(ctx, &one, `select id, name, created_at from users where id = $1`, 7)
if errors.Is(err, sql.ErrNoRows) { /* 没查到 */ }
```

扫描规则：

- 列名与 `db` tag 忽略大小写匹配，没写 tag 时用字段名
- 多余的列直接忽略，缺的列留零值
- 支持 `int/uint/float/bool/string/[]byte/time.Time` 之间的常见转换（例如数据库返回字符串 `"42"` 也能塞进 `int64`）
- 字段实现了 `sql.Scanner` 时优先交给它
- 支持匿名嵌入结构体

## 事务

```go
err := d.RunTransaction(ctx, func(ctx context.Context, tx *db.Transaction) error {
	if _, err := tx.Exec(ctx, `update account set balance = balance - $1 where id = $2`, 100, 1); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update account set balance = balance + $1 where id = $2`, 100, 2)
	return err
})
```

`fn` 返回 nil 提交，返回错误回滚，panic 会先回滚再把 panic 抛出去。
`RunTransactionWithRetry` 只在"死锁/锁等待超时/序列化冲突/连接断开"这类可重试错误上重跑整个事务。

## 其它

- `Exec` / `ExecAffected` / `Query`：都带默认超时（`QueryTimeout`）
- `Query` 返回 `*db.Rows`，**必须 Close**：它在 Close 时才放掉超时定时器
- `Ping` / `Health`：给启动检查和 `/healthz` 用
- `Stats`：连接池指标，接 Prometheus 时用
- `IsRetryable` / `WithRetry`：自己包逻辑时可以用

## 可运行示例

示例用测试里那个假驱动（`"fakedb"`）代替真实数据库，所以不装 PostgreSQL/MySQL 也能跑；
换真库只改 `Driver` 和 `DSN`。

| 示例 | 演示什么 |
| --- | --- |
| `ExampleNewDBPing` | 建池并真连一次，看归一化后的配置 |
| `ExampleDB_Select` | 多行扫描，列多列少都不怕 |
| `ExampleDB_Get` | 单行查询与 `sql.ErrNoRows` 判断 |
| `ExampleDB_ExecAffected` | 写语句拿影响行数 |
| `ExampleDB_RunTransaction` | 提交 / 回滚 / 回滚后错误原样抛出 |
| `ExampleDB_RunTransactionWithRetry` | 死锁错误自动重跑整个事务 |
| `ExampleDB_WithRetry` | 非事务语句的重试 |
| `ExampleDB_Health` | 探针用的 Health 与连接池统计 |

```bash
go test -run Example -v ./db
```

## 配置节点

`Config` 带 `json` / `yaml` tag，可以直接从配置文件的 `database` 节点读出来（`jconf`、`yconf` 都适用）：

```json
{
	"driver": "pgx",
	"dsn": "postgres://app:pass@127.0.0.1:5432/app?sslmode=disable",
	"max_open_conns": 20,
	"max_idle_conns": 10,
	"conn_max_lifetime": 1800000000000,
	"query_timeout": 10000000000,
	"ping_timeout": 5000000000,
	"retry": 2,
	"retry_backoff": 50000000
}
```

| 键 | 类型 | 说明 |
| --- | --- | --- |
| `driver` | string | `pgx` / `mysql` / `sqlite`，要和 `sql.Register` 的名字一致 |
| `dsn` | string | 连接串，各驱动自己的格式 |
| `max_open_conns` | int | 最大连接数，0 用默认（20） |
| `max_idle_conns` | int | 最大空闲连接数，0 表示跟 `max_open_conns` 一样 |
| `conn_max_lifetime` | int | 连接最长存活时间，**纳秒** |
| `conn_max_idle_time` | int | 连接最长空闲时间，**纳秒** |
| `query_timeout` | int | 单条语句默认超时，**纳秒**，0 表示不限 |
| `ping_timeout` | int | 连接检查超时，**纳秒** |
| `retry` | int | 可重试错误的额外重试次数 |
| `retry_backoff` | int | 重试基础间隔，**纳秒**，实际按指数退避 |

> 时长字段是 `time.Duration`，JSON 里只能写纳秒整数。嫌长数字难读，就在 `GetStruct` 之后覆盖：
> `dbconf.QueryTimeout = 10 * time.Second`。
