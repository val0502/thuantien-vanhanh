package sales_test

import (
	"errors"
	"testing"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 7 của specs/004-giao-hang (phần thêm 2) phía máy chủ: bỏ người nhận, chọn người đi giao lúc bán
// (FR-215–FR-217) [GH-02, GH-03].

func TestGH7_2_SoNhanLaSoKhach(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	d := f.shipDraft(a.ID, sales.ShippingInput{Method: "own"})
	if s := d.Shipping; s.Address != "Ấp 1" || s.Phone != "0900 000 019" {
		t.Errorf("chưa giao lần nào: điền số của khách %+v", s)
	}
	if _, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000}); err != nil {
		t.Fatal(err)
	}
	// Hóa đơn không ghi người nhận nữa (người nhận là khách, quyết định 26).
	if n := f.count(`SELECT count(*) FROM deliveries WHERE receiver <> ''`); n != 0 {
		t.Errorf("còn ghi người nhận: %d", n)
	}
}

func TestGH7_5_HoanThanhMangNguoi(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	v, tai, hau, loc := f.mkVehicle("67C-123.45"), f.mkCourier("Tài"), f.mkCourier("Hậu"), f.mkCourier("Lộc")
	in := giao
	in.VehicleID, in.DriverID, in.Helpers = &v, &tai, []int64{loc, hau, hau}
	d := f.shipDraft(a.ID, in)
	s := d.Shipping
	if s.VehicleID == nil || *s.VehicleID != v || s.DriverID == nil || *s.DriverID != tai || len(s.Helpers) != 2 {
		t.Fatalf("nháp lưu người: %+v", s)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := delivery.Get(f.ctx, f.tx, f.tripOf(o.ID))
	if err != nil {
		t.Fatal(err)
	}
	if tr.Step != "waiting" || tr.VehicleID == nil || *tr.VehicleID != v || tr.Driver != "Tài" || len(tr.Helpers) != 2 ||
		tr.Helpers[0].Name != "Hậu" || tr.Helpers[1].Name != "Lộc" {
		t.Errorf("chuyến mang người: bước %s, xe %v, tài xế %q, phụ %+v", tr.Step, tr.VehicleID, tr.Driver, tr.Helpers)
	}
	got := map[string]string{}
	for _, r := range tr.Log {
		if r.Field != "" {
			got[r.Field] = r.NewText()
		}
	}
	if got["driver"] != "Tài" || got["helpers"] != "Hậu, Lộc" || got["vehicle"] == "" {
		t.Errorf("nhật ký chuyến ghi người gán lúc lập: %+v", got)
	}

}

func TestGH7_5_XeNgoaiBoXeTaiXe(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	v, tai, hau := f.mkVehicle("67C-123.45"), f.mkCourier("Tài"), f.mkCourier("Hậu")
	in := giao
	in.Method, in.VehicleID, in.DriverID, in.Helpers, in.Carrier = "outside", &v, &tai, []int64{hau}, "Chú Bảy"
	d := f.shipDraft(a.ID, in)
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	tr, _ := delivery.Get(f.ctx, f.tx, f.tripOf(o.ID))
	if tr.VehicleID != nil || tr.DriverID != nil || tr.Carrier != "Chú Bảy" || len(tr.Helpers) != 1 {
		t.Errorf("Xe ngoài: không xe, tài xế; có người chở, phụ: %+v", tr)
	}
}

func TestGH7_4_PhuTrungTaiXe(t *testing.T) {
	f := newFx(t)
	tai := f.mkCourier("Tài")
	d := f.newDraft(f.staff)
	in := giao
	in.DriverID, in.Helpers = &tai, []int64{tai}
	var ie *sales.InputError
	if err := f.ship(d.ID, in); !errors.As(err, &ie) {
		t.Errorf("phụ trùng tài xế: %v, muốn lỗi nhập", err)
	}
}

func TestGH7_6_NguoiThoiDungThiBao(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	tai := f.mkCourier("Tài")
	in := giao
	in.DriverID = &tai
	d := f.shipDraft(a.ID, in)
	if _, err := delivery.UpdateCourier(f.ctx, f.tx, f.owner, tai, delivery.CourierInput{Name: "Tài", Active: false}); err != nil {
		t.Fatal(err)
	}
	var ie *sales.InputError
	if _, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000}); !errors.As(err, &ie) {
		t.Fatalf("tài xế thôi dùng: %v, muốn lỗi nhập", err)
	}
	if n := f.count(`SELECT count(*) FROM sale_orders`); n != 0 {
		t.Errorf("không lưu đơn: có %d đơn", n)
	}
}
