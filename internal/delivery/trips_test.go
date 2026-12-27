package delivery_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/delivery"
)

// Câu chuyện 2 (bước), 3 (gán người) của specs/004-giao-hang; FR-205, FR-206, FR-211; R4 [GH-02, GH-04].

func (f *fx) vehicle(plate string) int64 {
	f.t.Helper()
	v, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: plate, Name: "Xe tải nhỏ", Active: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return v.ID
}

func (f *fx) courier(name string) int64 {
	f.t.Helper()
	c, err := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: name, Active: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return c.ID
}

func (f *fx) step(trip int64, from, to string) error {
	f.now = f.now.Add(time.Minute)
	return delivery.Step(f.ctx, f.tx, f.staff, f.now, trip, from, to)
}

func (f *fx) mustStep(trip int64, from, to string) {
	f.t.Helper()
	if err := f.step(trip, from, to); err != nil {
		f.t.Fatalf("%s → %s: %v", from, to, err)
	}
}

func (f *fx) trip(id int64) *delivery.Trip {
	f.t.Helper()
	tr, err := delivery.Get(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return tr
}

func (f *fx) assign(trip int64, in delivery.AssignInput) error {
	return delivery.Assign(f.ctx, f.tx, f.staff, f.now, trip, in)
}

func i64(v int64) *int64 { return &v }

func wantInput(t *testing.T, err error, msg string) {
	t.Helper()
	var ie *delivery.InputError
	if !errors.As(err, &ie) || !strings.Contains(ie.Msg, msg) {
		t.Errorf("lỗi %v, muốn %q", err, msg)
	}
}

func TestGH2_3_BuocTuanTu(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai := f.vehicle("67C-123.45"), f.courier("Tài")
	f.mustStep(tr, "waiting", "prepared")
	g := f.trip(tr)
	if g.Step != "prepared" || g.PreparedAt == nil || !g.PreparedAt.Equal(f.now) || g.PreparedBy != "nv_gh" {
		t.Errorf("Đã soạn: %+v", g)
	}
	// 2.4: Xe đi khi chưa có xe, tài xế: phải gán.
	if err := f.step(tr, "prepared", "on_road"); !errors.Is(err, delivery.ErrNeedAssign) {
		t.Errorf("Xe đi chưa gán: %v, muốn ErrNeedAssign", err)
	}
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car}); err != nil {
		t.Fatal(err)
	}
	if err := f.step(tr, "prepared", "on_road"); !errors.Is(err, delivery.ErrNeedAssign) {
		t.Errorf("Xe đi có xe, chưa tài xế: %v", err)
	}
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	f.mustStep(tr, "prepared", "on_road")
	// Nhảy bước bị chặn: Giao xong từ Đã soạn (đã đi rồi), Xe đi lại.
	if err := f.step(tr, "prepared", "delivered"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("bước đã đổi: %v", err)
	}
	f.mustStep(tr, "on_road", "arrived") // Tới nơi: không đổi cột
	if g := f.trip(tr); g.Step != "on_road" || g.ArrivedAt == nil {
		t.Errorf("Tới nơi: %+v", g)
	}
	f.mustStep(tr, "on_road", "delivered")
	g = f.trip(tr)
	if g.Step != "delivered" || g.DeliveredAt == nil || g.Backfill || g.DepartedAt == nil || g.Vehicle != "67C-123.45 Xe tải nhỏ" || g.Driver != "Tài" {
		t.Errorf("Đã giao: %+v", g)
	}
	// Nhật ký: đủ ba bước, Tới nơi.
	var steps []string
	for _, r := range g.Log {
		if r.Field == "step" {
			steps = append(steps, r.NewText())
		}
	}
	if strings.Join(steps, ",") != "Đã soạn,Đang giao,Tới nơi,Đã giao" {
		t.Errorf("nhật ký bước: %q", steps)
	}
}

func TestGH2_3_NhayBuoc(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	for _, c := range []struct{ from, to string }{{"waiting", "on_road"}, {"waiting", "delivered"}, {"waiting", "arrived"}, {"waiting", "bay"}} {
		if err := f.step(tr, c.from, c.to); err == nil {
			t.Errorf("%s → %s được", c.from, c.to)
		}
	}
	if g := f.trip(tr); g.Step != "waiting" {
		t.Errorf("bước %s", g.Step)
	}
	// Đơn lùi ngày: bấm thẳng Giao xong được, ghi nhập bù; không cần gán người.
	tr = f.rawTripBack()
	f.mustStep(tr, "waiting", "delivered")
	if g := f.trip(tr); g.Step != "delivered" || !g.Backfill || g.PreparedAt == nil || g.DepartedAt == nil {
		t.Errorf("nhập bù: %+v", g)
	}
}

func TestGH2_5_LuiMotBuoc(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai := f.vehicle("67C-123.45"), f.courier("Tài")
	f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai})
	f.mustStep(tr, "waiting", "prepared")
	f.mustStep(tr, "prepared", "on_road")
	f.mustStep(tr, "on_road", "arrived")
	f.mustStep(tr, "on_road", "delivered")
	if err := delivery.MarkSigned(f.ctx, f.tx, f.staff, f.now, tr); err != nil {
		t.Fatal(err)
	}
	undo := func(from string) {
		t.Helper()
		if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, from); err != nil {
			t.Fatalf("lùi từ %s: %v", from, err)
		}
	}
	undo("delivered")
	g := f.trip(tr)
	if g.Step != "on_road" || g.DeliveredAt != nil || g.SignedAt != nil || g.ArrivedAt == nil {
		t.Errorf("lùi từ Đã giao: %+v", g)
	}
	// Thẻ đã Tới nơi gửi bước thấy là "arrived" (review 25/12/2026): lùi theo "Đang giao" lúc đã Tới nơi bị chặn,
	// không thì hai máy cùng bấm Lùi sẽ lùi hai bước.
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "on_road"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("lùi Đang giao khi đã Tới nơi: %v", err)
	}
	undo("arrived") // bỏ Tới nơi trước
	if g := f.trip(tr); g.Step != "on_road" || g.ArrivedAt != nil {
		t.Errorf("lùi Tới nơi: %+v", g)
	}
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "arrived"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("máy thứ hai lùi Tới nơi lần nữa: %v", err)
	}
	// Tới nơi khi máy khác vừa bỏ Tới nơi rồi bấm lại: bấm theo bước thấy.
	f.mustStep(tr, "on_road", "arrived")
	if err := f.step(tr, "on_road", "arrived"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("Tới nơi hai lần: %v", err)
	}
	undo("arrived")
	undo("on_road")
	if g := f.trip(tr); g.Step != "prepared" || g.DepartedAt != nil {
		t.Errorf("lùi Xe đi: %+v", g)
	}
	// Người khác đã lùi rồi: lùi theo bước cũ bị chặn.
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "on_road"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("lùi theo bước cũ: %v", err)
	}
	undo("prepared")
	if g := f.trip(tr); g.Step != "waiting" || g.PreparedAt != nil || g.Vehicle == "" {
		t.Errorf("lùi Đã soạn: %+v (gán người giữ nguyên)", g)
	}
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "waiting"); err == nil {
		t.Error("lùi từ Chờ soạn được")
	}
	// Nhật ký giữ cả lần bấm và lần lùi.
	n := 0
	for _, r := range f.trip(tr).Log {
		if r.Field == "step" {
			n++
		}
	}
	if n != 10 { // bấm Đã soạn, Xe đi, Tới nơi, Giao xong, Tới nơi lại; lùi Đã giao, Tới nơi hai lần, Xe đi, Đã soạn
		t.Errorf("nhật ký bước %d dòng, muốn 10 (5 lần bấm, 5 lần lùi)", n)
	}
}

// R4: hai người cùng bấm một bước: một lần ghi, người sau ErrStepChanged.
func TestGH2_R4_HaiNguoiCungBam(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	f.mustStep(tr, "waiting", "prepared")
	if err := f.step(tr, "waiting", "prepared"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("bấm lần hai: %v", err)
	}
	n := 0
	for _, r := range f.trip(tr).Log {
		if r.Field == "step" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("nhật ký %d dòng, muốn 1", n)
	}
	// Tới nơi hai lần: lần sau ErrStepChanged.
	car, tai := f.vehicle("67C-1"), f.courier("Tài")
	f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai})
	f.mustStep(tr, "prepared", "on_road")
	f.mustStep(tr, "on_road", "arrived")
	if err := f.step(tr, "on_road", "arrived"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("Tới nơi lần hai: %v", err)
	}
}

func TestGH3_1_GanNguoi(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai, hau, loc := f.vehicle("67C-123.45"), f.courier("Tài"), f.courier("Hậu"), f.courier("Lộc")
	// Phụ trùng tài xế bị chặn.
	wantInput(t, f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai, Helpers: []int64{hau, tai}}), "trùng tài xế")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai, Helpers: []int64{loc, hau, hau}}); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	if len(g.Helpers) != 2 || g.Helpers[0].Name != "Hậu" || g.Helpers[1].Name != "Lộc" {
		t.Errorf("phụ: %+v", g.Helpers)
	}
	// Người ngưng dùng không gán mới được; đã gán thì giữ khi gán lại.
	f.exec(`UPDATE employees SET active = false WHERE id = $1`, loc)
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai, Helpers: []int64{hau, loc}}); err != nil {
		t.Errorf("giữ phụ đã ngưng dùng: %v", err)
	}
	wantInput(t, f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &loc}), "ngưng dùng")
	f.exec(`UPDATE vehicles SET active = false WHERE id = $1`, car)
	if g := f.trip(tr); g.Vehicle != "67C-123.45 Xe tải nhỏ" {
		t.Errorf("xe ngưng dùng giữa chuyến: %q", g.Vehicle)
	}
	// Nhật ký: ai, cũ, mới.
	var got []string
	for _, r := range f.trip(tr).Log {
		if r.Field != "step" {
			got = append(got, r.Field+":"+r.OldText()+"→"+r.NewText())
		}
	}
	want := "vehicle:→67C-123.45 Xe tải nhỏ|driver:→Tài|helpers:→Hậu, Lộc"
	if strings.Join(got, "|") != want {
		t.Errorf("nhật ký gán:\n%s\nmuốn\n%s", strings.Join(got, "|"), want)
	}
	if f.trip(tr).Log[0].ActorName != "nv_gh" {
		t.Error("nhật ký thiếu người")
	}
}

func TestGH3_2_XeNgoai(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	f.exec(`UPDATE deliveries SET method = 'outside' WHERE order_id = (SELECT order_id FROM delivery_trips WHERE id = $1)`, tr)
	hau := f.courier("Hậu")
	f.mustStep(tr, "waiting", "prepared")
	if err := f.step(tr, "prepared", "on_road"); !errors.Is(err, delivery.ErrNeedAssign) {
		t.Errorf("Xe ngoài chưa có người chở: %v", err)
	}
	if err := f.assign(tr, delivery.AssignInput{Carrier: " Chú Bảy · 0900 000 777 ", Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	f.mustStep(tr, "prepared", "on_road")
	f.mustStep(tr, "on_road", "delivered")
	g := f.trip(tr)
	if g.Carrier != "Chú Bảy · 0900 000 777" || g.CarrierFee != nil || !g.NeedFee() || len(g.Helpers) != 1 {
		t.Errorf("xe ngoài đã giao: %+v", g)
	}
	// 3.3: sau Đã giao không đổi người.
	wantInput(t, f.assign(tr, delivery.AssignInput{Carrier: "Anh Tám"}), "Đã giao")
	// 3.2: Xe thu sửa được sau Đã giao, mỗi lần ghi nhật ký; âm bị chặn.
	for _, fee := range []*int64{i64(60000), i64(70000), nil} {
		if err := delivery.SetCarrierFee(f.ctx, f.tx, f.staff, f.now, tr, fee); err != nil {
			t.Fatal(err)
		}
	}
	wantInput(t, delivery.SetCarrierFee(f.ctx, f.tx, f.staff, f.now, tr, i64(-1)), "âm")
	if err := delivery.SetCarrierFee(f.ctx, f.tx, f.staff, f.now, tr, i64(65000)); err != nil {
		t.Fatal(err)
	}
	var fees []string
	for _, r := range f.trip(tr).Log {
		if r.Field == "carrier_fee" {
			fees = append(fees, r.OldText()+"→"+r.NewText())
		}
	}
	if strings.Join(fees, "|") != "→60.000|60.000→70.000|70.000→|→65.000" {
		t.Errorf("nhật ký Xe thu: %q", fees)
	}
	if g := f.trip(tr); g.NeedFee() || *g.CarrierFee != 65000 {
		t.Errorf("đã ghi Xe thu: %+v", g)
	}
}

// Xe thu chỉ có ở chuyến Xe ngoài; Xe nhà không có người chở.
func TestGH3_2_XeNhaKhongCoXeThu(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	wantInput(t, delivery.SetCarrierFee(f.ctx, f.tx, f.staff, f.now, tr, i64(1000)), "Xe ngoài")
	car, tai := f.vehicle("67C-1"), f.courier("Tài")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai, Carrier: "Chú Bảy"}); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Carrier != "" || g.NeedFee() {
		t.Errorf("Xe nhà mà có người chở: %+v", g)
	}
}

func TestGH2_7_DaNhanLienKy(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	wantInput(t, delivery.MarkSigned(f.ctx, f.tx, f.staff, f.now, tr), "Đã giao")
	tr = f.rawTripBack()
	f.mustStep(tr, "waiting", "delivered")
	if err := delivery.MarkSigned(f.ctx, f.tx, f.staff, f.now, tr); err != nil {
		t.Fatal(err)
	}
	if err := delivery.MarkSigned(f.ctx, f.tx, f.staff, f.now, tr); err != nil {
		t.Errorf("bấm lần hai: %v", err)
	}
	g := f.trip(tr)
	if g.SignedAt == nil || g.SignedBy != "nv_gh" {
		t.Errorf("liên ký: %+v", g)
	}
	n := 0
	for _, r := range g.Log {
		if r.Field == "signed" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("nhật ký liên ký %d dòng, muốn 1", n)
	}
}

// Đơn đã hủy: không bấm bước, không gán; chuyến không có thì ErrNotFound; quyền bán hàng.
func TestGH2_9_DonHuyVaQuyen(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	if err := delivery.Step(f.ctx, f.tx, nil, f.now, tr, "waiting", "prepared"); err == nil {
		t.Error("không đăng nhập mà bấm được")
	}
	if err := f.step(987654, "waiting", "prepared"); !errors.Is(err, delivery.ErrNotFound) {
		t.Errorf("chuyến không có: %v", err)
	}
	f.exec(`UPDATE sale_orders SET status = 'cancelled', cancel_reason = 'nhầm', cancelled_by = $2, cancelled_at = now(), cancel_refund = 0
		WHERE id = (SELECT order_id FROM delivery_trips WHERE id = $1)`, tr, f.owner.ID)
	wantInput(t, f.step(tr, "waiting", "prepared"), "đã hủy")
	wantInput(t, f.assign(tr, delivery.AssignInput{Carrier: "x"}), "đã hủy")
}

// Bản vẽ 9 tab B: khung Gán người đổi được Xe nhà ↔ Xe ngoài trước Đã giao; nhật ký ghi cách giao cũ, mới.
func TestGH3_DoiCachGiao(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai := f.vehicle("67C-1"), f.courier("Tài")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if err := f.assign(tr, delivery.AssignInput{Method: "outside", Carrier: "Chú Bảy", CarrierFee: i64(60000), VehicleID: &car}); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	if g.Info.Method != "outside" || g.VehicleID != nil || g.DriverID != nil || g.Carrier != "Chú Bảy" || *g.CarrierFee != 60000 {
		t.Errorf("sang Xe ngoài: %+v", g)
	}
	var log []string
	for _, r := range g.Log {
		log = append(log, r.Field+":"+r.OldText()+"→"+r.NewText())
	}
	if want := "method:Xe nhà→Xe ngoài"; !strings.Contains(strings.Join(log, "|"), want) {
		t.Errorf("nhật ký: %q, muốn có %q", log, want)
	}
	wantInput(t, f.assign(tr, delivery.AssignInput{Method: "pickup"}), "Cách giao")
	if err := f.assign(tr, delivery.AssignInput{Method: "own", VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Info.Method != "own" || g.Carrier != "" || g.CarrierFee != nil || g.Driver != "Tài" {
		t.Errorf("về Xe nhà: %+v", g)
	}
}

// Review 25/12/2026: chuyến Đang giao thì Gán người không bỏ trống được xe, tài xế (Xe ngoài: người chở), như lúc
// bấm Xe đi; đổi sang người khác vẫn được.
func TestGH3_DangGiaoKhongBoTrongNguoi(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai, hau := f.vehicle("67C-123.45"), f.courier("Tài"), f.courier("Hậu")
	f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai})
	f.mustStep(tr, "waiting", "prepared")
	f.mustStep(tr, "prepared", "on_road")
	for name, in := range map[string]delivery.AssignInput{
		"bỏ tài xế":          {VehicleID: &car},
		"bỏ xe":              {DriverID: &tai},
		"Xe ngoài không chở": {Method: "outside"},
	} {
		if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, tr, in); !errors.Is(err, delivery.ErrNeedAssign) {
			t.Errorf("%s: %v, muốn ErrNeedAssign", name, err)
		}
	}
	f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &hau})
	if g := f.trip(tr); g.Driver != "Hậu" {
		t.Errorf("đổi tài xế khi đang giao: %q", g.Driver)
	}
	f.assign(tr, delivery.AssignInput{Method: "outside", Carrier: "Chú Bảy"})
	if g := f.trip(tr); g.Info.Method != "outside" || g.Carrier != "Chú Bảy" {
		t.Errorf("đổi sang Xe ngoài có người chở: %+v", g)
	}
	// Chưa đi thì bỏ trống được (gán sau).
	tr2 := f.rawTrip()
	f.assign(tr2, delivery.AssignInput{VehicleID: &car, DriverID: &tai})
	f.assign(tr2, delivery.AssignInput{})
}
