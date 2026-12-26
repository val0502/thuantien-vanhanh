package booking_test

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/catalog"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Bảng Chờ giao (T017, câu chuyện 6, research R5, R7, FR-317) [GH-02].

func (f *fx) board() *booking.Board {
	f.t.Helper()
	b, err := booking.GetBoard(f.ctx, f.tx, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

// col trả cột key của bảng.
func col(b *booking.Board, key string) *booking.Column {
	for i := range b.Cols {
		if b.Cols[i].Key == key {
			return &b.Cols[i]
		}
	}
	return nil
}

// allCards: mọi thẻ của cột (ngoài khung và trong khung chuyến).
func allCards(c *booking.Column) []booking.Card {
	out := append([]booking.Card{}, c.Cards...)
	for _, r := range c.Runs {
		out = append(out, r.Cards...)
	}
	return out
}

func hasPart(cs []booking.Card, id int64) bool {
	for _, c := range cs {
		if c.PartID == id {
			return true
		}
	}
	return false
}

// legacy lập đơn giao kiểu 0.5.0 (hóa đơn + chuyến một đơn) rồi đưa chuyến tới bước step.
func (f *fx) legacy(step string) (orderID, tripID int64) {
	f.t.Helper()
	d, err := sales.NewDraft(f.ctx, f.tx, f.owner, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	p, err := catalog.GetProductByCode(f.ctx, f.tx, "SH-3X6-12")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := sales.AddDraftLine(f.ctx, f.tx, f.owner, f.now, d.ID, sales.DraftLineAdd{ProductID: p.ID, Qty: units.MustDecimal("2")}); err != nil {
		f.t.Fatal(err)
	}
	o, err := sales.Pay(f.ctx, f.tx, f.owner, f.now, d.ID, sales.Payment{Cash: 100000000})
	if err != nil {
		f.t.Fatal(err)
	}
	v, dr, _ := f.crew()
	if err := delivery.CreateForOrder(f.ctx, f.tx, f.owner.ID, f.now, o.ID, delivery.Info{Method: "own", Address: "Ấp cũ",
		Phone: "0900 000 001", Date: f.now}, delivery.AssignInput{VehicleID: &v, DriverID: &dr}); err != nil {
		f.t.Fatal(err)
	}
	t, err := delivery.TripOf(f.ctx, f.tx, o.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
		if t.Step == step {
			break
		}
		if err := delivery.Step(f.ctx, f.tx, f.owner, f.now, t.ID, s[0], s[1]); err != nil {
			f.t.Fatal(err)
		}
		t.Step = s[1]
	}
	return o.ID, t.ID
}

// Bốn cột; đơn cũ 004 đúng cột (Chờ soạn, Đã soạn → Soạn hàng; không ở Đơn đặt); phần gone không hiện; thẻ trong
// khung chuyến đúng cột; nhãn "phần n" khi đơn có từ hai phần; tóm tắt hàng.
func TestDD6_Bang(t *testing.T) {
	f := newFx(t)
	_, wait := f.legacy("waiting")
	_, prep := f.legacy("prepared")
	_, road := f.legacy("on_road")
	b, sat, ton, p := f.bigBooking()
	moved, err := f.move(p, booking.ColPrep, map[int64]*big.Rat{ton: rat("40")})
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	r, err := booking.NewRun(f.ctx, f.tx, f.owner, f.now, []booking.PartRef{ref(f.part(moved.ID))})
	if err != nil {
		t.Fatal(err)
	}
	bd := f.board()
	var keys []string
	for _, c := range bd.Cols {
		keys = append(keys, c.Key+":"+c.Label)
	}
	if got := strings.Join(keys, ", "); got != "order:Đơn đặt, prep:Soạn hàng, road:Đang giao, done:Xong hôm nay" {
		t.Fatalf("cột: %s", got)
	}
	legacyIn := func(key string, trip int64) bool {
		for _, c := range allCards(col(bd, key)) {
			if c.Legacy != nil && c.Legacy.TripID == trip {
				return true
			}
		}
		return false
	}
	if !legacyIn("prep", wait) || !legacyIn("prep", prep) || !legacyIn("road", road) || legacyIn("order", wait) {
		t.Errorf("đơn cũ: chờ soạn %v, đã soạn %v, đang giao %v", legacyIn("prep", wait), legacyIn("prep", prep), legacyIn("road", road))
	}
	order := col(bd, "order")
	if len(order.Cards) != 1 || order.Cards[0].PartID != p.ID || order.Cards[0].PartLabel != "phần 1" || order.Cards[0].Code != b.Code {
		t.Fatalf("cột Đơn đặt: %+v", order.Cards)
	}
	if g := strings.Join(order.Cards[0].Goods, " | "); !strings.Contains(g, "10 ") || !strings.Contains(g, "20,5") {
		t.Errorf("tóm tắt hàng: %q", g)
	}
	pc := col(bd, "prep")
	if len(pc.Runs) != 1 || pc.Runs[0].Run.ID != r.ID || !hasPart(pc.Runs[0].Cards, moved.ID) || hasPart(pc.Cards, moved.ID) {
		t.Fatalf("khung chuyến ở Soạn hàng: %+v", pc.Runs)
	}
	if c := pc.Runs[0].Cards[0]; c.PartLabel != "phần 2" || !c.Ready || c.RunColor != r.Color {
		t.Errorf("thẻ trong khung: %+v", c)
	}
	if pc.Count != 3 || order.Count != 1 {
		t.Errorf("số thẻ: Soạn hàng %d, Đơn đặt %d", pc.Count, order.Count)
	}
	// Gom lại về một phần: không còn nhãn phần, phần gone không hiện.
	if err := booking.Unrun(f.ctx, f.tx, f.owner, f.now, moved.ID, f.part(moved.ID).Version); err != nil {
		t.Fatal(err)
	}
	if _, err := f.move(f.part(moved.ID), booking.ColOrder, nil); err != nil {
		t.Fatal(err)
	}
	bd = f.board()
	if order = col(bd, "order"); len(order.Cards) != 1 || order.Cards[0].PartLabel != "" || hasPart(allCards(col(bd, "prep")), moved.ID) {
		t.Errorf("sau gom: %+v", order.Cards)
	}
	_ = sat
}

// Xe đi, giao xong: khung chuyến sang Đang giao; thẻ xong hôm nay ở Xong hôm nay (còn màu chuyến), chuyến xong thì
// khung biến mất; thẻ xong hôm qua không hiện; còn nợ trên thẻ có hóa đơn.
func TestDD6_BangDangGiaoXong(t *testing.T) {
	f := newFx(t)
	_, p1 := f.readyBooking()
	_, p2 := f.readyBooking()
	r := f.goRun(p1, p2)
	bd := f.board()
	road := col(bd, "road")
	if len(road.Runs) != 1 || len(road.Runs[0].Cards) != 2 || len(road.Cards) != 0 {
		t.Fatalf("Đang giao: %+v", road)
	}
	if road.Runs[0].Cards[0].Debt == 0 {
		t.Error("thẻ đang giao chưa trả: phải hiện còn nợ")
	}
	if err := f.deliver(p1); err != nil {
		t.Fatal(err)
	}
	bd = f.board()
	if done := col(bd, "done"); len(done.Cards) != 1 || done.Cards[0].PartID != p1.ID || done.Cards[0].RunColor != r.Color {
		t.Errorf("Xong hôm nay: %+v", done.Cards)
	}
	if err := f.deliver(p2); err != nil {
		t.Fatal(err)
	}
	bd = f.board()
	if len(col(bd, "road").Runs) != 0 || len(col(bd, "done").Cards) != 2 {
		t.Errorf("chuyến xong: Đang giao %d khung, Xong %d thẻ", len(col(bd, "road").Runs), len(col(bd, "done").Cards))
	}
	f.now = f.now.Add(24 * time.Hour)
	if n := len(col(f.board(), "done").Cards); n != 0 {
		t.Errorf("hôm sau: Xong hôm nay còn %d thẻ", n)
	}
}

// 60 thẻ: dựng bảng dưới 300 ms.
func TestDD6_Bang60The(t *testing.T) {
	if testing.Short() {
		t.Skip("đo tốc độ")
	}
	f := newFx(t)
	for k := 0; k < 60; k++ {
		f.bigBooking()
	}
	f.board()
	start := time.Now()
	bd := f.board()
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("60 thẻ: %v", d)
	}
	if col(bd, "order").Count != 60 {
		t.Errorf("Đơn đặt: %d thẻ", col(bd, "order").Count)
	}
}
