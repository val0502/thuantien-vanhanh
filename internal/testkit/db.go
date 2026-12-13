// Package testkit giúp test chạy trên PostgreSQL thật (research R10): nối TEST_DATABASE_URL, chạy
// migration một lần, mỗi test một giao dịch rollback khi xong.
package testkit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"thuantien/internal/config"
	"thuantien/internal/db"
)

var (
	poolOnce sync.Once
	pool     *pgxpool.Pool
	poolErr  error
)

// Pool trả pool nối cơ sở dữ liệu test, đã chạy migration. Thiếu TEST_DATABASE_URL thì test báo lỗi
// (không tự bỏ qua).
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	poolOnce.Do(func() {
		if root, err := config.RepoRoot(); err == nil {
			_ = config.LoadDotEnv(filepath.Join(root, ".env"))
		}
		url := os.Getenv("TEST_DATABASE_URL")
		if url == "" {
			poolErr = errNoURL
			return
		}
		ctx := context.Background()
		// Mỗi gói test một schema riêng: các gói chạy song song không khóa chéo nhau.
		url, poolErr = packageSchema(ctx, url)
		if poolErr != nil {
			return
		}
		if poolErr = db.Migrate(ctx, url); poolErr != nil {
			return
		}
		pool, poolErr = db.Open(ctx, url)
	})
	if poolErr != nil {
		t.Fatalf("cơ sở dữ liệu test: %v", poolErr)
	}
	return pool
}

// packageSchema tạo (nếu chưa có) schema t_<tên thư mục gói> và trả url đặt search_path vào đó.
func packageSchema(ctx context.Context, url string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	name := "t_" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, strings.ToLower(filepath.Base(wd)))
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS `+name); err != nil {
		return "", err
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "search_path=" + name, nil
}

type testErr string

func (e testErr) Error() string { return string(e) }

const errNoURL = testErr("thiếu TEST_DATABASE_URL (đặt trong .env, xem specs/001-danh-muc-hang-hoa/quickstart.md)")

// Tx mở một giao dịch cho test; tự rollback khi test xong, nên test không để lại dữ liệu.
func Tx(t testing.TB) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := Pool(t).Begin(ctx)
	if err != nil {
		t.Fatalf("mở giao dịch test: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx
}
