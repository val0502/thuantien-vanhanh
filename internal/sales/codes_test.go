package sales

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/testkit"
)

// Mã chứng từ tăng dần, 6 chữ số (FR-015, FR-027, FR-040; research R6).
func TestNextCode_TangDan(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	for _, want := range []string{"BH000001", "BH000002"} {
		got, err := nextCode(ctx, tx, "BH")
		if err != nil || got != want {
			t.Fatalf("nextCode(BH) = %q, %v; muốn %s", got, err, want)
		}
	}
	if got, _ := nextCode(ctx, tx, "TN"); got != "TN000001" {
		t.Errorf("nextCode(TN) = %q, muốn TN000001 (mỗi tiền tố đếm riêng)", got)
	}
	if _, err := nextCode(ctx, tx, "XX"); err == nil {
		t.Error("tiền tố không có phải lỗi")
	}
	if _, err := tx.Exec(ctx, `UPDATE doc_counters SET last = 999999 WHERE prefix = 'TR'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := nextCode(ctx, tx, "TR"); got != "TR1000000" {
		t.Errorf("quá 999.999: %q, muốn TR1000000", got)
	}
}

// Hai người lưu cùng lúc không trùng mã; giao dịch hỏng không làm nhảy số.
func TestNextCode_SongSongVaHuy(t *testing.T) {
	pool := testkit.IsolatedPool(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	codes := make([]string, 8)
	errs := make([]error, 8)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
				c, err := nextCode(ctx, tx, "BH")
				codes[i] = c
				return err
			})
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for i, c := range codes {
		if errs[i] != nil {
			t.Fatalf("lấy mã song song: %v", errs[i])
		}
		if seen[c] {
			t.Fatalf("trùng mã %s", c)
		}
		seen[c] = true
	}
	for i := 1; i <= 8; i++ {
		if !seen[fmtCode("BH", int64(i))] {
			t.Errorf("thiếu %s (mã phải liền nhau): %v", fmtCode("BH", int64(i)), codes)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := nextCode(ctx, tx, "BH"); c != "BH000009" {
		t.Errorf("mã tiếp = %s, muốn BH000009", c)
	}
	_ = tx.Rollback(ctx)
	_ = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if c, _ := nextCode(ctx, tx, "BH"); c != "BH000009" {
			t.Errorf("sau giao dịch hỏng, mã = %s, muốn BH000009 (không nhảy số)", c)
		}
		return nil
	})
}
