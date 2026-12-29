package cashbook_test

import (
	"fmt"
	"testing"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// entries đọc dòng sổ của một chứng từ dạng "loại số_tiền quỹ" (quỹ: cash, acct:<id>, unknown), theo thứ tự ghi.
func (f *fx) entries(docType string, docID int64) []string {
	f.t.Helper()
	rows, err := f.tx.Query(f.ctx, `SELECT kind, amount, is_cash, account_id FROM cash_entries WHERE doc_type = $1 AND doc_id = $2
		ORDER BY at, amount DESC`, docType, docID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var kind string
		var amount int64
		var cash bool
		var acct *int64
		if err := rows.Scan(&kind, &amount, &cash, &acct); err != nil {
			f.t.Fatal(err)
		}
		fund := "unknown"
		switch {
		case cash:
			fund = "cash"
		case acct != nil:
			fund = fmt.Sprintf("acct:%d", *acct)
		}
		out = append(out, fmt.Sprintf("%s %d %s", kind, amount, fund))
	}
	return out
}

func wantRows(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: %v, muốn %v", what, got, want)
	}
}

// specs/009-so-quy câu chuyện 2.3, SC-902 [TC-01]: đổi trả khách trả thêm (tiền mặt vào két, chuyển khoản vào tài
// khoản đã chọn); hủy đơn hoàn chuyển khoản chi từ tài khoản hoàn, ghi lúc hủy.
func TestTC9_2_NguonTienDoiTraHuy(t *testing.T) {
	f := newFx(t)
	f.accounts()
	o := f.sell(day(20, 8, 0), 100000, 100000, 0, nil)
	more := int64(500000)
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, day(20, 9, 0), o.ID, sales.ReturnInput{
		Lines:    []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}},
		NewLines: []sales.LineInput{{ProductID: f.pid, Qty: units.MustDecimal("1"), Price: &more}},
		Cash:     150000, Transfer: 250000, BankAccountID: &f.acctB.ID})
	if err != nil {
		t.Fatal(err)
	}
	wantRows(t, "đổi trả trả thêm", f.entries("sale_return", r.ID),
		fmt.Sprintf("return 250000 acct:%d", f.acctB.ID), "return 150000 cash")

	c := f.sell(day(20, 10, 0), 300000, 0, 300000, &f.acctB.ID)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, day(20, 11, 0), c.ID, sales.CancelInput{Reason: "ghi nhầm",
		RefundMethod: sales.MethodTransfer, RefundAccountID: &f.acctB.ID}); err != nil {
		t.Fatal(err)
	}
	wantRows(t, "hủy hoàn chuyển khoản", f.entries("sale_order", c.ID),
		fmt.Sprintf("sale 300000 acct:%d", f.acctB.ID), fmt.Sprintf("cancel -300000 acct:%d", f.acctB.ID))
}
