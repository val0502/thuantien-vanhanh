package delivery_test

import (
	"errors"
	"testing"

	"thuantien/internal/delivery"
)

// Kéo thả thẻ (câu chuyện 8 tiêu chí 7, quyết định 33): tới trước nhiều cột ghi đủ bước, lùi chỉ một cột [GH-02].

func (f *fx) move(trip int64, from, to string) error {
	return delivery.Move(f.ctx, f.tx, f.staff, f.now, trip, from, to)
}

func stepLog(tr *delivery.Trip) []string {
	var out []string
	for _, r := range tr.Log {
		if r.Field == "step" {
			out = append(out, r.OldText()+" → "+r.NewText())
		}
	}
	return out
}

func TestGH8_Move_ToiTruocNhieuCot(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	v, tai := f.vehicle("67C-123.45"), f.courier("Tài")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if err := f.move(tr, "waiting", "delivered"); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	got := stepLog(g)
	if g.Step != "delivered" || len(got) != 3 || got[0] != "Chờ soạn → Đã soạn" || got[1] != "Đã soạn → Đang giao" || got[2] != "Đang giao → Đã giao" {
		t.Errorf("Chờ soạn sang Đã giao: bước %s, nhật ký %q", g.Step, got)
	}
}

func TestGH8_Move_ThieuNguoiThiKhongGhiGi(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	if err := f.move(tr, "waiting", "on_road"); !errors.Is(err, delivery.ErrNeedAssign) {
		t.Fatalf("kéo tới Đang giao thiếu người: %v", err)
	}
	if g := f.trip(tr); g.Step != "waiting" || len(stepLog(g)) != 0 {
		t.Errorf("thẻ về chỗ cũ, không ghi bước nào: %s %q", g.Step, stepLog(g))
	}
}

func TestGH8_Move_LuiMotCot(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	v, tai := f.vehicle("67C-123.45"), f.courier("Tài")
	if err := f.assign(tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if err := f.move(tr, "waiting", "on_road"); err != nil {
		t.Fatal(err)
	}
	if err := f.move(tr, "on_road", "waiting"); !isInput(err, "một cột") || f.trip(tr).Step != "on_road" {
		t.Errorf("lùi hai cột: %v", err)
	}
	f.mustStep(tr, "on_road", "arrived")
	// Thẻ Tới nơi vẫn ở cột Đang giao: kéo về Đã soạn là lùi một cột.
	if err := f.move(tr, "arrived", "prepared"); err != nil {
		t.Fatal(err)
	}
	if g := f.trip(tr); g.Step != "prepared" || g.ArrivedAt != nil {
		t.Errorf("Tới nơi về Đã soạn: %s %v", g.Step, g.ArrivedAt)
	}
	if err := f.move(tr, "waiting", "on_road"); !errors.Is(err, delivery.ErrStepChanged) {
		t.Errorf("máy khác vừa đổi: %v", err)
	}
	if err := f.move(tr, "prepared", "prepared"); err != nil {
		t.Errorf("thả lại cột cũ: %v", err)
	}
}

func TestGH8_Move_HenLayVaLuiNgay(t *testing.T) {
	f := newFx(t)
	tr := f.pickupTrip()
	if err := f.move(tr, "waiting", "on_road"); !isInput(err, "Đang giao") {
		t.Errorf("hẹn lấy kéo vào Đang giao: %v", err)
	}
	if err := f.move(tr, "waiting", "delivered"); err != nil {
		t.Fatal(err)
	}
	if got := stepLog(f.trip(tr)); len(got) != 2 || got[1] != "Đã soạn → Khách đã lấy" {
		t.Errorf("hẹn lấy kéo sang Xong: %q", got)
	}
	if err := f.move(tr, "delivered", "prepared"); err != nil || f.trip(tr).Step != "prepared" {
		t.Errorf("hẹn lấy lùi về Đã soạn: %v", err)
	}
	// Đơn lùi ngày: kéo thẳng sang Đã giao là Giao xong nhập bù (một bước).
	tb := f.rawTripBack()
	if err := f.move(tb, "waiting", "delivered"); err != nil {
		t.Fatal(err)
	}
	if got := stepLog(f.trip(tb)); len(got) != 1 || got[0] != "Chờ soạn → Đã giao (nhập bù)" {
		t.Errorf("đơn lùi ngày: %q", got)
	}
}
