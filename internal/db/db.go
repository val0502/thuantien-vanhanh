// Package db nối PostgreSQL, chạy giao dịch, chạy migration và đổi NUMERIC ↔ big.Rat.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Conn là thứ chạy được SQL và mở được giao dịch. *pgxpool.Pool và pgx.Tx đều đáp ứng; Begin trên
// một pgx.Tx tạo savepoint, nên test bọc mọi thứ trong một giao dịch rồi rollback.
type Conn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Open mở pool kết nối và thử ping.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("mở kết nối cơ sở dữ liệu: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("không nối được cơ sở dữ liệu: %w", err)
	}
	return pool, nil
}

// WithTx chạy fn trong một giao dịch: fn trả lỗi (hoặc panic) thì rollback, không thì commit.
func WithTx(ctx context.Context, c Conn, fn func(tx pgx.Tx) error) (err error) {
	tx, err := c.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
