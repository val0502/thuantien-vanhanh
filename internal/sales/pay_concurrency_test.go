package sales_test

import (
	"context"
	"testing"
	"time"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// 10.1 phần "lưu ở máy chủ": nháp ghi thật vào cơ sở dữ liệu, kết nối khác (máy khác) đọc lại vẫn còn.
func TestUS10_AC1_NhapLuuMayChu(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	d, err := sales.NewDraft(ctx, pool, staff, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sales.AddDraftLine(ctx, pool, staff, time.Now(), d.ID, sales.DraftLineAdd{ProductID: pid, Qty: units.MustDecimal("22")}); err != nil {
		t.Fatal(err)
	}
	other, err := pool.Acquire(ctx) // một kết nối khác hẳn, như máy khác mở trang
	if err != nil {
		t.Fatal(err)
	}
	defer other.Release()
	got, err := sales.GetDraft(ctx, other.Conn(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 1 || got.Lines[0].ProductCode != "SH-3X6-12" || got.OrderID != nil {
		t.Errorf("nháp đọc lại = %+v", got)
	}
}

// Hai người cùng thanh toán một nháp (giao dịch chồng lên nhau): chỉ một hóa đơn, cả hai nhận đúng hóa
// đơn đó (FR-073; data-model.md sale_drafts.order_id; tiêu chí 10.6 "bấm hai lần chỉ ra một hóa đơn").
func TestUS10_HaiNguoiCungThanhToan(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	d, err := sales.NewDraft(ctx, pool, staff, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	line, err := sales.AddDraftLine(ctx, pool, staff, time.Now(), d.ID, sales.DraftLineAdd{ProductID: pid, Qty: units.MustDecimal("1")})
	if err != nil {
		t.Fatal(err)
	}
	price := int64(500000)
	if err := sales.UpdateDraftLine(ctx, pool, staff, time.Now(), d.ID, line, sales.DraftLineEdit{Qty: units.MustDecimal("1"), Price: &price}); err != nil {
		t.Fatal(err)
	}

	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	first, err := sales.Pay(ctx, tx1, staff, time.Now(), d.ID, sales.Payment{Cash: 500000})
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		o   *sales.Order
		err error
	}
	second := make(chan result, 1)
	go func() {
		o, err := sales.Pay(ctx, pool, staff, time.Now(), d.ID, sales.Payment{Cash: 500000})
		second <- result{o, err}
	}()
	time.Sleep(300 * time.Millisecond) // để lần bấm thứ hai kịp đọc nháp trước khi lần một xong
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-second
	if r.err != nil || r.o == nil || r.o.ID != first.ID {
		t.Errorf("lần hai = %+v, %v; muốn đúng hóa đơn %d", r.o, r.err, first.ID)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sale_orders`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d hóa đơn, muốn 1", n)
	}
}
