package booking_test

import (
	"errors"
	"fmt"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Hóa đơn phần (T011, research R4) [BH-06, HD-01]: phụ thu ở phần đầu, giảm cả đơn chia theo dòng, giá lúc đặt,
// làm tròn mỗi hóa đơn, phần làm hết đơn đặt nhận chênh để tổng các phần đúng bằng tổng đơn đặt.

// discBooking: như bigBooking, thêm giảm cả đơn 7% và Phụ xe 50.000; làm tròn tới 1.000 gần nhất.
func (f *fx) discBooking() (*booking.Booking, int64, int64) {
	f.t.Helper()
	for k, v := range map[string]string{settings.KeyRoundingStep: "1000", settings.KeyRoundingMode: "nearest"} {
		if err := settings.Set(f.ctx, f.tx, f.owner, k, v); err != nil {
			f.t.Fatal(err)
		}
	}
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	pct := rat("7")
	if err := sales.UpdateDraftOrder(f.ctx, f.tx, f.owner, f.now, d, sales.DraftOrderEdit{OrderDiscPct: pct,
		Charges: []sales.ChargeInput{{Name: "Phụ xe", Amount: 50000}}}); err != nil {
		f.t.Fatal(err)
	}
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil {
		f.t.Fatal(err)
	}
	return b, b.Lines[0].ID, b.Lines[1].ID
}

func (f *fx) invoice(actor *auth.User, b *booking.Booking, q map[int64]string) (*sales.Order, error) {
	var lines []sales.PartLine
	for _, l := range b.Lines {
		if s, ok := q[l.ID]; ok {
			lines = append(lines, sales.PartLine{BookingLineID: l.ID, Qty: rat(s)})
		}
	}
	return sales.CreatePart(f.ctx, f.tx, actor, f.now, b.ID, lines)
}

func TestDD3_HoaDonPhan_TongDungDonDat(t *testing.T) {
	f := newFx(t)
	b, sat, ton := f.discBooking()
	staff, err := auth.CreateUser(f.ctx, f.tx, "nv_giao", "mat-khau-dai-1", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	lineAmount, lineShare, unitPrice := map[int64]int64{}, map[int64]int64{}, map[int64]int64{}
	rows, err := f.tx.Query(f.ctx, `SELECT id, amount, order_discount_share, unit_price FROM booking_lines WHERE booking_id = $1`, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, a, s, p int64
		if err := rows.Scan(&id, &a, &s, &p); err != nil {
			t.Fatal(err)
		}
		lineAmount[id], lineShare[id], unitPrice[id] = a, s, p
	}
	rows.Close()
	if lineShare[sat]+lineShare[ton] == 0 {
		t.Fatal("đơn đặt không có giảm cả đơn")
	}
	// Giá danh mục đổi sau khi đặt: hóa đơn phần vẫn giá lúc đặt.
	if _, err := f.tx.Exec(f.ctx, `UPDATE price_list_items SET price = price + 7777 WHERE price IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	split := []map[int64]string{{sat: "3", ton: "20"}, {sat: "3", ton: "20.25"}, {sat: "4", ton: "20.25"}}
	var due int64
	gotAmount, gotShare := map[int64]int64{}, map[int64]int64{}
	for i, q := range split {
		o, err := f.invoice(staff, b, q)
		if err != nil {
			t.Fatalf("phần %d: %v", i+1, err)
		}
		if want := fmt.Sprintf("%s-%d", b.Code, i+1); o.Code != want {
			t.Errorf("mã hóa đơn phần %d: %s, muốn %s", i+1, o.Code, want)
		}
		var bid, no, seller int64
		if err := f.tx.QueryRow(f.ctx, `SELECT booking_id, part_no, seller_id FROM sale_orders WHERE id = $1`, o.ID).Scan(&bid, &no, &seller); err != nil {
			t.Fatal(err)
		}
		if bid != b.ID || no != int64(i+1) {
			t.Errorf("phần %d: booking_id %d, part_no %d", i+1, bid, no)
		}
		if seller != f.owner.ID {
			t.Errorf("phần %d: người bán %d, muốn người lập đơn đặt %d", i+1, seller, f.owner.ID)
		}
		wantCharges := int64(0)
		if i == 0 {
			wantCharges = 50000
		}
		if o.ChargesTotal != wantCharges || len(o.Charges) != map[bool]int{true: 1, false: 0}[i == 0] {
			t.Errorf("phần %d: phụ thu %d (%d khoản), muốn %d", i+1, o.ChargesTotal, len(o.Charges), wantCharges)
		}
		if i < len(split)-1 && o.AmountDue%1000 != 0 {
			t.Errorf("phần %d: %d chưa làm tròn tới 1.000", i+1, o.AmountDue)
		}
		if o.PaidCash+o.PaidTransfer != 0 {
			t.Errorf("phần %d: ghi tiền trả trên hóa đơn phần", i+1)
		}
		var goods int64
		for _, l := range o.Lines {
			id := map[string]int64{b.Lines[0].Code: sat, b.Lines[1].Code: ton}[l.ProductCode]
			if l.UnitPrice != unitPrice[id] {
				t.Errorf("phần %d %s: giá %d, muốn giá lúc đặt %d", i+1, l.ProductCode, l.UnitPrice, unitPrice[id])
			}
			if l.Qty.Cmp(rat(q[id])) != 0 {
				t.Errorf("phần %d %s: số %s, muốn %s", i+1, l.ProductCode, l.Qty.FloatString(3), q[id])
			}
			gotAmount[id] += l.Amount
			gotShare[id] += l.OrderDiscountShare
			goods += l.Amount
		}
		if len(o.Lines) != 2 || goods != o.GoodsTotal {
			t.Errorf("phần %d: %d dòng, tiền hàng %d ≠ cộng dòng %d", i+1, len(o.Lines), o.GoodsTotal, goods)
		}
		due += o.AmountDue
	}
	for _, id := range []int64{sat, ton} {
		if gotAmount[id] != lineAmount[id] || gotShare[id] != lineShare[id] {
			t.Errorf("dòng %d: thành tiền %d/%d, giảm %d/%d qua các phần", id, gotAmount[id], lineAmount[id], gotShare[id], lineShare[id])
		}
	}
	if due != b.AmountDue {
		t.Errorf("tổng ba hóa đơn phần %d, muốn đúng tổng đơn đặt %d", due, b.AmountDue)
	}
	// Hết hàng: không lập thêm được.
	var ie *sales.InputError
	if _, err := f.invoice(staff, b, map[int64]string{sat: "1"}); !errors.As(err, &ie) {
		t.Errorf("lập quá số đặt: %v", err)
	}
}

func TestDD3_HoaDonPhan_SoSai(t *testing.T) {
	f := newFx(t)
	b, sat, _ := f.discBooking()
	var ie *sales.InputError
	for name, q := range map[string][]sales.PartLine{
		"không dòng":    nil,
		"số 0":          {{BookingLineID: sat, Qty: rat("0")}},
		"số âm":         {{BookingLineID: sat, Qty: rat("-1")}},
		"quá số":        {{BookingLineID: sat, Qty: rat("10.001")}},
		"dòng đơn khác": {{BookingLineID: 999999, Qty: rat("1")}},
		"trùng dòng":    {{BookingLineID: sat, Qty: rat("1")}, {BookingLineID: sat, Qty: rat("1")}},
		"quá 3 số lẻ":   {{BookingLineID: sat, Qty: rat("1.0001")}},
	} {
		if _, err := sales.CreatePart(f.ctx, f.tx, f.owner, f.now, b.ID, q); !errors.As(err, &ie) {
			t.Errorf("%s: %v, muốn lỗi nhập", name, err)
		}
	}
	if n := f.count(`SELECT count(*) FROM sale_orders WHERE booking_id = $1`, b.ID); n != 0 {
		t.Errorf("lỗi mà vẫn ra %d hóa đơn phần", n)
	}
	// Một phần gồm cả đơn: hóa đơn đúng bằng đơn đặt.
	o, err := f.invoice(f.owner, b, map[int64]string{sat: "10", b.Lines[1].ID: "60.5"})
	if err != nil {
		t.Fatal(err)
	}
	if o.AmountDue != b.AmountDue {
		t.Errorf("một phần cả đơn: %d, muốn %d", o.AmountDue, b.AmountDue)
	}
}
