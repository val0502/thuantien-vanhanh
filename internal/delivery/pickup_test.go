package delivery_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/delivery"
)

// Câu chuyện 9 của specs/004-giao-hang (phần thêm 2): chuyến hẹn lấy, đổi cách giao (FR-223–FR-225) [GH-01, GH-02].

// pickupTrip: chuyến hẹn lấy, không địa chỉ, không số.
func (f *fx) pickupTrip() int64 {
	f.t.Helper()
	tr := f.rawTrip()
	f.exec(`UPDATE deliveries SET method = 'pickup', address = '', phone = '' WHERE order_id = (SELECT order_id FROM delivery_trips WHERE id = $1)`, tr)
	return tr
}

func lastStep(tr *delivery.Trip) string {
	s := ""
	for _, r := range tr.Log {
		if r.Field == "step" {
			s = r.OldText() + " → " + r.NewText()
		}
	}
	return s
}

func isInput(err error, part string) bool {
	var ie *delivery.InputError
	return errors.As(err, &ie) && strings.Contains(ie.Msg, part)
}

func TestGH9_2_HenLayDaSoanKhachDaLay(t *testing.T) {
	f := newFx(t)
	tr := f.pickupTrip()
	f.mustStep(tr, "waiting", "prepared")
	if err := f.step(tr, "prepared", "on_road"); !isInput(err, "") || f.trip(tr).Step != "prepared" {
		t.Fatalf("hẹn lấy không có Đang giao: %v, bước %s", err, f.trip(tr).Step)
	}
	f.mustStep(tr, "prepared", "delivered")
	g := f.trip(tr)
	if g.Step != "delivered" || g.DeliveredAt == nil || g.DeliveredBy == "" || g.DepartedAt == nil {
		t.Errorf("Khách đã lấy: %+v", g)
	}
	if s := lastStep(g); s != "Đã soạn → Khách đã lấy" {
		t.Errorf("nhật ký bước: %q", s)
	}
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "delivered"); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Step != "prepared" || g.DepartedAt != nil || g.DeliveredAt != nil || lastStep(g) != "Khách đã lấy → Đã soạn" {
		t.Errorf("lùi Khách đã lấy về Đã soạn: bước %s, %q", g.Step, lastStep(g))
	}
	// Không có người đi giao.
	v := f.vehicle("67C-123.45")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &v}); !isInput(err, "") {
		t.Errorf("gán xe cho đơn hẹn lấy: %v", err)
	}
}

func TestGH9_4_DoiXeNhaXeNgoaiBoNguoiKhongHop(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	v, tai, hau := f.vehicle("67C-123.45"), f.courier("Tài"), f.courier("Hậu")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai, Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	f.mustStep(tr, "waiting", "prepared")
	cur := f.trip(tr).Info
	in := delivery.EditInput{Method: "outside", Address: cur.Address, Phone: cur.Phone, Date: cur.Date, Note: cur.Note}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	if g.Info.Method != "outside" || g.VehicleID != nil || g.DriverID != nil || len(g.Helpers) != 1 || g.Step != "prepared" {
		t.Errorf("Xe nhà → Xe ngoài: bỏ xe, tài xế, giữ phụ, giữ bước: %+v", g)
	}
	lf := logFields(g)
	if lf["method"] != "Xe nhà → Xe ngoài" || !strings.HasPrefix(lf["driver"], "Tài →") || strings.HasSuffix(lf["helpers"], "→ ") {
		t.Errorf("nhật ký đổi cách giao: %v", lf)
	}
	fee := int64(60000)
	if err := f.assign(tr, delivery.AssignInput{Carrier: "Chú Bảy", CarrierFee: &fee, Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	in.Method = "own"
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Info.Method != "own" || g.Carrier != "" || g.CarrierFee != nil || len(g.Helpers) != 1 {
		t.Errorf("Xe ngoài → Xe nhà: bỏ người chở, Xe thu: %+v", g)
	}
}

func TestGH9_5_DoiSangKhachTuLay(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	v, tai, hau := f.vehicle("67C-123.45"), f.courier("Tài"), f.courier("Hậu")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai, Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	f.mustStep(tr, "waiting", "prepared")
	cur := f.trip(tr).Info
	in := delivery.EditInput{Method: "pickup", Address: cur.Address, Phone: cur.Phone, Date: cur.Date}
	f.mustStep(tr, "prepared", "on_road")
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); !isInput(err, "Lùi về Đã soạn") {
		t.Errorf("Đang giao đổi sang Khách tự lấy: %v", err)
	}
	if err := delivery.Undo(f.ctx, f.tx, f.staff, f.now, tr, "on_road"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	if g.Info.Method != "pickup" || g.Step != "prepared" || g.VehicleID != nil || g.DriverID != nil || len(g.Helpers) != 0 ||
		g.Info.Address != cur.Address || g.Info.Phone != cur.Phone {
		t.Errorf("sang Khách tự lấy: giữ bước, địa chỉ, bỏ người: %+v", g)
	}
	if lf := logFields(g); lf["method"] != "Xe nhà → Khách lấy" {
		t.Errorf("nhật ký: %v", lf)
	}
	// Đã giao rồi thì không đổi cách giao.
	tr2 := f.pickupTrip()
	f.mustStep(tr2, "waiting", "prepared")
	f.mustStep(tr2, "prepared", "delivered")
	in2 := delivery.EditInput{Method: "own", Address: "Ấp 3", Phone: "0900", Date: cur.Date}
	if err := delivery.EditInfo(f.ctx, f.tx, f.owner, f.now, tr2, in2); !isInput(err, "") {
		t.Errorf("đã lấy rồi mà đổi cách giao: %v", err)
	}
}

func TestGH9_6_HenLaySangGiaoCanDiaChiSo(t *testing.T) {
	f := newFx(t)
	tr := f.pickupTrip()
	day := f.trip(tr).Info.Date
	// Vẫn hẹn lấy: dời ngày không cần địa chỉ, số.
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, delivery.EditInput{Date: day.AddDate(0, 0, 1)}); err != nil {
		t.Fatalf("dời ngày hẹn lấy: %v", err)
	}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, delivery.EditInput{Method: "own", Date: day}); !isInput(err, delivery.MsgInfoMissing) {
		t.Errorf("sang Xe nhà thiếu địa chỉ: %v", err)
	}
	own := "own"
	if err := f.assign(tr, delivery.AssignInput{Method: own}); !isInput(err, delivery.MsgInfoMissing) {
		t.Errorf("khối người: sang Xe nhà thiếu địa chỉ: %v", err)
	}
	if err := f.assign(tr, delivery.AssignInput{Method: "pickup"}); !isInput(err, "") {
		t.Errorf("khối người không đổi sang Khách tự lấy: %v", err)
	}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, delivery.EditInput{Method: "own", Address: "Ấp 7", Phone: "0911", Date: day}); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Info.Method != "own" || g.Info.Address != "Ấp 7" || g.Step != "waiting" {
		t.Errorf("hẹn lấy → Xe nhà: %+v", g.Info)
	}
}
