package cashbook_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

var vn = time.FixedZone("ICT", 7*3600)

// day: ngày d tháng 12/2026, giờ h:m giờ Việt Nam.
func day(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, vn) }

type fx struct {
	t                   *testing.T
	ctx                 context.Context
	tx                  pgx.Tx
	owner, cashier, mgr *auth.User
	pid                 int64
	acctA, acctB        *bankacct.Account
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_quy", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.cashier, err = auth.CreateUser(f.ctx, f.tx, "thungan_quy", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	if f.mgr, err = auth.CreateUser(f.ctx, f.tx, "quanly_quy", "mat-khau-dai-3", auth.RoleManager); err != nil {
		t.Fatal(err)
	}
	p, err := catalog.GetProductByCode(f.ctx, f.tx, "SH-3X6-12")
	if err != nil {
		t.Fatal(err)
	}
	f.pid = p.ID
	return f
}

func (f *fx) accounts() {
	f.t.Helper()
	var err error
	if f.acctA, err = bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"}); err != nil {
		f.t.Fatal(err)
	}
	if f.acctB, err = bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"}); err != nil {
		f.t.Fatal(err)
	}
}

// sell lưu một đơn giá due, khách đưa cash tiền mặt, chuyển transfer vào acct, lúc at.
func (f *fx) sell(at time.Time, due, cash, transfer int64, acct *int64) *sales.Order {
	f.t.Helper()
	o, err := sales.Create(f.ctx, f.tx, f.owner, at, sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: f.pid, Qty: units.MustDecimal("1"), Price: &due}}, Cash: cash, Transfer: transfer, BankAccountID: acct})
	if err != nil {
		f.t.Fatalf("lưu đơn: %v", err)
	}
	return o
}

// expense ghi thẳng một phiếu chi (loại Điện nước) lúc at; trả mã phiếu.
func (f *fx) expense(at time.Time, amount int64, method string, acct *int64) int64 {
	f.t.Helper()
	var id int64
	code, err := sales.NextCode(f.ctx, f.tx, "PC")
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO payouts (code, kind, amount, method, bank_account_id, category_id, created_at, created_by)
		VALUES ($1, 'expense', $2, $3, $4, (SELECT id FROM cash_categories WHERE kind = 'out' AND name = 'Điện nước'), $5, $6) RETURNING id`,
		code, amount, method, acct, at, f.owner.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) load(actor *auth.User, now time.Time, flt cashbook.Filter) *cashbook.Book {
	f.t.Helper()
	b, err := cashbook.Load(f.ctx, f.tx, actor, now, flt)
	if err != nil {
		f.t.Fatalf("sổ quỹ %+v: %v", flt, err)
	}
	return b
}

func ptr(v int64) *int64 { return &v }

// specs/009-so-quy câu chuyện 2, kiểm độc lập [TC-01]: số dư đầu 10.000.000; bán tiền mặt 1.250.000 (khách đưa
// 1.300.000, thối 50.000), thu nợ 3.000.000, phiếu chi 500.000: tồn đầu 10.000.000, thu 4.250.000, chi 500.000,
// tồn 13.750.000; tồn sau từng khoản.
func TestTC9_2_SoQuyTienMat(t *testing.T) {
	f := newFx(t)
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 10000000, day(20, 0, 0)); err != nil {
		t.Fatal(err)
	}
	f.sell(day(20, 8, 0), 1250000, 1300000, 0, nil)
	debt := f.sell(day(20, 9, 0), 5000000, 0, 0, nil)
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, day(20, 10, 0), debt.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 3000000}); err != nil {
		t.Fatal(err)
	}
	f.expense(day(20, 11, 0), 500000, "cash", nil)
	b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	if b.Opening != 10000000 || b.In != 4250000 || b.Out != 500000 || b.Closing != 13750000 || b.NoOpening {
		t.Errorf("tồn đầu %d, thu %d, chi %d, tồn cuối %d, chưa số dư đầu %v; muốn 10.000.000, 4.250.000, 500.000, 13.750.000",
			b.Opening, b.In, b.Out, b.Closing, b.NoOpening)
	}
	want := []struct {
		kind    string
		in, out int64
		bal     int64
	}{{"sale", 1250000, 0, 11250000}, {"receipt", 3000000, 0, 14250000}, {"expense", 0, 500000, 13750000}}
	if len(b.Entries) != len(want) {
		t.Fatalf("số dòng %d, muốn %d: %+v", len(b.Entries), len(want), b.Entries)
	}
	for i, w := range want {
		e := b.Entries[i]
		if e.Kind != w.kind || e.In() != w.in || e.Out() != w.out || e.Balance != w.bal || e.Code == "" || e.Actor != "chu_quy" {
			t.Errorf("dòng %d: %+v; muốn %+v", i, e, w)
		}
	}
	if b.Entries[2].Category != "Điện nước" {
		t.Errorf("phiếu chi phải ghi loại: %q", b.Entries[2].Category)
	}
}

// 2.1, 2.3: thẻ quỹ: tiền mặt, mỗi tài khoản, "chưa rõ tài khoản" khi có khoản; tổng. Mọi nguồn: phần chuyển khoản
// của đơn "Cả hai" vào tài khoản đã chọn, phần tiền mặt vào két; phiếu thu chuyển khoản; hủy đơn hoàn lúc hủy; đổi trả
// hoàn; phiếu chi; phiếu thu khác; chuyển quỹ chi ở quỹ đi, thu ở quỹ đến.
func TestTC9_2_MoiNguonTien(t *testing.T) {
	f := newFx(t)
	old := f.sell(day(19, 8, 0), 200000, 0, 200000, nil) // trước khi có tài khoản: chưa rõ tài khoản (T5)
	_ = old
	f.accounts()
	both := f.sell(day(20, 8, 0), 1000000, 400000, 600000, &f.acctB.ID)
	debt := f.sell(day(20, 9, 0), 800000, 0, 0, nil)
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, day(20, 9, 30), debt.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 300000}); err != nil {
		t.Fatal(err)
	}
	cancelled := f.sell(day(20, 10, 0), 150000, 150000, 0, nil)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, day(20, 10, 30), cancelled.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, day(20, 11, 0), both.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: both.Lines[0].ID, Qty: units.MustDecimal("1")}}, RefundTransfer: 1000000, BankAccountID: &f.acctB.ID}); err != nil {
		t.Fatal(err)
	}
	f.expense(day(20, 12, 0), 70000, "transfer", &f.acctA.ID)
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO other_receipts (code, category_id, amount, method, created_at, created_by)
		VALUES ('PT000001', (SELECT id FROM cash_categories WHERE kind = 'in' AND name = 'Bán phế liệu'), 90000, 'cash', $1, $2)`, day(20, 13, 0), f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO fund_transfers (code, from_account_id, to_account_id, amount, created_at, created_by)
		VALUES ('CQ000001', NULL, $1, 250000, $2, $3)`, f.acctA.ID, day(20, 14, 0), f.owner.ID); err != nil {
		t.Fatal(err)
	}

	bal, err := cashbook.Balances(f.ctx, f.tx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	got := map[cashbook.Fund]int64{}
	var names []string
	for _, x := range bal.Funds {
		got[x.Fund] = x.Amount
		names = append(names, x.Name)
	}
	// Tiền mặt: 400.000 + 150.000 − 150.000 (hủy) + 90.000 − 250.000 = 240.000.
	// A: 300.000 (thu nợ, mặc định) − 70.000 + 250.000 = 480.000. B: 600.000 − 1.000.000 = −400.000. Chưa rõ: 200.000.
	wantBal := map[cashbook.Fund]int64{cashbook.Cash: 240000, cashbook.Account(f.acctA.ID): 480000, cashbook.Account(f.acctB.ID): -400000, cashbook.Unknown: 200000}
	for k, v := range wantBal {
		if got[k] != v {
			t.Errorf("tồn quỹ %+v = %d, muốn %d (%v)", k, got[k], v, names)
		}
	}
	if len(bal.Funds) != 4 || bal.Total != 520000 || bal.Funds[0].Fund != cashbook.Cash || bal.Funds[3].Fund != cashbook.Unknown {
		t.Errorf("thẻ quỹ: %+v, tổng %d (muốn tiền mặt đầu, chưa rõ cuối, tổng 520.000)", bal.Funds, bal.Total)
	}

	kinds := func(fund cashbook.Fund) []string {
		b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: fund, From: day(20, 0, 0), To: day(20, 0, 0)})
		var out []string
		for _, e := range b.Entries {
			out = append(out, e.Kind)
		}
		return out
	}
	eq := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	if k := kinds(cashbook.Cash); !eq(k, []string{"sale", "sale", "cancel", "other_in", "transfer_out"}) {
		t.Errorf("sổ tiền mặt: %v", k)
	}
	if k := kinds(cashbook.Account(f.acctA.ID)); !eq(k, []string{"receipt", "expense", "transfer_in"}) {
		t.Errorf("sổ VCB: %v", k)
	}
	if k := kinds(cashbook.Account(f.acctB.ID)); !eq(k, []string{"sale", "return_refund"}) {
		t.Errorf("sổ Agribank: %v", k)
	}
}

// 2.4, 2.5: phiếu hủy hiện, ghi lý do, không cộng; lọc theo loại chỉ hiện dòng đó, tồn đầu, cuối vẫn trên cả quỹ.
func TestTC9_2_HuyVaLoc(t *testing.T) {
	f := newFx(t)
	f.sell(day(19, 8, 0), 100000, 100000, 0, nil)
	f.sell(day(20, 8, 0), 300000, 300000, 0, nil)
	id := f.expense(day(20, 9, 0), 50000, "cash", nil)
	f.expense(day(20, 10, 0), 20000, "cash", nil)
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO cash_voids (doc_type, doc_id, reason, voided_by) VALUES ('payout', $1, 'ghi nhầm số', $2)`, id, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	if b.Opening != 100000 || b.In != 300000 || b.Out != 20000 || b.Closing != 380000 || !b.NoOpening {
		t.Errorf("tồn đầu %d, thu %d, chi %d, cuối %d, chưa số dư đầu %v", b.Opening, b.In, b.Out, b.Closing, b.NoOpening)
	}
	if len(b.Entries) != 3 || !b.Entries[1].Voided || b.Entries[1].VoidReason != "ghi nhầm số" || b.Entries[1].Balance != 400000 || b.Entries[2].Balance != 380000 {
		t.Errorf("dòng hủy: %+v", b.Entries)
	}
	fl := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0), Kind: "expense"})
	if len(fl.Entries) != 2 || fl.Opening != 100000 || fl.Closing != 380000 || fl.In != 0 || fl.Out != 20000 || fl.Entries[1].Balance != 380000 {
		t.Errorf("lọc phiếu chi: %+v", fl)
	}
	var cat int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM cash_categories WHERE name = 'Điện nước'`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	if fc := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0), Category: cat}); len(fc.Entries) != 2 {
		t.Errorf("lọc theo loại chi: %d dòng", len(fc.Entries))
	}
	if fs := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(19, 0, 0), To: day(20, 0, 0), Kind: "sale"}); len(fs.Entries) != 2 || fs.Opening != 0 {
		t.Errorf("lọc bán hàng hai ngày: %+v", fs)
	}
}

// 2.7: khoản trước lúc số dư đầu không tính; chủ sửa số dư đầu; chỉ người Sửa thiết lập nhập; quỹ "chưa rõ" không nhập.
func TestTC9_2_SoDuDau(t *testing.T) {
	f := newFx(t)
	f.sell(day(18, 8, 0), 900000, 900000, 0, nil)
	f.sell(day(20, 8, 0), 100000, 100000, 0, nil)
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 2000000, day(19, 12, 0)); err != nil {
		t.Fatal(err)
	}
	b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(18, 0, 0), To: day(20, 0, 0)})
	if b.Opening != 0 || b.Closing != 2100000 || len(b.Entries) != 2 || b.Entries[0].Kind != "opening" || b.Entries[0].Balance != 2000000 {
		t.Errorf("số dư đầu giữa kỳ: %+v", b)
	}
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 1500000, day(19, 12, 0)); err != nil {
		t.Fatal(err)
	}
	if b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)}); b.Opening != 1500000 || b.Closing != 1600000 {
		t.Errorf("sửa số dư đầu: đầu %d, cuối %d", b.Opening, b.Closing)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'fund_opening'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("nhật ký số dư đầu: %d %v", n, err)
	}
	var fe *auth.ForbiddenError
	if err := cashbook.SetOpening(f.ctx, f.tx, f.mgr, cashbook.Cash, 1, day(19, 0, 0)); !errors.As(err, &fe) {
		t.Errorf("quản lý nhập số dư đầu: %v", err)
	}
	var ie *cashbook.InputError
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Unknown, 1, day(19, 0, 0)); !errors.As(err, &ie) {
		t.Errorf("quỹ chưa rõ: %v", err)
	}
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, -1, day(19, 0, 0)); !errors.As(err, &ie) {
		t.Errorf("số âm: %v", err)
	}
}

// 2.6, biên: thu ngân chỉ xem quỹ tiền mặt hôm nay; quản lý xem mọi quỹ, mọi ngày; khoảng tối đa 93 ngày; ngày theo
// giờ Việt Nam (23:59 vào hôm đó).
func TestTC9_2_QuyenVaKhoangNgay(t *testing.T) {
	f := newFx(t)
	f.accounts()
	f.sell(day(20, 23, 59), 100000, 100000, 0, nil)
	today := day(20, 23, 59)
	if b := f.load(f.cashier, today, cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)}); len(b.Entries) != 1 {
		t.Errorf("thu ngân xem két hôm nay: %d dòng (23:59 phải vào hôm đó)", len(b.Entries))
	}
	var fe *auth.ForbiddenError
	for _, flt := range []cashbook.Filter{
		{Fund: cashbook.Account(f.acctA.ID), From: day(20, 0, 0), To: day(20, 0, 0)},
		{Fund: cashbook.Cash, From: day(19, 0, 0), To: day(20, 0, 0)},
		{Fund: cashbook.Cash, From: day(19, 0, 0), To: day(19, 0, 0)},
	} {
		if _, err := cashbook.Load(f.ctx, f.tx, f.cashier, today, flt); !errors.As(err, &fe) {
			t.Errorf("thu ngân xem %+v: %v, muốn không có quyền", flt, err)
		}
	}
	if bal, err := cashbook.Balances(f.ctx, f.tx, f.cashier); err != nil || len(bal.Funds) != 1 || bal.Funds[0].Fund != cashbook.Cash {
		t.Errorf("thu ngân chỉ thấy thẻ tiền mặt: %+v %v", bal, err)
	}
	f.load(f.mgr, today, cashbook.Filter{Fund: cashbook.Account(f.acctA.ID), From: day(1, 0, 0), To: day(20, 0, 0)})
	var ie *cashbook.InputError
	if _, err := cashbook.Load(f.ctx, f.tx, f.mgr, today, cashbook.Filter{Fund: cashbook.Cash, From: time.Date(2026, 9, 1, 0, 0, 0, 0, vn), To: day(20, 0, 0)}); !errors.As(err, &ie) {
		t.Errorf("khoảng trên 93 ngày: %v", err)
	}
	if _, err := cashbook.Load(f.ctx, f.tx, f.mgr, today, cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(19, 0, 0)}); !errors.As(err, &ie) {
		t.Errorf("từ ngày sau đến ngày: %v", err)
	}
	if _, err := cashbook.Load(f.ctx, f.tx, f.mgr, today, cashbook.Filter{Fund: cashbook.Account(999999), From: day(20, 0, 0), To: day(20, 0, 0)}); !errors.As(err, &ie) {
		t.Errorf("quỹ không có: %v", err)
	}
	staff, err := auth.CreateUser(f.ctx, f.tx, "thukho_quy", "mat-khau-dai-4", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cashbook.Load(f.ctx, f.tx, staff, today, cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)}); !errors.As(err, &fe) {
		t.Errorf("thủ kho xem sổ quỹ: %v", err)
	}
	_ = ptr
}
