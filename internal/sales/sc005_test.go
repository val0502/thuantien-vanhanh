package sales_test

import (
	"testing"

	"thuantien/internal/sales"
)

// SC-005: tổng còn nợ của danh sách nợ = Σ (khách cần trả − đã trả lúc bán − phiếu thu − trả hàng trừ nợ)
// của các đơn chưa hủy, tính độc lập trong test từ số tiền đã nhập (FR-026, R7).
func TestSC005_TongNo(t *testing.T) {
	f := newFx(t)
	type acct struct {
		due, paid int64
		cancelled bool
	}
	book := map[int64]*acct{}
	sell := func(cash, transfer int64) *sales.Order {
		ln := f.line("SH-3X6-12", "cây", "22")
		ln.Price = i64(200000) // 4.400.000
		o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, Cash: cash, Transfer: transfer,
			Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}}) // khách cần trả 4.450.000
		book[o.ID] = &acct{due: 4450000, paid: min(cash, 4450000-transfer) + transfer}
		return o
	}
	receipt := func(o *sales.Order, amount int64) {
		if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: amount}); err != nil {
			t.Fatal(err)
		}
		book[o.ID].paid += amount
	}

	a := sell(4450000, 0)                                                                 // trả đủ
	b := sell(1000000, 500000)                                                            // nợ 2.950.000
	c := sell(0, 0)                                                                       // nợ hết
	d := sell(5000000, 0)                                                                 // khách đưa dư, thối
	e := sell(0, 1000000)                                                                 // nợ 3.450.000
	receipt(b, 950000)                                                                    // b còn 2.000.000
	receipt(e, 450000)                                                                    // e còn 3.000.000
	if r := f.mustRet(f.owner, e, "5", sales.ReturnInput{}); r.AppliedToDebt != 1000000 { // 5 × 200.000 trừ nợ e
		t.Errorf("phiếu trả trừ nợ %d, muốn 1.000.000", r.AppliedToDebt)
	}
	book[e.ID].paid += 1000000
	f.mustRet(f.owner, a, "2", sales.ReturnInput{}) // a trả đủ: hoàn tiền mặt, không đổi nợ
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, c.ID, sales.CancelInput{Reason: "lập sai"}); err != nil {
		t.Fatal(err)
	}
	book[c.ID].cancelled = true
	if got := f.get(d.ID); got.Debt != 0 || got.ChangeGiven != 550000 {
		t.Errorf("khách đưa dư: nợ %d, thối %d; muốn 0, 550.000", got.Debt, got.ChangeGiven)
	}

	var want int64
	for _, x := range book {
		if !x.cancelled && x.due > x.paid {
			want += x.due - x.paid
		}
	}
	got := f.debts(f.now.AddDate(0, 0, -1), f.now)
	if got.Total != want || want != 2000000+2000000 {
		t.Errorf("tổng nợ %d, tính độc lập %d (muốn 4.000.000)", got.Total, want)
	}
	var sum int64
	for _, row := range got.Rows {
		sum += row.Debt
	}
	if sum != got.Total || len(got.Rows) != 2 {
		t.Errorf("Σ dòng %d (%d dòng), tổng %d; muốn bằng nhau, 2 dòng", sum, len(got.Rows), got.Total)
	}
}
