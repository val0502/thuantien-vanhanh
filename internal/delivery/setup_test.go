package delivery_test

import (
	"errors"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

// Câu chuyện 4, bảng xe, người đi giao (specs/004-giao-hang; FR-209) [GH-03].

func inputMsg(err error) string {
	var ie *delivery.InputError
	if errors.As(err, &ie) {
		return ie.Msg
	}
	return ""
}

func TestGH4_1_ThemXe(t *testing.T) {
	f := newFx(t)
	v, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: " 67C-123.45 ", Name: "Xe tải nhỏ", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if v.Plate != "67C-123.45" || v.Name != "Xe tải nhỏ" || !v.Active {
		t.Errorf("xe = %+v", v)
	}
	if _, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "  ", Active: true}); inputMsg(err) != "Nhập biển số" {
		t.Errorf("biển số trống: %v", err)
	}
	if _, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67c-123.45", Active: true}); inputMsg(err) != "Biển số 67c-123.45 đã có" {
		t.Errorf("biển số trùng hoa thường: %v", err)
	}
	if _, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-12345", Active: true}); err != nil {
		t.Errorf("biển số khác dấu chấm là xe khác: %v", err)
	}
	// Sửa sang biển số của xe khác cũng báo trùng; sửa giữ nguyên biển số của chính nó thì được.
	other, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67H-111.22", Active: true})
	if _, err := delivery.UpdateVehicle(f.ctx, f.tx, f.owner, other.ID, delivery.VehicleInput{Plate: "67c-123.45 ", Active: true}); inputMsg(err) != "Biển số 67c-123.45 đã có" {
		t.Errorf("sửa trùng: %v", err)
	}
	if _, err := delivery.UpdateVehicle(f.ctx, f.tx, f.owner, v.ID, delivery.VehicleInput{Plate: "67C-123.45", Name: "Xe tải", Active: true}); err != nil {
		t.Errorf("sửa tên: %v", err)
	}
}

func TestGH4_2_ThemNguoi(t *testing.T) {
	f := newFx(t)
	c, err := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: " Tài ", Phone: "0900 100 001", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Tài" || c.Phone != "0900 100 001" {
		t.Errorf("người = %+v", c)
	}
	if _, err := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: " ", Active: true}); inputMsg(err) != "Nhập tên người đi giao" {
		t.Errorf("tên trống: %v", err)
	}
}

func TestGH4_3_NgungDung(t *testing.T) {
	f := newFx(t)
	v, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-123.45", Active: true})
	v2, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-678.90", Active: true})
	c, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Tài", Active: true})
	trip := f.rawTrip()
	f.exec(`UPDATE delivery_trips SET vehicle_id = $2, driver_id = $3 WHERE id = $1`, trip, v.ID, c.ID)
	if _, err := delivery.UpdateVehicle(f.ctx, f.tx, f.owner, v.ID, delivery.VehicleInput{Plate: "67C-123.45", Active: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := delivery.UpdateCourier(f.ctx, f.tx, f.owner, c.ID, delivery.CourierInput{Name: "Tài", Active: false}); err != nil {
		t.Fatal(err)
	}
	act, err := delivery.Vehicles(f.ctx, f.tx, true)
	if err != nil || len(act) != 1 || act[0].ID != v2.ID {
		t.Errorf("xe còn dùng: %+v, %v; muốn chỉ %s", act, err, v2.Plate)
	}
	all, _ := delivery.Vehicles(f.ctx, f.tx, false)
	if len(all) != 2 {
		t.Errorf("tất cả xe: %d, muốn 2", len(all))
	}
	for _, x := range all {
		if x.ID == v.ID && (x.Trips != 1 || x.Active) {
			t.Errorf("xe ngưng: %+v, muốn 1 chuyến, không còn dùng", x)
		}
	}
	cs, _ := delivery.Couriers(f.ctx, f.tx, true)
	if len(cs) != 0 {
		t.Errorf("người còn làm: %+v, muốn rỗng", cs)
	}
}

func TestGH4_4_XoaKhiChuaDiChuyen(t *testing.T) {
	f := newFx(t)
	v, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-123.45", Active: true})
	v2, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-678.90", Active: true})
	drv, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Tài", Active: true})
	help, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Hậu", Active: true})
	free, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Lộc", Active: true})
	trip := f.rawTrip()
	f.exec(`UPDATE delivery_trips SET vehicle_id = $2, driver_id = $3 WHERE id = $1`, trip, v.ID, drv.ID)
	f.exec(`INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2)`, trip, help.ID)
	const used = "Đã đi chuyến, chỉ ngưng dùng được"
	if err := delivery.DeleteVehicle(f.ctx, f.tx, f.owner, v.ID); inputMsg(err) != used {
		t.Errorf("xóa xe đã đi: %v", err)
	}
	if err := delivery.DeleteCourier(f.ctx, f.tx, f.owner, drv.ID); inputMsg(err) != used {
		t.Errorf("xóa tài xế đã đi: %v", err)
	}
	if err := delivery.DeleteCourier(f.ctx, f.tx, f.owner, help.ID); inputMsg(err) != used {
		t.Errorf("xóa người chỉ làm phụ: %v", err)
	}
	if err := delivery.DeleteVehicle(f.ctx, f.tx, f.owner, v2.ID); err != nil {
		t.Errorf("xóa xe chưa đi: %v", err)
	}
	if err := delivery.DeleteCourier(f.ctx, f.tx, f.owner, free.ID); err != nil {
		t.Errorf("xóa người chưa đi: %v", err)
	}
	if err := delivery.DeleteVehicle(f.ctx, f.tx, f.owner, v2.ID); !errors.Is(err, delivery.ErrNotFound) {
		t.Errorf("xóa lại: %v, muốn ErrNotFound", err)
	}
}

func TestGH4_5_NhanVienKhongSua(t *testing.T) {
	f := newFx(t)
	v, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-123.45", Active: true})
	c, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Tài", Active: true})
	var fe *auth.ForbiddenError
	for what, err := range map[string]error{
		"thêm xe": func() error {
			_, e := delivery.CreateVehicle(f.ctx, f.tx, f.staff, delivery.VehicleInput{Plate: "1", Active: true})
			return e
		}(),
		"sửa xe": func() error {
			_, e := delivery.UpdateVehicle(f.ctx, f.tx, f.staff, v.ID, delivery.VehicleInput{Plate: "1", Active: true})
			return e
		}(),
		"xóa xe": delivery.DeleteVehicle(f.ctx, f.tx, f.staff, v.ID),
		"thêm người": func() error {
			_, e := delivery.CreateCourier(f.ctx, f.tx, f.staff, delivery.CourierInput{Name: "X", Active: true})
			return e
		}(),
		"sửa người": func() error {
			_, e := delivery.UpdateCourier(f.ctx, f.tx, f.staff, c.ID, delivery.CourierInput{Name: "X", Active: true})
			return e
		}(),
		"xóa người": delivery.DeleteCourier(f.ctx, f.tx, f.staff, c.ID),
	} {
		if !errors.As(err, &fe) {
			t.Errorf("nhân viên %s: %v, muốn lỗi quyền", what, err)
		}
	}
	// Nhân viên xem danh sách để chọn thì được.
	if vs, err := delivery.Vehicles(f.ctx, f.tx, true); err != nil || len(vs) != 1 {
		t.Errorf("nhân viên xem xe: %v, %v", vs, err)
	}
}

// Biên: sửa không đổi gì không ghi nhật ký; đổi tên ghi một dòng cũ → mới.
func TestGH4_NhatKy(t *testing.T) {
	f := newFx(t)
	v, _ := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-123.45", Name: "Xe tải", Active: true})
	if _, err := delivery.UpdateVehicle(f.ctx, f.tx, f.owner, v.ID, delivery.VehicleInput{Plate: "67C-123.45", Name: "Xe tải", Active: true}); err != nil {
		t.Fatal(err)
	}
	rows, _ := audit.List(f.ctx, f.tx, audit.Vehicle, v.ID)
	if len(rows) != 1 || rows[0].Action != audit.Create {
		t.Fatalf("nhật ký sau sửa không đổi: %+v, muốn chỉ dòng tạo", rows)
	}
	delivery.UpdateVehicle(f.ctx, f.tx, f.owner, v.ID, delivery.VehicleInput{Plate: "67C-123.45", Name: "Xe ben", Active: false})
	rows, _ = audit.List(f.ctx, f.tx, audit.Vehicle, v.ID)
	if len(rows) != 3 || rows[1].Field != "name" || rows[1].OldText() != "Xe tải" || rows[1].NewText() != "Xe ben" || rows[2].Field != "active" {
		t.Errorf("nhật ký đổi tên, ngưng: %+v", rows)
	}
}
