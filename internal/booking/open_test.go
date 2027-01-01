package booking_test

import (
	"errors"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Tiêu chí 1.7 (T007): trang khách hiện đơn đặt đang mở và tiền trả trước; khách có đơn đặt (cả là thầu) không
// xóa được. Đơn đặt đã đóng (Khách không lấy, giao xong) không hiện.
func TestDD1_7_DonDatDangMoCuaKhach(t *testing.T) {
	f := newFx(t)
	a, other := f.customer(), f.customer()
	b1, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(a, xeNha), booking.BookInput{Cash: 500000})
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(1)
	b2, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(a, xeNha), booking.BookInput{Transfer: 2090000})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(a, xeNha), booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE bookings SET status = 'no_take', closed_at = now(), closed_by = $2, close_reason = 'x'
		WHERE id = $1`, closed.ID, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(other, xeNha), booking.BookInput{}); err != nil {
		t.Fatal(err)
	}
	// Thầu dẫn khách đặt: thầu cũng không xóa được.
	thau, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: "Thầu", IsContractor: true, Phone: "0915 000 001"})
	if err != nil {
		t.Fatal(err)
	}
	d := f.draft(other, xeNha)
	if err := sales.SetDraftContractor(f.ctx, f.tx, f.owner, f.now, d, thau.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{}); err != nil {
		t.Fatal(err)
	}
	list, err := booking.OpenFor(f.ctx, f.tx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != b2.ID || list[1].ID != b1.ID {
		t.Fatalf("đơn đặt đang mở của khách: %+v; muốn %d, %d (mới trước)", list, b2.ID, b1.ID)
	}
	if l := list[1]; l.Code != b1.Code || l.AmountDue != 2090000 || l.Paid != 500000 || l.Left() != 1590000 || l.ShipDate.IsZero() {
		t.Errorf("đơn đặt 1: %+v", l)
	}
	if list[0].Paid != 2090000 || list[0].Left() != 0 {
		t.Errorf("đơn đặt 2 trả đủ: %+v", list[0])
	}
	// Khách có đơn đặt: không xóa được (kể cả khi đơn đặt đã đóng).
	if used, err := customers.InUse(f.ctx, f.tx, other); err != nil || !used {
		t.Errorf("khách có đơn đặt: InUse %v, %v", used, err)
	}
	var ie *customers.InputError
	if err := customers.Delete(f.ctx, f.tx, f.owner, f.now, other); !errors.As(err, &ie) {
		t.Errorf("xóa khách có đơn đặt: %v, muốn lỗi nhập", err)
	}
	if used, err := customers.InUse(f.ctx, f.tx, thau.ID); err != nil || !used {
		t.Errorf("thầu có đơn đặt: InUse %v, %v", used, err)
	}
}
