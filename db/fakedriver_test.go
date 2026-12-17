package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"time"
)

// 一个最小可用的数据库驱动，用来在没装任何真实数据库时测试这一层封装。
// 测试通过 setFake 指定某个 SQL 的执行结果。

type fakeScript struct {
	cols      []string
	rows      [][]driver.Value
	execRows  int64
	queryErr  error
	execErr   error
	beginErr  error
	commitErr error
	errTimes  int           // 前 errTimes 次调用返回错误
	delay     time.Duration // 模拟慢查询

	used int
}

type fakePlan struct {
	mu       sync.Mutex
	scripts  map[string]*fakeScript
	begins   int
	commits  int
	rollback int
	pingErr  error
}

var fake = &fakePlan{scripts: make(map[string]*fakeScript)}

func setFake(query string, s *fakeScript) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.scripts[query] = s
}

func resetFake() {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.scripts = make(map[string]*fakeScript)
	fake.begins, fake.commits, fake.rollback = 0, 0, 0
	fake.pingErr = nil
}

func counts() (begins, commits, rollbacks int) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.begins, fake.commits, fake.rollback
}

func scriptOf(q string) *fakeScript {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.scripts[q]
}

func init() {
	sql.Register("fakedb", fakeDriver{})
}

type fakeDriver struct{}

func (fakeDriver) Open(name string) (driver.Conn, error) { return &fakeConn{}, nil }

type fakeConn struct{}

func (fakeConn) Prepare(q string) (driver.Stmt, error) { return &fakeStmt{q: q}, nil }
func (fakeConn) Close() error                          { return nil }
func (fakeConn) Ping(ctx context.Context) error {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.pingErr
}

func (fakeConn) Begin() (driver.Tx, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.begins++
	return fakeTx{}, nil
}

type fakeTx struct{}

func (fakeTx) Commit() error {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.commits++
	return nil
}

func (fakeTx) Rollback() error {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.rollback++
	return nil
}

type fakeStmt struct{ q string }

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	sc := scriptOf(s.q)
	if sc == nil {
		return fakeResult{}, nil
	}
	fake.mu.Lock()
	sc.used++
	used := sc.used
	delay := sc.delay
	err := sc.execErr
	rows := sc.execRows
	times := sc.errTimes
	fake.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if err != nil && used <= times {
		return nil, err
	}
	return fakeResult{rows: rows}, nil
}

func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	sc := scriptOf(s.q)
	if sc == nil {
		return nil, errors.New("fakedb: 没有为这条语句设置结果")
	}
	fake.mu.Lock()
	sc.used++
	used := sc.used
	delay := sc.delay
	err := sc.queryErr
	times := sc.errTimes
	cols := append([]string(nil), sc.cols...)
	data := make([][]driver.Value, len(sc.rows))
	for i := range sc.rows {
		data[i] = append([]driver.Value(nil), sc.rows[i]...)
	}
	fake.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if err != nil && used <= times {
		return nil, err
	}
	return &fakeRows{cols: cols, data: data}, nil
}

type fakeResult struct{ rows int64 }

func (r fakeResult) LastInsertId() (int64, error) { return 1, nil }
func (r fakeResult) RowsAffected() (int64, error) { return r.rows, nil }

type fakeRows struct {
	cols []string
	data [][]driver.Value
	i    int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.i >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.i])
	r.i++
	return nil
}
