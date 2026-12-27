package booking_test

import (
	"fmt"
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/booking"
	"thuantien/internal/sales"
)

// specs/009-so-quy câu chuyện 2.3, SC-902 [TC-01]: sổ quỹ có trả trước lúc đặt, phiếu thu đơn đặt (cộng) và hoàn trả
// trước (trừ), đúng quỹ tiền mặt hay tài khoản.
func TestTC9_2_SoQuyDonDat(t *testing.T) {
	f := newFx(t)
	b, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	bk, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), xeNha), booking.BookInput{Transfer: 300000, BankAccountID: &b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, bk.ID, f.booking(bk.ID).Version, booking.PayInput{Amount: 200000, Method: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, bk.ID, f.booking(bk.ID).Version, booking.NoTakeInput{Reason: "mua chỗ khác",
		Refund: 500000, RefundMethod: sales.MethodTransfer, RefundAccountID: &b.ID}); err != nil {
		t.Fatal(err)
	}
	rows, err := f.tx.Query(f.ctx, `SELECT e.kind, e.amount, e.is_cash, coalesce(e.account_id, 0) FROM cash_entries e
		JOIN booking_payments p ON e.doc_type = 'booking_payment' AND e.doc_id = p.id WHERE p.booking_id = $1 ORDER BY p.id`, bk.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var kind string
		var amount, acct int64
		var cash bool
		if err := rows.Scan(&kind, &amount, &cash, &acct); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %d %v %d", kind, amount, cash, acct))
	}
	want := []string{fmt.Sprintf("booking 300000 false %d", b.ID), "booking 200000 true 0", fmt.Sprintf("booking_refund -500000 false %d", b.ID)}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sổ quỹ đơn đặt: %v, muốn %v", got, want)
	}
}
