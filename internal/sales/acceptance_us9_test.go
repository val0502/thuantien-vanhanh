package sales_test

import (
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/sales"
)

// Tiêu chí nghiệm thu câu chuyện 9, xem đơn (spec.md; FR-060, FR-061; BH-02).

func (f *fx) list(q sales.ListQuery) *sales.OrderList {
	f.t.Helper()
	l, err := sales.List(f.ctx, f.tx, q)
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func codes(l *sales.OrderList) []string {
	var out []string
	for _, r := range l.Rows {
		out = append(out, r.Code)
	}
	return out
}

func sameCodes(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// cancelBySQL hủy đơn bằng SQL (chức năng hủy làm ở câu chuyện 7) để có đơn trạng thái "đã hủy".
func (f *fx) cancelBySQL(id int64) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2,
		cancel_reason = 'khách đổi ý', cancel_refund = 0 WHERE id = $1`, id, f.owner.ID); err != nil {
		f.t.Fatal(err)
	}
}

// 9.1: tìm theo mã, khoảng ngày, người bán, trạng thái, mã hàng; mới nhất trước.
func TestUS9_AC1_TimDon(t *testing.T) {
	f := newFx(t)
	f.setPrice(f.product("TON-DASV-SLP-3D"), "mét", i64(85000), nil)
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }
	sh := func() sales.LineInput { return f.line("SH-3X6-12", "cây", "1") }
	ton := func() sales.LineInput { return f.line("TON-DASV-SLP-3D", "mét", "2") }
	f.now = day(15, 9)
	a := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{sh()}, Cash: 209000}) // BH000001 đủ
	f.now = day(16, 9)
	b := f.mustCreate(f.owner, sales.OrderInput{Lines: []sales.LineInput{ton()}}) // BH000002 nợ
	f.now = day(16, 15)
	c := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{sh(), ton()}, Cash: 379000}) // BH000003 đủ
	f.now = day(17, 9)
	d := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ton()}}) // BH000004 hủy
	f.cancelBySQL(d.ID)

	if l := f.list(sales.ListQuery{}); !sameCodes(codes(l), d.Code, c.Code, b.Code, a.Code) || l.Total != 4 {
		t.Errorf("tất cả = %v (%d), muốn mới nhất trước", codes(l), l.Total)
	}
	if l := f.list(sales.ListQuery{Code: "bh000002"}); !sameCodes(codes(l), b.Code) {
		t.Errorf("theo mã = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{From: day(16, 0), To: day(16, 0)}); !sameCodes(codes(l), c.Code, b.Code) {
		t.Errorf("ngày 16 = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{Seller: "chu_ban"}); !sameCodes(codes(l), b.Code) {
		t.Errorf("người bán chu_ban = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{Status: sales.StatusCompleted}); !sameCodes(codes(l), c.Code, b.Code, a.Code) {
		t.Errorf("hoàn thành = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{Status: sales.StatusCancelled}); !sameCodes(codes(l), d.Code) {
		t.Errorf("đã hủy = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{Status: sales.StatusDebt}); !sameCodes(codes(l), b.Code) {
		t.Errorf("còn nợ = %v (đơn hủy không còn nợ)", codes(l))
	}
	if l := f.list(sales.ListQuery{Product: "sh-3x6-12"}); !sameCodes(codes(l), c.Code, a.Code) {
		t.Errorf("mã hàng SH-3X6-12 = %v", codes(l))
	}
	if l := f.list(sales.ListQuery{Product: "TON-DASV-SLP-3D", Status: sales.StatusCompleted, Seller: "nv_ban"}); !sameCodes(codes(l), c.Code) {
		t.Errorf("kết hợp = %v", codes(l))
	}
	r := f.list(sales.ListQuery{Code: b.Code}).Rows[0]
	if r.ID != b.ID || r.Seller != "chu_ban" || !r.CreatedAt.Equal(day(16, 9)) || r.AmountDue != 170000 || r.Paid != 0 ||
		r.Debt != 170000 || r.Status != sales.StatusCompleted {
		t.Errorf("dòng %s = %+v", b.Code, r)
	}

	// Chia trang.
	l := f.list(sales.ListQuery{PageSize: 3})
	if len(l.Rows) != 3 || l.Total != 4 || l.Rows[0].Code != d.Code {
		t.Errorf("trang 1 = %v, tổng %d", codes(l), l.Total)
	}
	if l := f.list(sales.ListQuery{PageSize: 3, Page: 2}); !sameCodes(codes(l), a.Code) {
		t.Errorf("trang 2 = %v", codes(l))
	}
}

// 9.2: xem một đơn thấy đủ dòng, khoản trả, phiếu thu, phiếu trả, trạng thái, nhật ký.
func TestUS9_AC2_XemDon(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "2")}, Cash: 100000, Transfer: 50000})
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	// Phiếu trả (chức năng trả hàng làm ở câu chuyện 6): ghi bằng SQL để kiểm phần xem.
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO sale_returns (code, order_id, created_at, created_by, goods_amount, rounding_adj,
		fee_pct, fee_amount, refund_total, applied_to_debt) VALUES ('TR000001', $1, $2, $3, 50000, 0, 0, 0, 50000, 50000)`,
		o.ID, f.now, f.staff.ID); err != nil {
		t.Fatal(err)
	}
	got := f.get(o.ID)
	if len(got.Lines) != 1 || got.PaidCash != 100000 || got.PaidTransfer != 50000 || got.Status != sales.StatusCompleted {
		t.Errorf("đơn = %d dòng, %d + %d, %s", len(got.Lines), got.PaidCash, got.PaidTransfer, got.Status)
	}
	if len(got.Receipts) != 1 || got.Receipts[0].CreatedByName != "chu_ban" {
		t.Errorf("phiếu thu = %+v", got.Receipts)
	}
	if len(got.Returns) != 1 || got.Returns[0].Code != "TR000001" || got.Returns[0].RefundTotal != 50000 ||
		got.Returns[0].AppliedToDebt != 50000 || got.Returns[0].CreatedByName != "nv_ban" {
		t.Errorf("phiếu trả = %+v", got.Returns)
	}
	// 418.000 − 150.000 − 100.000 − 50.000 = 118.000.
	if got.Debt != 118000 {
		t.Errorf("còn nợ = %d, muốn 118.000", got.Debt)
	}
	// Nhật ký: lưu đơn (nhân viên), rồi phiếu thu (chủ), cũ trước.
	if len(got.Log) != 2 || got.Log[0].Action != audit.Create || got.Log[0].ActorName != "nv_ban" || got.Log[1].ActorName != "chu_ban" {
		t.Errorf("nhật ký = %+v", got.Log)
	}
}
