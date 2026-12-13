package db_test

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/testkit"
)

// NUMERIC ↔ big.Rat không mất chữ số (constitution V).
func TestDecimal_KhongMatChuSo(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	for _, s := range []string{"6", "0.64", "5.94", "0.000001", "123456789012345678901234567890.123456789", "-1.5"} {
		r, _ := new(big.Rat).SetString(s)
		var got db.Decimal
		if err := tx.QueryRow(ctx, "SELECT $1::numeric", db.Dec(r)).Scan(&got); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if !got.Valid || got.Rat.Cmp(r) != 0 {
			t.Fatalf("%s: got %v", s, got)
		}
	}
}

func TestDecimal_Null(t *testing.T) {
	tx := testkit.Tx(t)
	var got db.Decimal
	if err := tx.QueryRow(context.Background(), "SELECT $1::numeric", db.Dec(nil)).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Valid {
		t.Fatalf("muốn NULL, got %v", got.Rat)
	}
}

// Số không viết hết được dạng thập phân (1/6) bị từ chối, không làm tròn ngầm.
func TestDecimal_TuChoiSoKhongChinhXac(t *testing.T) {
	tx := testkit.Tx(t)
	var got db.Decimal
	err := tx.QueryRow(context.Background(), "SELECT $1::numeric", db.Dec(big.NewRat(1, 6))).Scan(&got)
	if err == nil {
		t.Fatal("muốn lỗi khi ghi 1/6")
	}
}

func TestWithTx_LoiThiRollback(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE t_withtx (x int)"); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err := db.WithTx(ctx, tx, func(inner pgx.Tx) error {
		if _, err := inner.Exec(ctx, "INSERT INTO t_withtx VALUES (1)"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	err = db.WithTx(ctx, tx, func(inner pgx.Tx) error {
		_, err := inner.Exec(ctx, "INSERT INTO t_withtx VALUES (2)")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM t_withtx").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("muốn 1 dòng (dòng 1 đã rollback), got %d", n)
	}
}
