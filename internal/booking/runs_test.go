package booking_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 3 của specs/005-don-dat: chuyến, lên xe một phần, Xe đi (T010) [BH-06, GH-02, GH-03].

// readyBooking: đơn đặt Xe nhà (10 cây sắt, 60,5 m tôn), cả thẻ ở Soạn hàng đã soạn xong.
func (f *fx) readyBooking() (*booking.Booking, booking.Part) {
	f.t.Helper()
	b, _, _, p := f.bigBooking()
	moved, err := f.move(p, booking.ColPrep, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		f.t.Fatal(err)
	}
	return b, f.part(moved.ID)
}

func (f *fx) part(id int64) booking.Part {
	f.t.Helper()
	p, err := booking.GetPart(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return *p
}

func (f *fx) run(id int64) *booking.Run {
	f.t.Helper()
	r, err := booking.GetRun(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func ref(p booking.Part) booking.PartRef { return booking.PartRef{ID: p.ID, Version: p.Version} }

// crew: xe, tài xế, phụ còn dùng.
func (f *fx) crew() (vehicle, driver, helper int64) {
	f.t.Helper()
	return f.id(`WITH old AS (SELECT id FROM vehicles WHERE plate = '67C-123.45'),
			ins AS (INSERT INTO vehicles (plate, name, active) SELECT '67C-123.45', 'Xe tải nhỏ', true
				WHERE NOT EXISTS (SELECT 1 FROM old) RETURNING id)
			SELECT id FROM old UNION ALL SELECT id FROM ins`),
		f.id(`INSERT INTO employees (name, job_id) VALUES ('Tài xế Một', (SELECT id FROM jobs WHERE name = 'Tài xế')) RETURNING id`),
		f.id(`INSERT INTO employees (name, job_id) VALUES ('Phụ Hai', (SELECT id FROM jobs WHERE name = 'Phụ xe')) RETURNING id`)
}

// 3.1, 3.3, 3.11: xếp hai thẻ hai đơn lên chuyến mới; thêm vào chuyến có sẵn; chuyến một thẻ vẫn là chuyến; màu
// chuyến kế 1..5 rồi lại 1.
func TestDD3_XepChuyen(t *testing.T) {
	f := newFx(t)
	b1, p1 := f.readyBooking()
	b2, p2 := f.readyBooking()
	r, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(p1), ref(p2)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Step != "prep" || len(r.Parts) != 2 || r.Method != "own" {
		t.Fatalf("chuyến mới: %+v", r)
	}
	for _, id := range []int64{p1.ID, p2.ID} {
		if p := f.part(id); p.RunID == nil || *p.RunID != r.ID || p.Col != booking.ColPrep || !p.Ready {
			t.Errorf("thẻ %d trên chuyến: %+v", id, p)
		}
	}
	_, p3 := f.readyBooking()
	if err := booking.AddToRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, []booking.PartRef{ref(p3)}); err != nil {
		t.Fatal(err)
	}
	if got := f.run(r.ID); len(got.Parts) != 3 {
		t.Errorf("thêm vào chuyến: %d thẻ", len(got.Parts))
	}
	colors := []int{f.run(r.ID).Color}
	for k := 0; k < 5; k++ {
		_, p := f.readyBooking()
		one, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(p)})
		if err != nil {
			t.Fatal(err)
		}
		if len(one.Parts) != 1 {
			t.Errorf("chuyến một thẻ: %+v", one)
		}
		colors = append(colors, one.Color)
	}
	if want := []int{1, 2, 3, 4, 5, 1}; !equalInts(colors, want) {
		t.Errorf("màu chuyến: %v, muốn %v", colors, want)
	}
	f.balanced(b1.ID)
	f.balanced(b2.ID)
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 3.5, 3.6: lên xe một phần (phần còn lại ở Soạn hàng giữ soạn xong); rút khỏi xe gom lại; chuyến rỗng sau rút
// cuối bị xóa.
func TestDD3_LenXeMotPhanVaRut(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	sat := b.Lines[0].ID
	on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, 0, map[int64]*big.Rat{sat: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	if on.RunID == nil || !qtyIs(*on, sat, "4") || !on.Ready || len(on.Qty) != 1 {
		t.Fatalf("phần lên xe: %+v", on)
	}
	rest := f.part(p.ID)
	if rest.RunID != nil || rest.Col != booking.ColPrep || !rest.Ready || !qtyIs(rest, sat, "6") {
		t.Errorf("phần còn lại: %+v", rest)
	}
	f.balanced(b.ID)
	// Lên tiếp chuyến đó thêm 1 cây: gom vào phần đã trên chuyến (cùng đơn, cùng chuyến).
	if _, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, rest.ID, rest.Version, *on.RunID, map[int64]*big.Rat{sat: rat("1")}); err != nil {
		t.Fatal(err)
	}
	if r := f.run(*on.RunID); len(r.Parts) != 1 || !qtyIs(f.part(r.Parts[0]), sat, "5") {
		t.Errorf("cùng đơn lên cùng chuyến phải gom: %+v", r.Parts)
	}
	// Rút khỏi xe: về Soạn hàng, gom với phần ở đó; chuyến rỗng bị xóa.
	cur := f.part(f.run(*on.RunID).Parts[0])
	if err := booking.Unrun(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatal(err)
	}
	c := f.byCol(b.ID)
	if len(c["prep"]) != 1 || c["prep"][0].RunID != nil || !qtyIs(c["prep"][0], sat, "10") || !c["prep"][0].Ready {
		t.Errorf("rút khỏi xe: %+v", c["prep"])
	}
	if n := f.count(`SELECT count(*) FROM runs WHERE id = $1`, *on.RunID); n != 0 {
		t.Error("chuyến rỗng sau rút cuối chưa bị xóa")
	}
	f.balanced(b.ID)
	// Đưa về Đơn đặt thẻ đang trên chuyến (T009) cũng xóa chuyến rỗng.
	p = c["prep"][0]
	r, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(p)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.move(f.part(p.ID), booking.ColOrder, nil); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM runs WHERE id = $1`, r.ID); n != 0 {
		t.Error("về Đơn đặt: chuyến rỗng chưa bị xóa")
	}
}

// 3.10: Bỏ xếp đưa mọi thẻ về Soạn hàng (gom theo đơn), xóa chuyến, ghi nhật ký.
func TestDD3_BoXep(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	sat := b.Lines[0].ID
	on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, 0, map[int64]*big.Rat{sat: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	_, p2 := f.readyBooking()
	r := f.run(*on.RunID)
	if err := booking.AddToRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, []booking.PartRef{ref(p2)}); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	if err := booking.BreakRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version-1); !errors.Is(err, booking.ErrStale) {
		t.Errorf("bỏ xếp chuyến phiên bản cũ: %v", err)
	}
	if err := booking.BreakRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM runs WHERE id = $1`, r.ID); n != 0 {
		t.Error("bỏ xếp mà chuyến còn")
	}
	if c := f.byCol(b.ID); len(c["prep"]) != 1 || c["prep"][0].RunID != nil || !qtyIs(c["prep"][0], sat, "10") {
		t.Errorf("bỏ xếp: thẻ phải về Soạn hàng gom lại: %+v", c["prep"])
	}
	if f.part(p2.ID).RunID != nil {
		t.Error("bỏ xếp: thẻ đơn khác còn trên chuyến")
	}
	if f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'run' AND entity_id = $1 AND field = 'break'`, r.ID) != 1 {
		t.Error("bỏ xếp không ghi nhật ký")
	}
}

// 3.7, 3.8, 3.4, 3.9: người đi giao như 004; Xe đi thiếu người hoặc còn thẻ chưa soạn thì không đổi gì; đủ thì mọi
// thẻ sang Đang giao, mỗi thẻ một hóa đơn phần đúng dòng.
func TestDD3_NguoiDiGiaoVaXeDi(t *testing.T) {
	f := newFx(t)
	b1, p1 := f.readyBooking()
	b2, p2 := f.readyBooking()
	sat := b1.Lines[0].ID
	on, err := booking.SplitToRun(f.ctx, f.tx, f.owner, f.now, p1.ID, p1.Version, 0, map[int64]*big.Rat{sat: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	r := f.run(*on.RunID)
	if err := booking.AddToRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, []booking.PartRef{ref(p2)}); err != nil {
		t.Fatal(err)
	}
	v, d, h := f.crew()
	r = f.run(r.ID)
	var ie *booking.InputError
	if err := booking.SetCrew(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, delivery.AssignInput{VehicleID: &v, DriverID: &d, Helpers: []int64{d}}); !errors.As(err, &ie) {
		t.Errorf("phụ trùng tài xế: %v", err)
	}
	// Thiếu tài xế: Xe đi không đổi gì.
	if err := booking.SetCrew(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, delivery.AssignInput{VehicleID: &v, Helpers: []int64{h}}); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	if r.VehicleID == nil || *r.VehicleID != v || len(r.Helpers) != 1 {
		t.Errorf("người đi giao chưa lưu: %+v", r)
	}
	if f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'run' AND entity_id = $1 AND field IN ('vehicle', 'helpers')`, r.ID) != 2 {
		t.Error("đổi người đi giao không ghi nhật ký")
	}
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); !errors.Is(err, booking.ErrNeedCrew) {
		t.Errorf("Xe đi thiếu tài xế: %v", err)
	}
	if err := booking.SetCrew(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, delivery.AssignInput{VehicleID: &v, DriverID: &d, Helpers: []int64{h}}); err != nil {
		t.Fatal(err)
	}
	// Còn thẻ chưa soạn xong (gom phần chưa soạn vào phần trên xe không được: thêm thẻ chưa soạn của đơn khác).
	b3, _, _, p3 := f.bigBooking()
	p3m, err := f.move(p3, booking.ColPrep, nil)
	if err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	if err := booking.AddToRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version, []booking.PartRef{ref(*p3m)}); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	err = booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version)
	if !errors.As(err, &ie) || !strings.Contains(ie.Msg, "còn 1 thẻ chưa soạn xong") {
		t.Errorf("Xe đi còn thẻ chưa soạn: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM sale_orders WHERE booking_id IN ($1, $2, $3)`, b1.ID, b2.ID, b3.ID); n != 0 {
		t.Errorf("Xe đi lỗi mà ra %d hóa đơn", n)
	}
	if err := booking.Unrun(f.ctx, f.tx, f.owner, f.now, p3m.ID, f.part(p3m.ID).Version); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	r = f.run(r.ID)
	if r.Step != "road" {
		t.Errorf("Xe đi: chuyến ở bước %s", r.Step)
	}
	for _, id := range r.Parts {
		p := f.part(id)
		if p.Col != booking.ColRoad || p.SaleOrderID == nil {
			t.Errorf("thẻ %d sau Xe đi: %+v", id, p)
			continue
		}
		o, err := sales.Get(f.ctx, f.tx, *p.SaleOrderID)
		if err != nil {
			t.Fatal(err)
		}
		if p.BookingID == b1.ID {
			if o.Code != b1.Code+"-1" || len(o.Lines) != 1 || o.Lines[0].Qty.Cmp(rat("4")) != 0 {
				t.Errorf("hóa đơn phần đơn 1: %s %d dòng", o.Code, len(o.Lines))
			}
		} else if o.Code != b2.Code+"-1" || len(o.Lines) != 2 || o.AmountDue != b2.AmountDue {
			t.Errorf("hóa đơn phần đơn 2: %s %d dòng %d/%d", o.Code, len(o.Lines), o.AmountDue, b2.AmountDue)
		}
	}
	// Phần còn lại của đơn 1 ở Soạn hàng vẫn soạn xong; đã đi rồi không Xe đi lại, không bỏ xếp.
	if c := f.byCol(b1.ID); len(c["prep"]) != 1 || !c["prep"][0].Ready {
		t.Errorf("phần ở lại: %+v", c["prep"])
	}
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); !errors.As(err, &ie) {
		t.Errorf("Xe đi hai lần: %v", err)
	}
	if err := booking.BreakRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); !errors.As(err, &ie) {
		t.Errorf("bỏ xếp chuyến đã đi: %v", err)
	}
	f.balanced(b1.ID)
	f.balanced(b2.ID)
}

// 3.12 và biên: thẻ hẹn lấy không lên xe; thẻ ở Đơn đặt không lên xe; hai máy xếp một thẻ vào hai chuyến.
func TestDD3_KhongLenXe(t *testing.T) {
	f := newFx(t)
	hk, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), sales.ShippingInput{Method: "later"}), booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	hp := f.parts(hk.ID)[0]
	if hp.Col == booking.ColOrder {
		m, err := f.move(hp, booking.ColPrep, nil)
		if err != nil {
			t.Fatal(err)
		}
		hp = *m
	}
	var ie *booking.InputError
	if _, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(hp)}); !errors.As(err, &ie) {
		t.Errorf("thẻ hẹn lấy lên xe: %v", err)
	}
	_, _, _, op := f.bigBooking()
	if _, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(op)}); !errors.As(err, &ie) {
		t.Errorf("thẻ ở Đơn đặt lên xe: %v", err)
	}
	if _, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, nil); !errors.As(err, &ie) {
		t.Errorf("chuyến không thẻ: %v", err)
	}
	_, p := f.readyBooking()
	if _, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(p)}); err != nil {
		t.Fatal(err)
	}
	if _, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(p)}); !errors.Is(err, booking.ErrStale) {
		t.Errorf("máy sau xếp cùng thẻ: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM runs`); n != 1 {
		t.Errorf("máy sau lỗi mà vẫn lập chuyến: %d chuyến", n)
	}
}
