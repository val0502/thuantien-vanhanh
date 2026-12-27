package delivery_test

import (
	"errors"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

// specs/007-tai-khoan-phan-quyen FR-503, FR-504: thêm, sửa, xóa xe, người đi giao cần Quản lý nhân viên (Quản lý
// có, Thu ngân, Thủ kho không).
func TestQT3_6_QuyenXe(t *testing.T) {
	f := newFx(t)
	manager, err := auth.CreateUser(f.ctx, f.tx, "ql_xe", "mat-khau-dai-3", auth.RoleManager)
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := auth.CreateUser(f.ctx, f.tx, "tk_xe", "mat-khau-dai-4", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	v, err := delivery.CreateVehicle(f.ctx, f.tx, manager, delivery.VehicleInput{Plate: "67C-999.01", Active: true})
	if err != nil {
		t.Fatalf("Quản lý thêm xe: %v", err)
	}
	if _, err := delivery.CreateCourier(f.ctx, f.tx, manager, delivery.CourierInput{Name: "Tám", Active: true}); err != nil {
		t.Errorf("Quản lý thêm người đi giao: %v", err)
	}
	var fe *auth.ForbiddenError
	if _, err := delivery.UpdateVehicle(f.ctx, f.tx, keeper, v.ID, delivery.VehicleInput{Plate: "67C-999.02", Active: true}); !errors.As(err, &fe) {
		t.Errorf("Thủ kho sửa xe: muốn ForbiddenError, được %v", err)
	}
}
