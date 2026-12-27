package testkit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

var (
	sampleOnce sync.Once
	samplePool *pgxpool.Pool
	sampleErr  error
)

// SampleTx mở một giao dịch (rollback khi test xong) trên cơ sở dữ liệu đã nạp sẵn danh mục mẫu thật
// (LoadSample). Danh mục nạp một lần vào schema t_<gói>_mau và giữ lại giữa các lần chạy; file mẫu
// (kết quả chuyển KiotViet) đổi thì xóa schema, nạp lại. Dùng cho test nghiệm thu cần nhiều hàng
// thật: nạp mỗi test mất khoảng 9 giây.
func SampleTx(t testing.TB) pgx.Tx {
	t.Helper()
	Pool(t) // nạp .env, kiểm TEST_DATABASE_URL
	sampleOnce.Do(func() { samplePool, sampleErr = openSample(t) })
	if sampleErr != nil {
		t.Fatalf("danh mục mẫu: %v", sampleErr)
	}
	ctx := context.Background()
	tx, err := samplePool.Begin(ctx)
	if err != nil {
		t.Fatalf("mở giao dịch test: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx
}

func openSample(t testing.TB) (*pgxpool.Pool, error) {
	ctx := context.Background()
	base := os.Getenv("TEST_DATABASE_URL")
	pkgURL, err := packageSchema(ctx, base)
	if err != nil {
		return nil, err
	}
	name := pkgURL[strings.LastIndex(pkgURL, "search_path=")+len("search_path="):] + "_mau"
	sum := sha256.Sum256(SampleFile(t))
	want := hex.EncodeToString(sum[:])

	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	var have string
	_ = conn.QueryRow(ctx, `SELECT hash FROM `+name+`.sample_loaded`).Scan(&have) // chưa có bảng: nạp
	if have == want {
		url, err := schemaURL(ctx, base, name)
		if err != nil {
			return nil, err
		}
		if err := db.Migrate(ctx, url); err != nil {
			return nil, err
		}
		return db.Open(ctx, url)
	}
	if _, err := conn.Exec(ctx, `DROP SCHEMA IF EXISTS `+name+` CASCADE`); err != nil {
		return nil, err
	}
	url, err := schemaURL(ctx, base, name)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, url); err != nil {
		return nil, err
	}
	p, err := db.Open(ctx, url)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, p, func(tx pgx.Tx) error {
		u, err := auth.CreateUser(ctx, tx, "nap_mau", "mat-khau-nap-mau-1", auth.RoleDirector)
		if err != nil {
			return err
		}
		LoadSample(t, tx, catalog.Op{ActorID: u.ID})
		if _, err := tx.Exec(ctx, `CREATE TABLE sample_loaded (hash TEXT NOT NULL)`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO sample_loaded VALUES ($1)`, want)
		return err
	})
	if err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}
