package booking_test

import (
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/booking"
	"thuantien/internal/sales"
)

// specs/009-so-quy câu chuyện 1.8, FR-903 [TC-01]: trả trước lúc đặt, phiếu thu đơn đặt, hoàn trả trước ghi tài khoản
// đã chọn; không chọn thì mặc định.
func TestTC9_1_8_DonDatGhiTaiKhoan(t *testing.T) {
	f := newFx(t)
	a, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	accts := func(bk int64) []*int64 {
		t.Helper()
		rows, err := f.tx.Query(f.ctx, `SELECT bank_account_id FROM booking_payments WHERE booking_id = $1 AND method = 'transfer' ORDER BY id`, bk)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []*int64
		for rows.Next() {
			var v *int64
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out = append(out, v)
		}
		return out
	}
	d := f.draft(f.customer(), xeNha)
	bk, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Transfer: 300000, BankAccountID: &b.ID})
	if err != nil {
		t.Fatal(err)
	}
	cur := f.booking(bk.ID)
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, bk.ID, cur.Version, booking.PayInput{Amount: 200000, Method: sales.MethodTransfer}); err != nil {
		t.Fatal(err)
	}
	cur = f.booking(bk.ID)
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, bk.ID, cur.Version, booking.NoTakeInput{Reason: "mua chỗ khác", Refund: 500000,
		RefundMethod: sales.MethodTransfer, RefundAccountID: &b.ID}); err != nil {
		t.Fatal(err)
	}
	got := accts(bk.ID)
	if len(got) != 3 || got[0] == nil || *got[0] != b.ID || got[1] == nil || *got[1] != a.ID || got[2] == nil || *got[2] != b.ID {
		t.Errorf("tài khoản các phiếu chuyển khoản: %v; muốn b, a (mặc định), b", got)
	}
	bad := int64(999999)
	cur = f.booking(bk.ID)
	d2 := f.draft(f.customer(), xeNha)
	_, err = booking.Book(f.ctx, f.tx, f.owner, f.now, d2, booking.BookInput{Transfer: 1000, BankAccountID: &bad})
	if _, ok := err.(*booking.InputError); !ok {
		t.Errorf("tài khoản không có: %v; muốn lỗi dữ liệu", err)
	}
}
