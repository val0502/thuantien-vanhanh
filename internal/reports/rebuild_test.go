package reports_test

import (
	"strings"
	"testing"

	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// specs/010-bao-cao T13, T015 [QT-03]: sửa tay một dòng report_sales → Check báo đúng chỗ lệch (không sửa gì);
// Rebuild tính lại từ chứng từ gốc → Check hết lệch, số như cũ.
func TestQT10_TinhLaiBaoCao(t *testing.T) {
	f := newFx(t)
	f.sellAt(day(5, 9, 0), f.owner, 2, 100000, 30000)
	f.sellAt(day(6, 9, 0), f.owner, 3, 100000, 30000)
	if diff, err := reports.Check(f.ctx, f.tx); err != nil || len(diff) != 0 {
		t.Fatalf("chưa sửa mà lệch: %v %v", diff, err)
	}
	var order int64
	if err := f.tx.QueryRow(f.ctx, `UPDATE report_sales SET revenue = revenue + 1 WHERE id = (SELECT min(id) FROM report_sales)
		RETURNING order_id`).Scan(&order); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `DELETE FROM report_charges`); err != nil {
		t.Fatal(err)
	}
	diff, err := reports.Check(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff) != 1 || !strings.Contains(diff[0], "report_sales") || !strings.Contains(diff[0], "đơn "+itoa(order)) {
		t.Errorf("chỗ lệch: %q", diff)
	}
	var rev int64
	f.tx.QueryRow(f.ctx, `SELECT sum(revenue) FROM report_sales`).Scan(&rev)
	if rev != 500001 {
		t.Errorf("Check đã sửa số (%d), chỉ được báo", rev)
	}
	if err := reports.Rebuild(f.ctx, f.tx); err != nil {
		t.Fatal(err)
	}
	if diff, err := reports.Check(f.ctx, f.tx); err != nil || len(diff) != 0 {
		t.Errorf("tính lại rồi vẫn lệch: %v %v", diff, err)
	}
	f.tx.QueryRow(f.ctx, `SELECT sum(revenue) FROM report_sales`).Scan(&rev)
	if rev != 500000 {
		t.Errorf("sau tính lại doanh thu %d", rev)
	}
}

// Review 010: phiếu đổi hàng (trả một món, lấy món mới, trả thêm tiền) rồi hủy một đơn khác: số do trigger giữ khớp
// số tính lại từ chứng từ (Check không lệch); dòng hàng mới nằm ở ngày phiếu đổi.
func TestQT10_TinhLaiBaoCao_DoiHang(t *testing.T) {
	f := newFx(t)
	o := f.sellAt(day(5, 9, 0), f.owner, 3, 100000, 30000)
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, day(7, 10, 0), o.ID, sales.ReturnInput{
		Lines:    []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}},
		NewLines: []sales.LineInput{{ProductID: f.pb, Qty: units.MustDecimal("2"), Price: price(80000)}},
		Cash:     60000}); err != nil {
		t.Fatal(err)
	}
	gone := f.sellAt(day(6, 9, 0), f.owner, 1, 100000, 30000)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, day(8, 9, 0), gone.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if diff, err := reports.Check(f.ctx, f.tx); err != nil || len(diff) != 0 {
		t.Errorf("trigger lệch tính lại: %v %v", diff, err)
	}
	var newRev int64
	if err := f.tx.QueryRow(f.ctx, `SELECT coalesce(sum(revenue), 0) FROM report_sales WHERE product_id = $1 AND day = '2026-12-07'`, f.pb).Scan(&newRev); err != nil {
		t.Fatal(err)
	}
	if newRev != 160000 {
		t.Errorf("hàng mới của phiếu đổi ngày 7/12: %d, muốn 160000", newRev)
	}
}
