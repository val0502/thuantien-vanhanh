package booking_test

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 4 của specs/005-don-dat: giao xong, giao thiếu, liên ký, lùi, hẹn lấy (T013) [BH-06, GH-02].

// goRun cho chuyến chở các thẻ parts đi (đủ người); trả chuyến sau Xe đi.
func (f *fx) goRun(parts ...booking.Part) *booking.Run {
	f.t.Helper()
	refs := make([]booking.PartRef, len(parts))
	for i, p := range parts {
		refs[i] = ref(f.part(p.ID))
	}
	r, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, refs)
	if err != nil {
		f.t.Fatal(err)
	}
	v, d, _ := f.crew()
	if err := booking.SetCrew(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, delivery.AssignInput{VehicleID: &v, DriverID: &d}); err != nil {
		f.t.Fatal(err)
	}
	r = f.run(r.ID)
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		f.t.Fatal(err)
	}
	return f.run(r.ID)
}

func (f *fx) order(id int64) *sales.Order {
	f.t.Helper()
	o, err := sales.Get(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func (f *fx) deliver(p booking.Part) error {
	p = f.part(p.ID)
	return booking.Deliver(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version)
}

// 4.1, 4.3: Giao xong từng thẻ; chuyến xong khi không còn thẻ Đang giao.
func TestDD4_GiaoXongVaChuyenXong(t *testing.T) {
	f := newFx(t)
	_, p1 := f.readyBooking()
	_, p2 := f.readyBooking()
	r := f.goRun(p1, p2)
	if err := f.deliver(p2); err != nil {
		t.Fatal(err)
	}
	if p := f.part(p2.ID); p.Col != booking.ColDone {
		t.Errorf("Giao xong: thẻ ở %s", p.Col)
	}
	if f.run(r.ID).Step != "road" {
		t.Error("còn thẻ đang giao mà chuyến đã xong")
	}
	if err := f.deliver(p2); err == nil {
		t.Error("Giao xong hai lần mà không báo")
	}
	if err := f.deliver(p1); err != nil {
		t.Fatal(err)
	}
	if got := f.run(r.ID); got.Step != "done" || len(got.Parts) != 2 {
		t.Errorf("mọi thẻ xong: chuyến %s, %d thẻ (thẻ xong vẫn thuộc chuyến)", got.Step, len(got.Parts))
	}
}

// 4.2 và R2: giao thiếu 40,5/50,5 m tôn: hóa đơn -1 hủy lý do "Giao thiếu", -2 đúng số giao; 10 m về Đơn đặt gom với
// phần còn ở đó; trả trước chia lại cho hóa đơn mới.
func TestDD4_GiaoThieu(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 300000})
	if err != nil {
		t.Fatal(err)
	}
	sat, ton := b.Lines[0].ID, b.Lines[1].ID
	p0 := f.parts(b.ID)[0]
	moved, err := f.move(p0, booking.ColPrep, map[int64]*big.Rat{sat: rat("10"), ton: rat("50.5")})
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	r := f.goRun(*moved)
	p := f.part(moved.ID)
	old := *p.SaleOrderID
	if err := booking.Short(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, map[int64]*big.Rat{sat: rat("10"), ton: rat("40.5")}); err != nil {
		t.Fatal(err)
	}
	if o := f.order(old); o.Status != sales.StatusCancelled || o.CancelReason != "Giao thiếu" {
		t.Errorf("hóa đơn cũ: %s, lý do %q", o.Status, o.CancelReason)
	}
	p = f.part(p.ID)
	if p.Col != booking.ColDone || p.SaleOrderID == nil || *p.SaleOrderID == old || !qtyIs(p, ton, "40.5") || !qtyIs(p, sat, "10") {
		t.Fatalf("thẻ giao thiếu: %+v", p)
	}
	o := f.order(*p.SaleOrderID)
	if o.Code != b.Code+"-2" || o.Status != sales.StatusCompleted {
		t.Errorf("hóa đơn thay: %s %s", o.Code, o.Status)
	}
	for _, l := range o.Lines {
		if l.ProductCode == b.Lines[1].Code && l.Qty.Cmp(rat("40.5")) != 0 {
			t.Errorf("hóa đơn thay: tôn %s", l.Qty.FloatString(3))
		}
	}
	if o.ChargesTotal != f.order(old).ChargesTotal {
		t.Error("hóa đơn thay phải giữ phụ thu của hóa đơn bị hủy")
	}
	c := f.byCol(b.ID)
	if len(c["order"]) != 1 || !qtyIs(c["order"][0], ton, "20") || len(c["order"][0].Qty) != 1 {
		t.Errorf("phần thiếu về Đơn đặt gom: %+v", c["order"])
	}
	f.balanced(b.ID)
	var applied int64
	if err := f.tx.QueryRow(f.ctx, `SELECT booking_applied FROM sale_order_balances WHERE order_id = $1`, o.ID).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if want := min(int64(300000), o.AmountDue); applied != want {
		t.Errorf("trả trước trừ vào hóa đơn thay: %d, muốn %d", applied, want)
	}
	if f.run(r.ID).Step != "done" {
		t.Error("thẻ cuối giao xong (thiếu) mà chuyến chưa xong")
	}
	if f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'part' AND entity_id = $1 AND field = 'short'`, p.ID) != 1 {
		t.Error("giao thiếu không ghi nhật ký")
	}
}

// Biên giao thiếu: số sai; giao 0 hết = như không giao (hủy hóa đơn, cả thẻ về Đơn đặt).
func TestDD4_GiaoThieuBien(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	sat, ton := b.Lines[0].ID, b.Lines[1].ID
	f.goRun(p)
	p = f.part(p.ID)
	var ie *booking.InputError
	for name, got := range map[string]map[int64]*big.Rat{
		"quá số":     {sat: rat("11"), ton: rat("1")},
		"số âm":      {sat: rat("-1"), ton: rat("1")},
		"giao đủ":    {sat: rat("10"), ton: rat("60.5")},
		"thiếu món":  {sat: rat("1")},
		"món lạ":     {sat: rat("1"), ton: rat("1"), 999999: rat("1")},
		"3 số lẻ +1": {sat: rat("1.0001"), ton: rat("1")},
	} {
		if err := booking.Short(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, got); !errors.As(err, &ie) {
			t.Errorf("%s: %v", name, err)
		}
	}
	old := *p.SaleOrderID
	if err := booking.Short(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, map[int64]*big.Rat{sat: rat("0"), ton: rat("0")}); err != nil {
		t.Fatal(err)
	}
	if f.order(old).Status != sales.StatusCancelled {
		t.Error("giao 0: hóa đơn phải hủy")
	}
	c := f.byCol(b.ID)
	if len(c["order"]) != 1 || len(c["road"])+len(c["done"]) != 0 || !qtyIs(c["order"][0], ton, "60.5") {
		t.Errorf("giao 0: cả thẻ về Đơn đặt: %+v", c)
	}
	f.balanced(b.ID)
}

// 4.4: liên ký từng thẻ đã giao; thẻ đang giao, ký hai lần, hẹn lấy bị chặn.
func TestDD4_LienKy(t *testing.T) {
	f := newFx(t)
	_, p := f.readyBooking()
	f.goRun(p)
	var ie *booking.InputError
	cur := f.part(p.ID)
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); !errors.As(err, &ie) {
		t.Errorf("liên ký thẻ đang giao: %v", err)
	}
	if err := f.deliver(p); err != nil {
		t.Fatal(err)
	}
	cur = f.part(p.ID)
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatal(err)
	}
	if cur = f.part(p.ID); !cur.Signed {
		t.Error("chưa ghi đã nhận liên ký")
	}
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); !errors.As(err, &ie) {
		t.Errorf("ký hai lần: %v", err)
	}
	hp := f.pickupPart()
	got, err := booking.Pickup(f.ctx, f.tx, f.owner, f.now, hp.ID, hp.Version, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, got.ID, got.Version); !errors.As(err, &ie) {
		t.Errorf("liên ký hẹn lấy: %v", err)
	}
}

// pickupPart: thẻ ở Soạn hàng của đơn đặt hẹn lấy (10 cây sắt).
func (f *fx) pickupPart() booking.Part {
	f.t.Helper()
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), sales.ShippingInput{Method: "later"}), booking.BookInput{})
	if err != nil {
		f.t.Fatal(err)
	}
	p := f.parts(b.ID)[0]
	if p.Col == booking.ColOrder {
		m, err := f.move(p, booking.ColPrep, nil)
		if err != nil {
			f.t.Fatal(err)
		}
		p = *m
	}
	return p
}

// 4.5: Lùi chuyến: hóa đơn phần hủy lý do "Lùi chuyến", thẻ về Soạn hàng trên chuyến; Xe đi lại ra hóa đơn mới;
// có thẻ đã giao thì chặn.
func TestDD4_LuiChuyen(t *testing.T) {
	f := newFx(t)
	b1, p1 := f.readyBooking()
	_, p2 := f.readyBooking()
	r := f.goRun(p1, p2)
	inv := *f.part(p1.ID).SaleOrderID
	if err := booking.BackRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version-1); !errors.Is(err, booking.ErrStale) {
		t.Errorf("lùi chuyến phiên bản cũ: %v", err)
	}
	if err := booking.BackRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	if o := f.order(inv); o.Status != sales.StatusCancelled || o.CancelReason != "Lùi chuyến" {
		t.Errorf("lùi chuyến: hóa đơn %s %q", o.Status, o.CancelReason)
	}
	r = f.run(r.ID)
	if r.Step != "prep" || len(r.Parts) != 2 {
		t.Fatalf("lùi chuyến: %+v", r)
	}
	for _, id := range r.Parts {
		if p := f.part(id); p.Col != booking.ColPrep || p.SaleOrderID != nil || !p.Ready {
			t.Errorf("thẻ sau lùi chuyến: %+v", p)
		}
	}
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	if o := f.order(*f.part(p1.ID).SaleOrderID); o.Code != b1.Code+"-2" {
		t.Errorf("Xe đi lại: %s", o.Code)
	}
	if err := f.deliver(p2); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	var ie *booking.InputError
	if err := booking.BackRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); !errors.As(err, &ie) {
		t.Errorf("lùi chuyến có thẻ đã giao: %v", err)
	}
}

// Lùi thẻ Giao xong về Đang giao (bỏ liên ký, chuyến xong mở lại); quá ngày chỉ chủ (FR-321).
func TestDD4_LuiGiaoXong(t *testing.T) {
	f := newFx(t)
	_, p := f.readyBooking()
	r := f.goRun(p)
	if err := f.deliver(p); err != nil {
		t.Fatal(err)
	}
	cur := f.part(p.ID)
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatal(err)
	}
	cur = f.part(p.ID)
	if err := booking.BackDone(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatal(err)
	}
	if cur = f.part(p.ID); cur.Col != booking.ColRoad || cur.Signed || cur.SaleOrderID == nil {
		t.Errorf("lùi giao xong: %+v", cur)
	}
	if f.run(r.ID).Step != "road" {
		t.Error("lùi giao xong: chuyến phải về Đang giao")
	}
	if err := f.deliver(p); err != nil {
		t.Fatal(err)
	}
	staff, err := auth.CreateUser(f.ctx, f.tx, "nv_lui", "mat-khau-dai-1", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	cur = f.part(p.ID)
	later := f.now.Add(30 * time.Hour)
	var fe *auth.ForbiddenError
	if err := booking.BackDone(f.ctx, f.tx, staff, later, cur.ID, cur.Version); !errors.As(err, &fe) {
		t.Errorf("nhân viên lùi giao xong quá ngày: %v", err)
	}
	if err := booking.BackDone(f.ctx, f.tx, f.owner, later, cur.ID, cur.Version); err != nil {
		t.Errorf("chủ lùi giao xong quá ngày: %v", err)
	}
}

// 4.6: Khách đã lấy (hẹn lấy): ra hóa đơn phần, sang Xong; lấy một phần được; thẻ Xe nhà thì không.
func TestDD4_KhachDaLay(t *testing.T) {
	f := newFx(t)
	hp := f.pickupPart()
	line := hp.Qty
	var lid int64
	for k := range line {
		lid = k
	}
	got, err := booking.Pickup(f.ctx, f.tx, f.owner, f.now, hp.ID, hp.Version, map[int64]*big.Rat{lid: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Col != booking.ColDone || got.SaleOrderID == nil || !qtyIs(*got, lid, "4") {
		t.Fatalf("khách lấy một phần: %+v", got)
	}
	if o := f.order(*got.SaleOrderID); len(o.Lines) != 1 || o.Lines[0].Qty.Cmp(rat("4")) != 0 {
		t.Errorf("hóa đơn khách lấy: %+v", o.Lines)
	}
	c := f.byCol(hp.BookingID)
	if len(c["prep"]) != 1 || !qtyIs(c["prep"][0], lid, "6") {
		t.Errorf("phần còn lại: %+v", c["prep"])
	}
	f.balanced(hp.BookingID)
	_, own := f.readyBooking()
	var ie *booking.InputError
	if _, err := booking.Pickup(f.ctx, f.tx, f.owner, f.now, own.ID, own.Version, nil); !errors.As(err, &ie) {
		t.Errorf("Khách đã lấy thẻ Xe nhà: %v", err)
	}
}
