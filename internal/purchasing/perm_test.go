package purchasing_test

import (
	"errors"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/purchasing"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 3.6, FR-504: lập phiếu nhập, NCC, phiếu chi cần Lập phiếu nhập (Thu
// ngân không có, Thủ kho có); hủy phiếu nhập cần Hủy phiếu nhập (Thủ kho không có).
func TestQT3_6_QuyenNhapHang(t *testing.T) {
	f := sampleFx(t)
	cashier, err := auth.CreateUser(f.ctx, f.tx, "tn_nhap", "mat-khau-dai-3", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := auth.CreateUser(f.ctx, f.tx, "tk_nhap", "mat-khau-dai-4", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := func(what string, err error) {
		t.Helper()
		var fe *auth.ForbiddenError
		if !errors.As(err, &fe) {
			t.Errorf("%s: muốn ForbiddenError, được %v", what, err)
		}
	}
	sup := f.supplier("Thép Miền Tây")
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1187480))
	_, err = purchasing.CreatePurchase(f.ctx, f.tx, cashier, f.now, in)
	forbidden("Thu ngân lập phiếu nhập", err)
	_, err = purchasing.CreateSupplier(f.ctx, f.tx, cashier, f.now, purchasing.SupplierInput{Name: "NCC khác"})
	forbidden("Thu ngân thêm NCC", err)
	_, err = purchasing.UpdateSupplier(f.ctx, f.tx, cashier, f.now, sup.ID, purchasing.SupplierInput{Name: "Đổi"})
	forbidden("Thu ngân sửa NCC", err)
	_, err = purchasing.Pay(f.ctx, f.tx, cashier, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 1000, Method: purchasing.MethodCash})
	forbidden("Thu ngân lập phiếu chi", err)

	p, err := purchasing.CreatePurchase(f.ctx, f.tx, keeper, f.now, in)
	if err != nil {
		t.Fatalf("Thủ kho lập phiếu nhập: %v", err)
	}
	if _, err := purchasing.Pay(f.ctx, f.tx, keeper, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 1000, Method: purchasing.MethodCash}); err != nil {
		t.Errorf("Thủ kho lập phiếu chi: %v", err)
	}
	_, err = purchasing.CancelPurchase(f.ctx, f.tx, keeper, f.now, p.ID, "nhầm")
	forbidden("Thủ kho hủy phiếu nhập", err)
	if _, err := purchasing.CancelPurchase(f.ctx, f.tx, f.owner, f.now, p.ID, "nhầm"); err == nil {
		t.Log("Giám đốc hủy được") // phiếu đã có phiếu chi thì báo lỗi nghiệp vụ, không phải lỗi quyền
	} else {
		var fe *auth.ForbiddenError
		if errors.As(err, &fe) {
			t.Errorf("Giám đốc hủy phiếu nhập bị chặn quyền: %v", err)
		}
	}
}
