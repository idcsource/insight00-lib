// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package db

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"time"
)

// retryableTexts 各数据库里"重试有意义"的错误特征。
// 这里不针对某个驱动写死类型，方便 pgx / mysql / sqlite 都能用。
var retryableTexts = []string{
	"deadlock",              // MySQL/PostgreSQL 死锁
	"lock wait timeout",     // MySQL 锁等待超时
	"serialization failure", // PostgreSQL 序列化冲突
	"could not serialize",
	"database is locked", // SQLite
	"database table is locked",
	"server has gone away", // MySQL 连接被服务端断开
	"connection reset",     // 连接被重置
	"connection refused",   // 连接被拒
	"broken pipe",          // 写已断开的连接
	"bad connection",       // 连接不可用
	"too many connections", // 连接数打满
	"try restarting transaction",
}

// IsRetryable 判断错误是否值得重试（死锁、连接断开、锁冲突这类）
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, driver.ErrBadConn) {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		// 超时是调用方自己放弃的，重试没有意义
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, one := range retryableTexts {
		if strings.Contains(msg, one) {
			return true
		}
	}
	return false
}

// WithRetry 对可重试的错误按指数退避重试，最多 Retry 次
func (d *DB) WithRetry(ctx context.Context, fn func(ctx context.Context) error) error {
	var last error
	for i := 0; i <= d.cfg.Retry; i++ {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				if last != nil {
					return last
				}
				return err
			}
		}
		err := fn(ctx)
		if err == nil {
			return nil
		}
		last = err
		if IsRetryable(err) == false {
			return err
		}
		if e := sleepBackoff(ctx, d.cfg.RetryBackoff, i); e != nil {
			return last
		}
	}
	return last
}

// sleepBackoff 指数退避：base, 2*base, 4*base……上限 2s
func sleepBackoff(ctx context.Context, base time.Duration, attempt int) error {
	d := base << attempt
	if d > 2*time.Second || d <= 0 {
		d = 2 * time.Second
	}
	if ctx == nil {
		time.Sleep(d)
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
