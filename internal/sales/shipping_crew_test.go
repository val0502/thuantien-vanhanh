package sales_test

import (
	"errors"
	"fmt"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/booking"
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
	// Đơn đặt không có ô người nhận (người nhận là khách, quyết định 26 của 004).
	if b, err := f.book(d.ID, 209000); err != nil || b.Phone != "0900 000 019" {
		t.Fatalf("lưu đơn đặt: %+v, %v", b, err)
	}
}

// runOf trả chuyến chứa phần giao của đơn đặt bookingID.
func (f *fx) runOf(bookingID int64) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT run_id FROM parts WHERE booking_id = $1 AND run_id IS NOT NULL`, bookingID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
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
	b, err := f.book(d.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	run := f.runOf(b.ID)
	var step string
	var veh, drv *int64
	if err := f.tx.QueryRow(f.ctx, `SELECT step, vehicle_id, driver_id FROM runs WHERE id = $1`, run).Scan(&step, &veh, &drv); err != nil {
		t.Fatal(err)
	}
	if step != "prep" || veh == nil || *veh != v || drv == nil || *drv != tai ||
		f.count(`SELECT count(*) FROM run_helpers WHERE run_id = `+fmt.Sprint(run)) != 2 {
		t.Errorf("chuyến mang người: bước %s, xe %v, tài xế %v", step, veh, drv)
	}
	rows, err := audit.List(f.ctx, f.tx, audit.Run, run)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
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
	b, err := f.book(d.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	run := f.runOf(b.ID)
	var veh, drv *int64
	var carrier string
	if err := f.tx.QueryRow(f.ctx, `SELECT vehicle_id, driver_id, carrier FROM runs WHERE id = $1`, run).Scan(&veh, &drv, &carrier); err != nil {
		t.Fatal(err)
	}
	if veh != nil || drv != nil || carrier != "Chú Bảy" || f.count(`SELECT count(*) FROM run_helpers WHERE run_id = `+fmt.Sprint(run)) != 1 {
		t.Errorf("Xe ngoài: không xe, tài xế; có người chở, phụ: xe %v, tài xế %v, %q", veh, drv, carrier)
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
	var be *booking.InputError
	if _, err := f.book(d.ID, 209000); !errors.As(err, &be) {
		t.Fatalf("tài xế thôi dùng: %v, muốn lỗi nhập", err)
	}
	if n := f.count(`SELECT count(*) FROM sale_orders`) + f.count(`SELECT count(*) FROM bookings`); n != 0 {
		t.Errorf("không lưu đơn: có %d đơn", n)
	}
}
