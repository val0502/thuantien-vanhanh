package sales_test

import (
	"testing"

	"thuantien/internal/sales"
)

// SC-005: tổng còn nợ của danh sách nợ = Σ (khách cần trả − đã trả lúc bán − phiếu thu + khách trả thêm
// chưa trả của phiếu đổi trả − số hoàn trừ nợ) của các đơn chưa hủy, tính độc lập trong test từ số tiền đã nhập (FR-026, R7).
func TestSC005_TongNo(t *testing.T) {
	f := newFx(t)
	type acct struct {
		due, paid int64
		cancelled bool
	}
	book := map[int64]*acct{}
	sell := func(cash, transfer int64, cust ...int64) *sales.Order {
		ln := f.line("SH-3X6-12", "cây", "22")
		ln.Price = i64(200000) // 4.400.000
		var custID int64
		if len(cust) > 0 {
			custID = cust[0]
		}
		o := f.mustCreate(f.staff, sales.OrderInput{CustomerID: custID, Lines: []sales.LineInput{ln}, Cash: cash, Transfer: transfer,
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

	a := sell(4450000, 0)      // trả đủ
	b := sell(1000000, 500000) // nợ 2.950.000
	c := sell(0, 0)            // nợ hết
	// d có khách: đổi hàng để nợ (đặc tả 003 câu chuyện 10; anh Dũng đồng ý sửa test 24/12/2026).
	d := sell(5000000, 0, f.cust("Khách d", false).ID)                                    // khách đưa dư, thối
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
	// d đổi 1 cây (200.000) lấy 3 cây mới (600.000): trả thêm 400.000, đưa 100.000 → nợ 300.000 (FR-026).
	ln := f.line("SH-3X6-12", "cây", "3")
	ln.Price = i64(200000)
	if r := f.mustRet(f.owner, d, "1", sales.ReturnInput{NewLines: []sales.LineInput{ln}, Cash: 100000}); r.ExtraDue != 400000 {
		t.Errorf("phiếu đổi d: trả thêm %d, muốn 400.000", r.ExtraDue)
	}
	book[d.ID].due += 400000
	book[d.ID].paid += 100000

	var want int64
	for _, x := range book {
		if !x.cancelled && x.due > x.paid {
			want += x.due - x.paid
		}
	}
	got := f.debts(f.now.AddDate(0, 0, -1), f.now)
	if got.Total != want || want != 2000000+2000000+300000 {
		t.Errorf("tổng nợ %d, tính độc lập %d (muốn 4.300.000)", got.Total, want)
	}
	var sum int64
	for _, row := range got.Rows {
		sum += row.Debt
	}
	if sum != got.Total || len(got.Rows) != 3 {
		t.Errorf("Σ dòng %d (%d dòng), tổng %d; muốn bằng nhau, 3 dòng", sum, len(got.Rows), got.Total)
	}
}
