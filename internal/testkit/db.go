// Package testkit giúp test chạy trên PostgreSQL thật (research R10): nối TEST_DATABASE_URL, chạy
// migration một lần, mỗi test một giao dịch rollback khi xong.
package testkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
		if poolErr = quietSchema(ctx, url); poolErr != nil {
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
	return schemaURL(ctx, url, name)
}

// schemaURL tạo (nếu chưa có) schema name và trả url đặt search_path vào đó.
func schemaURL(ctx context.Context, url, name string) (string, error) {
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

// IsolatedPool trả pool nối một schema mới, riêng cho test này, đã chạy migration; test xong thì xóa
// cả schema. Dùng cho test phải commit thật (hai giao dịch cùng lúc), để dữ liệu đã commit, nhất là
// nhật ký (chỉ thêm, không xóa được), không lọt sang các test khác của gói.
func IsolatedPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	Pool(t) // nạp .env, báo lỗi nếu thiếu TEST_DATABASE_URL
	ctx := context.Background()
	base := os.Getenv("TEST_DATABASE_URL")
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "t_rieng_" + hex.EncodeToString(b)
	url, err := schemaURL(ctx, base, name)
	if err != nil {
		t.Fatalf("schema riêng: %v", err)
	}
	t.Cleanup(func() {
		conn, err := pgx.Connect(ctx, base)
		if err != nil {
			t.Errorf("xóa schema %s: %v", name, err)
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, `DROP SCHEMA `+name+` CASCADE`); err != nil {
			t.Errorf("xóa schema %s: %v", name, err)
		}
	})
	if err := db.Migrate(ctx, url); err != nil {
		t.Fatalf("migration schema riêng: %v", err)
	}
	p, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("nối schema riêng: %v", err)
	}
	t.Cleanup(p.Close)
	return p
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

// quietSchema tắt autovacuum trên mọi bảng của schema test rồi dọn một lần (lúc này chưa test nào mở giao
// dịch). Lý do: test ghi trong giao dịch rồi hủy; autovacuum chạy giữa lúc một test giữ danh mục mẫu chưa
// commit sẽ ghi thống kê "N trang, 0 dòng", máy lập kế hoạch như bảng một dòng và câu tìm hàng chạy hàng
// phút (lỗi chỉ gặp khi chạy cả bộ, dò ra 23/12/2026). VACUUM mỗi lần mở cũng dọn dòng chết các lần trước.
func quietSchema(ctx context.Context, url string) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `SELECT quote_ident(relname) FROM pg_class
		WHERE relnamespace = current_schema()::regnamespace AND relkind = 'r'`)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, n := range names {
		if _, err := conn.Exec(ctx, "ALTER TABLE "+n+" SET (autovacuum_enabled = false, toast.autovacuum_enabled = false)"); err != nil {
			return err
		}
	}
	if len(names) > 0 {
		if _, err := conn.Exec(ctx, "VACUUM "+strings.Join(names, ", ")); err != nil {
			return err
		}
	}
	return nil
}
