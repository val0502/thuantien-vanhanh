package booking_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 5 của specs/005-don-dat: tiền, bớt hàng chưa giao, Khách không lấy, trả hàng đã giao (T015)
// [BH-06, HD-01, BH-09].

func (f *fx) booking(id int64) *booking.Booking {
	f.t.Helper()
	b, err := booking.Get(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f *fx) money(id int64) *booking.Money {
	f.t.Helper()
	m, err := booking.GetMoney(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return m
}

func (f *fx) applied(orderID int64) (applied, debt int64) {
	f.t.Helper()
	if err := f.tx.QueryRow(f.ctx, `SELECT booking_applied, debt FROM sale_order_balances WHERE order_id = $1`, orderID).Scan(&applied, &debt); err != nil {
		f.t.Fatal(err)
	}
	return
}

// twoInvoices: đơn đặt Xe nhà, khách có mã, trả trước cash; giao xong hai phần (-1: 4 cây sắt, -2: 6 cây sắt và
// 20 m tôn); còn 40,5 m tôn ở Soạn hàng. Trả đơn đặt, hai hóa đơn phần, thẻ còn lại.
func (f *fx) twoInvoices(cash int64) (*booking.Booking, *sales.Order, *sales.Order, booking.Part) {
	f.t.Helper()
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: cash})
	if err != nil {
		f.t.Fatal(err)
	}
	sat, ton := b.Lines[0].ID, b.Lines[1].ID
	p, err := f.move(f.parts(b.ID)[0], booking.ColPrep, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version); err != nil {
		f.t.Fatal(err)
	}
	var orders []*sales.Order
	for _, q := range []map[int64]*big.Rat{{sat: rat("4")}, {sat: rat("6"), ton: rat("20")}} {
		cur := f.part(p.ID)
		on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version, 0, q)
		if err != nil {
			f.t.Fatal(err)
		}
		r := f.run(*on.RunID)
		f.goRunExisting(r)
		if err := f.deliver(*on); err != nil {
			f.t.Fatal(err)
		}
		orders = append(orders, f.order(*f.part(on.ID).SaleOrderID))
	}
	return b, orders[0], orders[1], f.part(p.ID)
}

func deliveryCrew(v, d int64) delivery.AssignInput {
	return delivery.AssignInput{VehicleID: &v, DriverID: &d}
}

// goRunExisting gán người và cho chuyến r đi.
func (f *fx) goRunExisting(r *booking.Run) {
	f.t.Helper()
	v, d, _ := f.crew()
	if err := booking.SetCrew(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, deliveryCrew(v, d)); err != nil {
		f.t.Fatal(err)
	}
	r = f.run(r.ID)
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		f.t.Fatal(err)
	}
}

// 5.1–5.3: phiếu thu 500.000 vào đơn đặt, trừ hóa đơn phần cũ trước; khối tiền đúng; thu quá số còn phải trả bị chặn.
func TestDD5_PhieuThu(t *testing.T) {
	f := newFx(t)
	b, o1, o2, _ := f.twoInvoices(0)
	if a, d := f.applied(o1.ID); a != 0 || d != o1.AmountDue {
		t.Fatalf("chưa thu: -1 trừ %d, nợ %d", a, d)
	}
	cur := f.booking(b.ID)
	code, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.PayInput{Amount: 500000, Method: sales.MethodCash})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(code, "TN") || f.count(`SELECT count(*) FROM booking_payments WHERE booking_id = $1 AND kind = 'in' AND amount = 500000`, b.ID) != 1 {
		t.Errorf("phiếu thu %q chưa ghi vào đơn đặt", code)
	}
	a1, d1 := f.applied(o1.ID)
	a2, d2 := f.applied(o2.ID)
	if want := min(int64(500000), o1.AmountDue); a1 != want || d1 != o1.AmountDue-want {
		t.Errorf("-1 (cũ trước): trừ %d nợ %d, muốn trừ %d", a1, d1, want)
	}
	if want := min(500000-a1, o2.AmountDue); a2 != want || d2 != o2.AmountDue-want {
		t.Errorf("-2: trừ %d nợ %d, muốn trừ %d", a2, d2, want)
	}
	m := f.money(b.ID)
	if m.Total != b.AmountDue || m.Delivered != o1.AmountDue+o2.AmountDue || m.Paid != 500000 || m.Debt != d1+d2 ||
		m.PrepaidLeft != 500000-a1-a2 {
		t.Errorf("khối tiền: %+v", m)
	}
	if len(m.Payments) != 1 || m.Payments[0].Code != code {
		t.Errorf("danh sách phiếu: %+v", m.Payments)
	}
	// Phiên bản cũ (bấm hai lần) và thu quá số còn phải trả cả đơn.
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.PayInput{Amount: 1000, Method: sales.MethodCash}); !errors.Is(err, booking.ErrStale) {
		t.Errorf("phiếu thu phiên bản cũ: %v", err)
	}
	var ie *booking.InputError
	cur = f.booking(b.ID)
	for name, in := range map[string]booking.PayInput{
		"quá số còn phải trả": {Amount: b.AmountDue - 500000 + 1, Method: sales.MethodCash},
		"số 0":                {Amount: 0, Method: sales.MethodCash},
		"không chọn cách trả": {Amount: 1000},
	} {
		if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, in); !errors.As(err, &ie) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// 5.4–5.5: bớt 5 cây sắt chưa giao: số bớt ghi, tổng đơn giảm, lý do bắt buộc; dư trả trước thì giữ hoặc hoàn (không
// quá phần dư); giao nốt thì các hóa đơn phần cộng đúng tổng đơn đặt mới.
func TestDD5_BotHang(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	full := b.AmountDue
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, f.booking(b.ID).Version, booking.PayInput{Amount: full, Method: sales.MethodTransfer}); err != nil {
		t.Fatal(err)
	}
	sat := b.Lines[0].ID
	p := f.parts(b.ID)[0]
	var ie *booking.InputError
	for name, in := range map[string]booking.ReduceInput{
		"không lý do":     {Qty: map[int64]*big.Rat{sat: rat("5")}},
		"quá số":          {Qty: map[int64]*big.Rat{sat: rat("11")}, Reason: "khách đổi ý"},
		"hoàn quá dư":     {Qty: map[int64]*big.Rat{sat: rat("5")}, Reason: "khách đổi ý", Refund: full, RefundMethod: sales.MethodCash},
		"hoàn thiếu cách": {Qty: map[int64]*big.Rat{sat: rat("5")}, Reason: "khách đổi ý", Refund: 1000},
	} {
		if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, in); !errors.As(err, &ie) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, booking.ReduceInput{Qty: map[int64]*big.Rat{sat: rat("5")}, Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	after := f.booking(b.ID)
	if after.Lines[0].Reduced.Cmp(rat("5")) != 0 || after.AmountDue >= b.AmountDue {
		t.Fatalf("bớt: đã bớt %s, tổng %d (trước %d)", after.Lines[0].Reduced.FloatString(3), after.AmountDue, b.AmountDue)
	}
	if !qtyIs(f.part(p.ID), sat, "5") {
		t.Errorf("thẻ sau bớt: %+v", f.part(p.ID).Qty)
	}
	f.balanced(b.ID)
	if f.count(`SELECT count(*) FROM booking_reductions WHERE booking_id = $1 AND kind = 'reduce' AND reason = 'khách đổi ý'`, b.ID) != 1 {
		t.Error("bớt hàng không ghi lý do")
	}
	// Trả trước dư (đã trả đủ đơn cũ): hoàn tiền mặt đúng phần dư.
	excess := full - after.AmountDue
	cur := f.part(p.ID)
	if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version, booking.ReduceInput{Qty: map[int64]*big.Rat{sat: rat("1")},
		Reason: "khách đổi ý", Refund: excess + 1, RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	after = f.booking(b.ID)
	if want := full - after.AmountDue; f.count(`SELECT count(*) FROM booking_payments WHERE booking_id = $1 AND kind = 'refund' AND amount = $2`, b.ID, excess+1) != 1 || excess+1 > want {
		t.Errorf("hoàn trả trước dư: muốn phiếu chi %d (dư %d)", excess+1, want)
	}
	if m := f.money(b.ID); m.Paid != full-excess-1 {
		t.Errorf("đã trả sau hoàn: %d", m.Paid)
	}
	// Giao nốt cả thẻ: tổng hóa đơn phần đúng tổng đơn đặt mới.
	cur = f.part(p.ID)
	moved, err := f.move(cur, booking.ColPrep, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	f.goRun(*moved)
	o := f.order(*f.part(moved.ID).SaleOrderID)
	if o.AmountDue != after.AmountDue {
		t.Errorf("hóa đơn phần cuối %d, muốn tổng đơn đặt sau bớt %d", o.AmountDue, after.AmountDue)
	}
}

// 5.6: bớt hết hàng chưa giao, chưa giao phần nào: đơn đặt đóng (Khách không lấy), rời bảng.
func TestDD5_BotHetRoiBang(t *testing.T) {
	f := newFx(t)
	b, _, _, p := f.bigBooking()
	all := map[int64]*big.Rat{}
	for k, v := range p.Qty {
		all[k] = v
	}
	if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, booking.ReduceInput{Qty: all, Reason: "khách hủy"}); err != nil {
		t.Fatal(err)
	}
	if got := f.booking(b.ID); got.Status != "no_take" || len(f.parts(b.ID)) != 0 {
		t.Errorf("bớt hết: đơn %s, %d thẻ", got.Status, len(f.parts(b.ID)))
	}
	if got := f.booking(b.ID); got.AmountDue != 0 {
		t.Errorf("bớt hết: tổng đơn còn %d", got.AmountDue)
	}
}

// 5.8: Khách không lấy: mọi thẻ chưa giao hủy (bớt hết), thẻ đã giao giữ; lý do bắt buộc; còn thẻ Đang giao thì chặn.
func TestDD5_KhachKhongLay(t *testing.T) {
	f := newFx(t)
	b, o1, o2, rest := f.twoInvoices(0)
	var ie *booking.InputError
	cur := f.booking(b.ID)
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.NoTakeInput{}); !errors.As(err, &ie) {
		t.Errorf("Khách không lấy không lý do: %v", err)
	}
	// Thẻ đang giao: chặn.
	on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, rest.ID, rest.Version, 0, map[int64]*big.Rat{b.Lines[1].ID: rat("1")})
	if err != nil {
		t.Fatal(err)
	}
	f.goRunExisting(f.run(*on.RunID))
	cur = f.booking(b.ID)
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.NoTakeInput{Reason: "khách đi xa"}); !errors.As(err, &ie) {
		t.Errorf("Khách không lấy khi còn thẻ Đang giao: %v", err)
	}
	if err := f.deliver(*on); err != nil {
		t.Fatal(err)
	}
	cur = f.booking(b.ID)
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.NoTakeInput{Reason: "khách đi xa"}); err != nil {
		t.Fatal(err)
	}
	got := f.booking(b.ID)
	if got.Status == "open" {
		t.Error("Khách không lấy: đơn đặt còn mở")
	}
	for _, p := range f.parts(b.ID) {
		if p.Col != booking.ColDone {
			t.Errorf("Khách không lấy: còn thẻ %s", p.Col)
		}
	}
	for _, o := range []*sales.Order{o1, o2} {
		if f.order(o.ID).Status != sales.StatusCompleted {
			t.Errorf("Khách không lấy: hóa đơn đã giao %s bị đổi", o.Code)
		}
	}
	if f.count(`SELECT count(*) FROM booking_reductions WHERE booking_id = $1 AND kind = 'no_take' AND reason = 'khách đi xa'`, b.ID) != 1 {
		t.Error("Khách không lấy không ghi")
	}
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, got.Version, booking.PayInput{Amount: 1000, Method: sales.MethodCash}); err != nil {
		t.Errorf("đơn đã đóng vẫn thu nợ hóa đơn đã giao được: %v", err)
	}
}

// Đơn chưa giao gì, Khách không lấy: đóng no_take, trả trước hoàn được.
func TestDD5_KhachKhongLayHoan(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), xeNha)
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 200000})
	if err != nil {
		t.Fatal(err)
	}
	var ie *booking.InputError
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, b.ID, f.booking(b.ID).Version, booking.NoTakeInput{Reason: "x", Refund: 200001, RefundMethod: sales.MethodCash}); !errors.As(err, &ie) {
		t.Errorf("hoàn quá trả trước: %v", err)
	}
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, b.ID, f.booking(b.ID).Version, booking.NoTakeInput{Reason: "x", Refund: 200000, RefundMethod: sales.MethodTransfer}); err != nil {
		t.Fatal(err)
	}
	if got := f.booking(b.ID); got.Status != "no_take" {
		t.Errorf("chưa giao gì: đơn %s", got.Status)
	}
	if m := f.money(b.ID); m.Paid != 0 || m.PrepaidLeft != 0 {
		t.Errorf("sau hoàn: %+v", m)
	}
}

// Trả hàng đã giao: phiếu đổi trả 002 trên hóa đơn phần (đề xuất 22); nợ hóa đơn phần giảm.
func TestDD5_TraHangDaGiao(t *testing.T) {
	f := newFx(t)
	_, o1, _, _ := f.twoInvoices(0)
	_, before := f.applied(o1.ID)
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o1.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o1.Lines[0].ID, Qty: units.MustDecimal("1")}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, after := f.applied(o1.ID); after >= before || r.OrderID != o1.ID {
		t.Errorf("trả hàng hóa đơn phần: nợ %d → %d", before, after)
	}
}

// Bớt hàng trên đơn có giảm cả đơn, phụ thu, làm tròn: mỗi dòng, tiền các hóa đơn phần cộng tiền bớt đúng bằng dòng
// đơn đặt; các hóa đơn phần cộng lại đúng tổng đơn đặt sau bớt.
func TestDD5_BotHang_TienKhop(t *testing.T) {
	f := newFx(t)
	b, sat, ton := f.discBooking()
	p := f.parts(b.ID)[0]
	if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, booking.ReduceInput{
		Qty: map[int64]*big.Rat{ton: rat("10.333"), sat: rat("1")}, Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	// Bớt lần hai cùng món: tiền bớt tính lũy kế, không theo tỷ lệ riêng từng lần.
	for _, q := range []string{"0.111", "0.007", "3.001"} {
		cur := f.part(p.ID)
		if err := booking.Reduce(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version, booking.ReduceInput{
			Qty: map[int64]*big.Rat{ton: rat(q)}, Reason: "khách đổi ý"}); err != nil {
			t.Fatal(err)
		}
	}
	moved, err := f.move(f.part(p.ID), booking.ColPrep, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	cur := f.part(moved.ID)
	on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version, 0, map[int64]*big.Rat{sat: rat("3"), ton: rat("20.111")})
	if err != nil {
		t.Fatal(err)
	}
	f.goRunExisting(f.run(*on.RunID))
	f.goRun(f.part(moved.ID))
	after := f.booking(b.ID)
	var due int64
	if err := f.tx.QueryRow(f.ctx, `SELECT COALESCE(sum(amount_due), 0) FROM sale_orders WHERE booking_id = $1 AND status = 'completed'`, b.ID).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if due != after.AmountDue {
		t.Errorf("tổng hóa đơn phần %d, muốn tổng đơn đặt sau bớt %d", due, after.AmountDue)
	}
	for _, line := range []int64{sat, ton} {
		var net, invoiced, cut int64
		if err := f.tx.QueryRow(f.ctx, `SELECT l.amount - l.order_discount_share,
				COALESCE((SELECT sum(s.amount - s.order_discount_share) FROM sale_lines s JOIN sale_orders o ON o.id = s.order_id
					WHERE s.booking_line_id = l.id AND o.status = 'completed'), 0),
				COALESCE((SELECT sum(r.amount) FROM booking_reduction_lines r WHERE r.booking_line_id = l.id), 0)
			FROM booking_lines l WHERE l.id = $1`, line).Scan(&net, &invoiced, &cut); err != nil {
			t.Fatal(err)
		}
		if invoiced+cut != net {
			t.Errorf("dòng %d: hóa đơn %d + bớt %d ≠ dòng đơn đặt %d", line, invoiced, cut, net)
		}
	}
}
