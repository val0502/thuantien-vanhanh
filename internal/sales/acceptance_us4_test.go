package sales_test

import (
	"errors"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/sales"
)

// Tiêu chí nghiệm thu câu chuyện 4, thu tiền và bán nợ (spec.md; FR-025–FR-029; research R7; BH-02).

// due1284500 là đơn khách cần trả 1.284.500 (như tiêu chí 2.5) với khoản trả cash, transfer.
func due1284500(f *fx, cash, transfer int64) sales.OrderInput {
	ln := f.line("TON-DASV-SLP-3D", "mét", "1")
	ln.Price = i64(1234567)
	return sales.OrderInput{Lines: []sales.LineInput{ln}, Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}},
		Cash: cash, Transfer: transfer}
}

func (f *fx) debts(from, to time.Time) *sales.DebtList {
	f.t.Helper()
	l, err := sales.Debts(f.ctx, f.tx, sales.DebtFilter{From: from, To: to})
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func findDebt(l *sales.DebtList, code string) *sales.DebtRow {
	for i := range l.Rows {
		if l.Rows[i].Code == code {
			return &l.Rows[i]
		}
	}
	return nil
}

// 4.1: cần trả 1.284.500, đưa 1.300.000 tiền mặt → đã trả 1.284.500 tiền mặt, thối 15.500, nợ 0.
func TestUS4_AC1_TienThoi(t *testing.T) {
	f := newFx(t)
	f.round100()
	o := f.mustCreate(f.staff, due1284500(f, 1300000, 0))
	got := f.get(o.ID)
	if got.AmountDue != 1284500 || got.PaidCash != 1284500 || got.PaidTransfer != 0 || got.CashGiven != 1300000 ||
		got.ChangeGiven != 15500 || got.Debt != 0 {
		t.Errorf("đơn = cần trả %d, tiền mặt %d, chuyển khoản %d, khách đưa %d, thối %d, nợ %d; muốn 1.284.500, 1.284.500, 0, 1.300.000, 15.500, 0",
			got.AmountDue, got.PaidCash, got.PaidTransfer, got.CashGiven, got.ChangeGiven, got.Debt)
	}
	if got.PaymentMethod() != sales.PayCash {
		t.Errorf("hình thức = %q, muốn %q", got.PaymentMethod(), sales.PayCash)
	}
}

// 4.2: 1.000.000 tiền mặt + 284.500 chuyển khoản → hỗn hợp, từng khoản đúng, nợ 0.
func TestUS4_AC2_HonHop(t *testing.T) {
	f := newFx(t)
	f.round100()
	o := f.mustCreate(f.staff, due1284500(f, 1000000, 284500))
	got := f.get(o.ID)
	if got.PaidCash != 1000000 || got.PaidTransfer != 284500 || got.ChangeGiven != 0 || got.Debt != 0 {
		t.Errorf("đơn = tiền mặt %d, chuyển khoản %d, thối %d, nợ %d; muốn 1.000.000, 284.500, 0, 0",
			got.PaidCash, got.PaidTransfer, got.ChangeGiven, got.Debt)
	}
	if got.PaymentMethod() != sales.PayMixed {
		t.Errorf("hình thức = %q, muốn %q", got.PaymentMethod(), sales.PayMixed)
	}
	// Tiền mặt dư khi có chuyển khoản: phần dư là tiền thối.
	o2 := f.mustCreate(f.staff, due1284500(f, 1100000, 284500))
	if g := f.get(o2.ID); g.PaidCash != 1000000 || g.ChangeGiven != 100000 || g.Debt != 0 {
		t.Errorf("hỗn hợp dư tiền mặt: tiền mặt %d, thối %d, nợ %d; muốn 1.000.000, 100.000, 0", g.PaidCash, g.ChangeGiven, g.Debt)
	}
	o3 := f.mustCreate(f.staff, due1284500(f, 0, 1284500))
	if g := f.get(o3.ID); g.PaymentMethod() != sales.PayTransfer || g.PaidTransfer != 1284500 || g.Debt != 0 {
		t.Errorf("chỉ chuyển khoản: %q, %d, nợ %d", g.PaymentMethod(), g.PaidTransfer, g.Debt)
	}
}

// 4.3: chuyển khoản nhiều hơn số cần trả: không lưu được, không ghi gì. Số âm cũng bị từ chối.
func TestUS4_AC3_ChuyenKhoanVuot(t *testing.T) {
	f := newFx(t)
	f.round100()
	before := f.state()
	_, err := f.create(f.staff, due1284500(f, 0, 1284501))
	wantInputErr(t, err, "chuyển khoản vượt cần trả")
	_, err = f.create(f.staff, due1284500(f, -1, 0))
	wantInputErr(t, err, "tiền mặt âm")
	_, err = f.create(f.staff, due1284500(f, 0, -1))
	wantInputErr(t, err, "chuyển khoản âm")
	if f.state() != before {
		t.Error("bị từ chối mà vẫn ghi đơn hoặc tăng mã")
	}
}

// 4.4: trả 0 hoặc 500.000 → lưu được, nợ 1.284.500 / 784.500, có trong danh sách đơn còn nợ.
func TestUS4_AC4_BanNo(t *testing.T) {
	f := newFx(t)
	f.round100()
	o0 := f.mustCreate(f.staff, due1284500(f, 0, 0))
	o5 := f.mustCreate(f.staff, due1284500(f, 500000, 0))
	if g := f.get(o0.ID); g.Debt != 1284500 || g.PaymentMethod() != sales.PayNone {
		t.Errorf("trả 0: nợ %d, hình thức %q; muốn 1.284.500, %q", g.Debt, g.PaymentMethod(), sales.PayNone)
	}
	if g := f.get(o5.ID); g.Debt != 784500 || g.PaidCash != 500000 {
		t.Errorf("trả 500.000: nợ %d, tiền mặt %d; muốn 784.500, 500.000", g.Debt, g.PaidCash)
	}
	l := f.debts(time.Time{}, time.Time{})
	if r := findDebt(l, o0.Code); r == nil || r.Debt != 1284500 {
		t.Errorf("danh sách nợ, %s: %+v", o0.Code, r)
	}
	if r := findDebt(l, o5.Code); r == nil || r.Debt != 784500 {
		t.Errorf("danh sách nợ, %s: %+v", o5.Code, r)
	}
}

// 4.5: danh sách nợ có mã đơn, ngày, người bán, cần trả, đã trả, còn nợ, tổng còn nợ; lọc theo ngày.
func TestUS4_AC5_DanhSachNo(t *testing.T) {
	f := newFx(t)
	f.round100()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.Local) }
	f.now = day(15).Add(23*time.Hour + 59*time.Minute) // cuối ngày 15
	a := f.mustCreate(f.staff, due1284500(f, 500000, 0))
	f.now = day(16).Add(8 * time.Hour)
	b := f.mustCreate(f.owner, due1284500(f, 0, 0))
	f.now = day(17).Add(time.Minute)                 // đầu ngày 17
	f.mustCreate(f.staff, due1284500(f, 0, 1284500)) // trả đủ: không có trong danh sách
	f.now = day(17).Add(10 * time.Hour)
	d := f.mustCreate(f.staff, due1284500(f, 1000000, 0))

	all := f.debts(time.Time{}, time.Time{})
	if len(all.Rows) != 3 || all.Total != 784500+1284500+284500 {
		t.Fatalf("danh sách nợ = %d đơn, tổng %d; muốn 3 đơn, 2.353.500: %+v", len(all.Rows), all.Total, all.Rows)
	}
	r := findDebt(all, a.Code)
	if r == nil || r.OrderID != a.ID || !r.CreatedAt.Equal(day(15).Add(23*time.Hour+59*time.Minute)) || r.Seller != "nv_ban" ||
		r.AmountDue != 1284500 || r.Paid != 500000 || r.Debt != 784500 {
		t.Errorf("dòng %s = %+v", a.Code, r)
	}
	if r := findDebt(all, b.Code); r == nil || r.Seller != "chu_ban" {
		t.Errorf("dòng %s = %+v", b.Code, r)
	}
	if all.Rows[0].Code != d.Code {
		t.Errorf("đơn mới nhất phải đứng đầu: %s, muốn %s", all.Rows[0].Code, d.Code)
	}

	// Lọc theo ngày, tính cả hai ngày đầu cuối.
	l := f.debts(day(16), day(17))
	if len(l.Rows) != 2 || findDebt(l, b.Code) == nil || findDebt(l, d.Code) == nil || l.Total != 1284500+284500 {
		t.Errorf("lọc 16–17: %+v, tổng %d", l.Rows, l.Total)
	}
	if l := f.debts(day(15), day(15)); len(l.Rows) != 1 || l.Rows[0].Code != a.Code {
		t.Errorf("lọc 15–15: %+v", l.Rows)
	}
	if l := f.debts(day(17), time.Time{}); len(l.Rows) != 1 || l.Rows[0].Code != d.Code {
		t.Errorf("lọc từ 17: %+v", l.Rows)
	}
	if l := f.debts(time.Time{}, day(15)); len(l.Rows) != 1 || l.Rows[0].Code != a.Code {
		t.Errorf("lọc tới 15: %+v", l.Rows)
	}
}

// 4.6: thu thêm 300.000 cho đơn nợ 784.500 → phiếu TN000001, nợ 484.500; thu quá nợ bị từ chối.
func TestUS4_AC6_PhieuThu(t *testing.T) {
	f := newFx(t)
	f.round100()
	o := f.mustCreate(f.staff, due1284500(f, 500000, 0))
	rc, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 300000})
	if err != nil {
		t.Fatal(err)
	}
	if rc.Code != "TN000001" || rc.OrderID != o.ID || rc.Amount != 300000 {
		t.Errorf("phiếu thu = %+v; muốn TN000001, đơn %d, 300.000", rc, o.ID)
	}
	got := f.get(o.ID)
	if got.Debt != 484500 || len(got.Receipts) != 1 || got.Receipts[0].Code != "TN000001" {
		t.Errorf("đơn sau thu: nợ %d, phiếu %+v; muốn 484.500, TN000001", got.Debt, got.Receipts)
	}
	if r := findDebt(f.debts(time.Time{}, time.Time{}), o.Code); r == nil || r.Paid != 800000 || r.Debt != 484500 {
		t.Errorf("danh sách nợ sau thu: %+v; muốn đã trả 800.000, nợ 484.500", r)
	}
	entries, err := audit.List(f.ctx, f.tx, audit.Receipt, rc.ID)
	if err != nil || len(entries) != 1 || entries[0].Action != audit.Create {
		t.Errorf("nhật ký phiếu thu: %+v, %v", entries, err)
	}

	// Thu quá nợ, thu 0, hình thức lạ: từ chối, không ghi, không tăng mã.
	var n0 int
	_ = f.tx.QueryRow(f.ctx, `SELECT count(*) FROM receipts`).Scan(&n0)
	for _, in := range []sales.ReceiptInput{{Method: sales.MethodTransfer, Amount: 484501}, {Method: sales.MethodCash, Amount: 0},
		{Method: sales.MethodCash, Amount: -5}, {Method: "the", Amount: 1000}} {
		_, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, in)
		wantInputErr(t, err, "phiếu thu "+in.Method)
	}
	var n1 int
	var last int64
	_ = f.tx.QueryRow(f.ctx, `SELECT count(*), (SELECT last FROM doc_counters WHERE prefix = 'TN') FROM receipts`).Scan(&n1, &last)
	if n1 != n0 || last != 1 {
		t.Errorf("bị từ chối mà vẫn ghi: %d phiếu, mã tới %d", n1, last)
	}
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, 987654321, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1}); !errors.Is(err, sales.ErrNotFound) {
		t.Errorf("đơn không có: %v, muốn ErrNotFound", err)
	}
}

// 4.7: đơn trả đủ (qua phiếu thu) thì ra khỏi danh sách nợ; thu thêm nữa bị từ chối.
func TestUS4_AC7_TraDuRaKhoiDanhSach(t *testing.T) {
	f := newFx(t)
	f.round100()
	o := f.mustCreate(f.staff, due1284500(f, 500000, 0))
	for _, amt := range []int64{300000, 484500} {
		if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: amt}); err != nil {
			t.Fatal(err)
		}
	}
	if g := f.get(o.ID); g.Debt != 0 || len(g.Receipts) != 2 || g.Receipts[1].Code != "TN000002" {
		t.Errorf("trả đủ: nợ %d, phiếu %+v", g.Debt, g.Receipts)
	}
	if r := findDebt(f.debts(time.Time{}, time.Time{}), o.Code); r != nil {
		t.Errorf("đơn trả đủ vẫn trong danh sách nợ: %+v", r)
	}
	_, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1})
	wantInputErr(t, err, "thu đơn hết nợ")
}

// 4.8: phiếu ghi người thu, hình thức, thời gian (lúc bán: trên đơn; thu thêm: trên phiếu thu).
func TestUS4_AC8_NguoiThuHinhThucThoiGian(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 500000, 0))
	g := f.get(o.ID)
	if g.Seller != "nv_ban" || !g.CreatedAt.Equal(f.now) || g.PaymentMethod() != sales.PayCash || g.PaidCash != 500000 {
		t.Errorf("trả lúc bán: người %s, lúc %v, hình thức %q, %d", g.Seller, g.CreatedAt, g.PaymentMethod(), g.PaidCash)
	}
	later := f.now.Add(26 * time.Hour)
	rc, err := sales.AddReceipt(f.ctx, f.tx, f.owner, later, o.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 100000})
	if err != nil {
		t.Fatal(err)
	}
	r := f.get(o.ID).Receipts[0]
	if r.ID != rc.ID || r.CreatedBy != f.owner.ID || r.CreatedByName != "chu_ban" || r.Method != sales.MethodTransfer ||
		!r.CreatedAt.Equal(later) || r.Amount != 100000 {
		t.Errorf("phiếu thu = %+v", r)
	}
}
