package booking_test

import (
	"errors"
	"math/big"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 2 của specs/005-don-dat: tách phần, gom, soạn hàng (T008) [BH-06, GH-02].

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

// bigBooking: đơn đặt (Xe nhà) 10 cây SH-3X6-12 và 60,5 mét NANO9-394; trả đơn đặt, id dòng sắt, id dòng tôn,
// phần đầu (ở Đơn đặt).
func (f *fx) bigBooking() (*booking.Booking, int64, int64, booking.Part) {
	f.t.Helper()
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil {
		f.t.Fatal(err)
	}
	ps := f.parts(b.ID)
	if len(ps) != 1 || len(b.Lines) != 2 {
		f.t.Fatalf("đơn đặt: %d phần, %d dòng", len(ps), len(b.Lines))
	}
	return b, b.Lines[0].ID, b.Lines[1].ID, ps[0]
}

// addTon thêm q mét tôn NANO9-394 vào nháp d.
func (f *fx) addTon(d int64, q string) {
	f.t.Helper()
	p, err := catalog.GetProductByCode(f.ctx, f.tx, "NANO9-394")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := sales.AddDraftLine(f.ctx, f.tx, f.owner, f.now, d, sales.DraftLineAdd{ProductID: p.ID, Qty: units.MustDecimal(q)}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) parts(bookingID int64) []booking.Part {
	f.t.Helper()
	ps, err := booking.Parts(f.ctx, f.tx, bookingID)
	if err != nil {
		f.t.Fatal(err)
	}
	return ps
}

// byCol: các phần của đơn đặt theo cột.
func (f *fx) byCol(bookingID int64) map[string][]booking.Part {
	out := map[string][]booking.Part{}
	for _, p := range f.parts(bookingID) {
		out[p.Col] = append(out[p.Col], p)
	}
	return out
}

func (f *fx) balanced(bookingID int64) {
	f.t.Helper()
	if err := booking.CheckBalance(f.ctx, f.tx, bookingID); err != nil {
		f.t.Errorf("tổng số qua các phần lệch đơn đặt: %v", err)
	}
}

func qtyIs(p booking.Part, line int64, want string) bool {
	q, ok := p.Qty[line]
	if want == "" {
		return !ok
	}
	return ok && q.Cmp(rat(want)) == 0
}

func (f *fx) move(p booking.Part, to string, q map[int64]*big.Rat) (*booking.Part, error) {
	return booking.Move(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, to, q)
}

// 2.1–2.3, 2.5: tách 40 m tôn sang Soạn hàng (giữ số lẻ), rồi đưa phần còn lại sang: gom làm một; bỏ chọn về Đơn đặt.
func TestDD2_TachVaGom(t *testing.T) {
	f := newFx(t)
	b, sat, ton, p := f.bigBooking()
	moved, err := f.move(p, booking.ColPrep, map[int64]*big.Rat{ton: rat("40.25")})
	if err != nil {
		t.Fatal(err)
	}
	c := f.byCol(b.ID)
	if len(c["order"]) != 1 || len(c["prep"]) != 1 || c["prep"][0].ID != moved.ID {
		t.Fatalf("tách: %+v", c)
	}
	if o := c["order"][0]; o.ID != p.ID || !qtyIs(o, sat, "10") || !qtyIs(o, ton, "20.25") {
		t.Errorf("phần ở Đơn đặt: %+v", o.Qty)
	}
	if !qtyIs(c["prep"][0], ton, "40.25") || !qtyIs(c["prep"][0], sat, "") {
		t.Errorf("phần ở Soạn hàng: %+v", c["prep"][0].Qty)
	}
	f.balanced(b.ID)
	// Cả thẻ còn lại sang Soạn hàng: gom vào phần đã có ở đó, thẻ ở Đơn đặt hết.
	rest := c["order"][0]
	got, err := f.move(rest, booking.ColPrep, nil)
	if err != nil {
		t.Fatal(err)
	}
	c = f.byCol(b.ID)
	if len(c["order"]) != 0 || len(c["prep"]) != 1 || got.ID != c["prep"][0].ID {
		t.Fatalf("gom: %+v", c)
	}
	if g := c["prep"][0]; !qtyIs(g, sat, "10") || !qtyIs(g, ton, "60.5") {
		t.Errorf("gom: %+v", g.Qty)
	}
	if f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'part' AND field = 'merge'`) == 0 {
		t.Error("nhật ký không ghi gom")
	}
	f.balanced(b.ID)
	// 2.5: bỏ chọn 3 cây sắt về Đơn đặt.
	if _, err := f.move(c["prep"][0], booking.ColOrder, map[int64]*big.Rat{sat: rat("3")}); err != nil {
		t.Fatal(err)
	}
	c = f.byCol(b.ID)
	if len(c["order"]) != 1 || !qtyIs(c["order"][0], sat, "3") || !qtyIs(c["prep"][0], sat, "7") || !qtyIs(c["prep"][0], ton, "60.5") {
		t.Errorf("bỏ chọn về Đơn đặt: %+v", c)
	}
	f.balanced(b.ID)
}

// 2.4 và R6: Soạn xong; gom giữ dấu soạn xong chỉ khi cả hai đã soạn; Lùi đưa về Đơn đặt (gom, bỏ dấu).
func TestDD2_SoanXongVaLui(t *testing.T) {
	f := newFx(t)
	b, sat, ton, p := f.bigBooking()
	a, err := f.move(p, booking.ColPrep, map[int64]*big.Rat{sat: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, a.ID, a.Version); err != nil {
		t.Fatal(err)
	}
	if c := f.byCol(b.ID); !c["prep"][0].Ready {
		t.Fatal("soạn xong mà thẻ chưa có dấu")
	}
	ready := f.byCol(b.ID)["prep"][0]
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, ready.ID, ready.Version); err == nil {
		t.Error("soạn xong hai lần mà không báo")
	}
	// Phần chưa soạn tới gom với phần đã soạn: phần gom không còn dấu soạn xong.
	order := f.byCol(b.ID)["order"][0]
	if _, err := f.move(order, booking.ColPrep, map[int64]*big.Rat{ton: rat("10")}); err != nil {
		t.Fatal(err)
	}
	c := f.byCol(b.ID)
	if len(c["prep"]) != 1 || c["prep"][0].Ready || !qtyIs(c["prep"][0], ton, "10") || !qtyIs(c["prep"][0], sat, "4") {
		t.Fatalf("gom với phần chưa soạn: %+v", c["prep"])
	}
	// Hai phần cùng đã soạn: gom giữ dấu.
	g := c["prep"][0]
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, g.ID, g.Version); err != nil {
		t.Fatal(err)
	}
	g = f.byCol(b.ID)["prep"][0]
	half, err := f.move(g, booking.ColOrder, map[int64]*big.Rat{sat: rat("1")})
	if err != nil {
		t.Fatal(err)
	}
	if f.byCol(b.ID)["prep"][0].Ready != true {
		t.Error("tách bớt về Đơn đặt: phần còn ở Soạn hàng vẫn đã soạn")
	}
	if f.byCol(b.ID)["order"][0].Ready {
		t.Error("phần về Đơn đặt không giữ dấu soạn xong")
	}
	_ = half
	// Lùi: cả thẻ Soạn hàng về Đơn đặt, gom, bỏ dấu.
	g = f.byCol(b.ID)["prep"][0]
	if err := booking.Back(f.ctx, f.tx, f.owner, f.now, g.ID, g.Version); err != nil {
		t.Fatal(err)
	}
	c = f.byCol(b.ID)
	if len(c["prep"]) != 0 || len(c["order"]) != 1 || c["order"][0].Ready || !qtyIs(c["order"][0], sat, "10") || !qtyIs(c["order"][0], ton, "60.5") {
		t.Errorf("lùi về Đơn đặt: %+v", c)
	}
	f.balanced(b.ID)
}

// R6: phần đã lên xe không gom với phần mới tới Soạn hàng; rút món của phần trên xe về Đơn đặt thì phần còn lại
// giữ chuyến.
func TestDD2_KhongGomVoiPhanTrenXe(t *testing.T) {
	f := newFx(t)
	v := f.id(`INSERT INTO vehicles (plate, name, active) VALUES ('67C-999.98', 'Xe thử', true) RETURNING id`)
	ship := xeNha
	ship.VehicleID = &v
	d := f.draft(f.customer(), ship)
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	onRun := f.parts(b.ID)[0]
	if onRun.Col != booking.ColPrep || onRun.RunID == nil {
		t.Fatalf("phần trên xe: %+v", onRun)
	}
	line := b.Lines[0].ID
	back, err := f.move(onRun, booking.ColOrder, map[int64]*big.Rat{line: rat("4")})
	if err != nil {
		t.Fatal(err)
	}
	if back.RunID != nil || back.Col != booking.ColOrder {
		t.Errorf("phần rút về Đơn đặt: %+v", back)
	}
	if _, err := f.move(*back, booking.ColPrep, nil); err != nil {
		t.Fatal(err)
	}
	c := f.byCol(b.ID)
	if len(c["prep"]) != 2 {
		t.Fatalf("phần mới gom vào phần đã lên xe: %+v", c["prep"])
	}
	for _, p := range c["prep"] {
		if p.RunID != nil && !qtyIs(p, line, "6") || p.RunID == nil && !qtyIs(p, line, "4") {
			t.Errorf("phần: %+v", p)
		}
	}
	f.balanced(b.ID)
}

// 2.6, 2.7 và biên: số 0, âm, quá số, món không có trên thẻ, quá 3 số lẻ; phiên bản cũ; đơn đã đóng; cột sai.
func TestDD2_SoSaiVaPhienBan(t *testing.T) {
	f := newFx(t)
	b, sat, ton, p := f.bigBooking()
	var ie *booking.InputError
	for name, q := range map[string]map[int64]*big.Rat{
		"số 0":         {sat: rat("0")},
		"số âm":        {sat: rat("-1")},
		"quá số":       {ton: rat("60.6")},
		"món lạ":       {999999: rat("1")},
		"quá 3 số lẻ":  {ton: rat("1.0005")},
		"không có món": {},
	} {
		if _, err := f.move(p, booking.ColPrep, q); !errors.As(err, &ie) {
			t.Errorf("%s: %v, muốn lỗi nhập", name, err)
		}
	}
	if _, err := f.move(p, booking.ColOrder, nil); !errors.As(err, &ie) {
		t.Errorf("chuyển về đúng cột đang ở: %v", err)
	}
	if _, err := f.move(p, "road", nil); !errors.As(err, &ie) {
		t.Errorf("cột không cho: %v", err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version); !errors.As(err, &ie) {
		t.Errorf("soạn xong thẻ ở Đơn đặt: %v", err)
	}
	// Chọn hết = cả thẻ: không để thẻ rỗng, thẻ giữ id.
	all, err := f.move(p, booking.ColPrep, map[int64]*big.Rat{sat: rat("10"), ton: rat("60.5")})
	if err != nil {
		t.Fatal(err)
	}
	if all.ID != p.ID || len(f.parts(b.ID)) != 1 || f.count(`SELECT count(*) FROM parts WHERE booking_id = $1`, b.ID) != 1 {
		t.Errorf("chọn hết: phải chuyển cả thẻ, không thẻ rỗng")
	}
	// Phiên bản cũ (máy khác vừa đổi).
	if _, err := f.move(p, booking.ColOrder, nil); !errors.Is(err, booking.ErrStale) {
		t.Errorf("phiên bản cũ: %v", err)
	}
	if _, err := booking.Move(f.ctx, f.tx, f.owner, f.now, 999999, 0, booking.ColOrder, nil); !errors.Is(err, booking.ErrNotFound) {
		t.Errorf("phần không có: %v", err)
	}
	// Đơn đã đóng: không thao tác.
	if _, err := f.tx.Exec(f.ctx, `UPDATE bookings SET status = 'no_take', closed_at = now(), closed_by = $2, close_reason = 'x'
		WHERE id = $1`, b.ID, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	cur := f.parts(b.ID)[0]
	if _, err := f.move(cur, booking.ColOrder, nil); !errors.As(err, &ie) {
		t.Errorf("đơn đã đóng: %v", err)
	}
}
