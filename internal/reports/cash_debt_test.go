package reports_test

import (
	"testing"
	"time"

	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
	"thuantien/internal/customers"
	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// specs/010-bao-cao câu chuyện 5.1 [QT-03]: sổ quỹ theo ngày: thu, chi, tồn cuối ngày khớp trang Sổ quỹ cùng ngày;
// "Tất cả các quỹ" không tính chuyển quỹ là thu, chi.
func TestQT10_5_SoQuyTheoNgay(t *testing.T) {
	f := newFx(t)
	acct, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	f.sellAt(day(5, 9, 0), f.owner, 2, 100000, 30000)
	f.payout(day(5, 10, 0), "expense", "Xăng", 50000, false)
	f.sellAt(day(6, 9, 0), f.owner, 3, 100000, 30000)
	if _, err := cashbook.Transfer(f.ctx, f.tx, f.owner, day(6, 11, 0), cashbook.TransferInput{From: cashbook.Cash, To: cashbook.Account(acct.ID), Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 12, 4, 0, 0, 0, 0, vn), time.Date(2026, 12, 6, 0, 0, 0, 0, vn)
	cash := cashbook.Cash
	r, err := reports.CashDaily(f.ctx, f.tx, f.owner, day(28, 12, 0), &cash, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Days) != 3 {
		t.Fatalf("3 ngày: %+v", r.Days)
	}
	for _, d := range r.Days {
		b, err := cashbook.Load(f.ctx, f.tx, f.owner, day(28, 12, 0), cashbook.Filter{Fund: cash, From: d.Day, To: d.Day})
		if err != nil {
			t.Fatal(err)
		}
		if d.In != b.In || d.Out != b.Out || d.Closing != b.Closing {
			t.Errorf("ngày %s: báo cáo %+v; sổ quỹ thu %d chi %d tồn %d", d.Label, d, b.In, b.Out, b.Closing)
		}
	}
	if d := r.Days[2]; d.In != 300000 || d.Out != 100000 || d.Closing != 350000 {
		t.Errorf("tiền mặt 6/12: %+v", d)
	}
	all, err := reports.CashDaily(f.ctx, f.tx, f.owner, day(28, 12, 0), nil, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if d := all.Days[2]; d.In != 300000 || d.Out != 0 || d.Closing != 450000 {
		t.Errorf("tất cả các quỹ 6/12 (không tính chuyển quỹ): %+v", d)
	}
	if all.In != 500000 || all.Out != 50000 {
		t.Errorf("cộng tất cả: thu %d chi %d", all.In, all.Out)
	}
	if _, err := reports.CashDaily(f.ctx, f.tx, f.cashier, day(28, 12, 0), nil, from, to); err == nil {
		t.Error("thu ngân (không Quản lý quỹ) không xem được sổ quỹ nhiều ngày")
	}
}

// Câu chuyện 5.2: công nợ theo tuổi 0–30, 31–60, 61–90, trên 90 ngày (khách tính từ ngày đơn); theo khách, theo thầu;
// tổng khớp trang Công nợ.
func TestQT10_5_CongNoTheoTuoi(t *testing.T) {
	f := newFx(t)
	k2, err := customers.Create(f.ctx, f.tx, f.owner, day(1, 7, 0), customers.Input{Name: "Khach hai", Phone: "0900000103"})
	if err != nil {
		t.Fatal(err)
	}
	owe := func(at time.Time, cust, thau int64, amount, paid int64) {
		t.Helper()
		if _, err := sales.Create(f.ctx, f.tx, f.owner, at, sales.OrderInput{CustomerID: cust, ContractorID: thau, Cash: paid,
			Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(amount)}}}); err != nil {
			t.Fatal(err)
		}
	}
	owe(day(20, 9, 0), f.cust, f.thau, 500000, 100000)                   // 8 ngày: 400.000
	owe(time.Date(2026, 10, 20, 9, 0, 0, 0, vn), f.cust, 0, 300000, 0)   // 69 ngày
	owe(time.Date(2026, 8, 1, 9, 0, 0, 0, vn), k2.ID, f.thau, 200000, 0) // 149 ngày
	owe(time.Date(2026, 11, 15, 9, 0, 0, 0, vn), k2.ID, 0, 150000, 0)    // 43 ngày
	r, err := reports.DebtAging(f.ctx, f.tx, day(28, 12, 0), reports.DebtByCustomer)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total.Total != 1050000 || r.Total.B30 != 400000 || r.Total.B60 != 150000 || r.Total.B90 != 300000 || r.Total.Over != 200000 {
		t.Errorf("cộng theo tuổi: %+v", r.Total)
	}
	list, _ := customers.Debtors(f.ctx, f.tx, "", false)
	var page int64
	for _, x := range list {
		page += x.Debt
	}
	if page != r.Total.Total || len(r.Rows) != 2 || r.Rows[0].ID != f.cust || r.Rows[0].Total != 700000 || r.Rows[1].Over != 200000 {
		t.Errorf("theo khách (trang Công nợ %d): %+v", page, r.Rows)
	}
	th, err := reports.DebtAging(f.ctx, f.tx, day(28, 12, 0), reports.DebtByContractor)
	if err != nil {
		t.Fatal(err)
	}
	if len(th.Rows) != 2 || th.Rows[0].ID != f.thau || th.Rows[0].Total != 600000 || th.Rows[1].Label != "(không thầu)" || th.Total.Total != 1050000 {
		t.Errorf("theo thầu: %+v", th.Rows)
	}
	if sup, err := reports.DebtAging(f.ctx, f.tx, day(28, 12, 0), reports.DebtBySupplier); err != nil || sup.Total.Total != 0 {
		t.Errorf("nhà cung cấp: %+v %v", sup, err)
	}
}
