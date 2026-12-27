package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// contracts/man-hinh.md: chủ có mọi quyền; nhân viên chỉ "Xem" ở 0.1.0 (data-model.md users.role).
func TestCan(t *testing.T) {
	owner := &auth.User{ID: 1, Username: "chu", Role: auth.RoleDirector, Director: true, Active: true}
	staff := &auth.User{ID: 2, Username: "thungan", Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true}, Active: true}
	off := &auth.User{ID: 3, Username: "nghi", Role: auth.RoleDirector, Director: true, Active: false}
	for _, p := range []auth.Perm{auth.PermView, auth.PermEditCatalog, auth.PermAdmin} {
		if !auth.Can(owner, p) {
			t.Errorf("chủ phải có quyền %s", p)
		}
		if auth.Can(off, p) {
			t.Errorf("tài khoản đã khóa không được có quyền %s", p)
		}
		if auth.Can(nil, p) {
			t.Errorf("chưa đăng nhập không được có quyền %s", p)
		}
	}
	if !auth.Can(staff, auth.PermView) {
		t.Error("nhân viên phải xem được")
	}
	if auth.Can(staff, auth.PermEditCatalog) || auth.Can(staff, auth.PermAdmin) {
		t.Error("nhân viên không được sửa danh mục hay quản trị ở 0.1.0")
	}
}

// Quyền bán hàng (specs/002-ban-hang-tai-quay/research.md R11): nhân viên lập đơn, thu tiền; còn lại
// chỉ chủ.
func TestCan_BanHang(t *testing.T) {
	owner := &auth.User{ID: 1, Username: "chu", Role: auth.RoleDirector, Director: true, Active: true}
	staff := &auth.User{ID: 2, Username: "thungan", Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true}, Active: true}
	off := &auth.User{ID: 3, Username: "nghi", Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true}, Active: false}
	ownerOnly := []auth.Perm{auth.PermEditPrice, auth.PermSellBelowFloor, auth.PermReturnAny, auth.PermCancelSale, auth.PermAdmin,
		auth.PermManageCustomers,                 // 003 research R9: xóa khách, nhập file khách
		auth.PermManageStaff,                     // 004 FR-209, 007 FR-503: bảng xe, người đi giao
		auth.PermViewCost, auth.PermApproveCount} // 006 đề xuất 20: xem giá vốn, duyệt phiếu kiểm
	for _, p := range append([]auth.Perm{auth.PermSell}, ownerOnly...) {
		if !auth.Can(owner, p) {
			t.Errorf("chủ phải có quyền %s", p)
		}
		if auth.Can(off, p) || auth.Can(nil, p) {
			t.Errorf("tài khoản khóa hoặc chưa đăng nhập không được có quyền %s", p)
		}
	}
	if !auth.Can(staff, auth.PermSell) {
		t.Error("nhân viên phải lập đơn, thu tiền được")
	}
	for _, p := range ownerOnly {
		if auth.Can(staff, p) {
			t.Errorf("nhân viên không được có quyền %s", p)
		}
	}
}

// Require: lỗi không có quyền dùng chung cho các gói ghi dữ liệu (web đổi thành 403).
func TestRequire(t *testing.T) {
	owner := &auth.User{ID: 1, Username: "chu", Role: auth.RoleDirector, Director: true, Active: true}
	staff := &auth.User{ID: 2, Username: "thungan", Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true}, Active: true}
	if err := auth.Require(owner, auth.PermCancelSale, "hủy đơn"); err != nil {
		t.Errorf("chủ hủy đơn: %v", err)
	}
	err := auth.Require(staff, auth.PermCancelSale, "hủy đơn")
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) || fe.Perm != auth.PermCancelSale {
		t.Fatalf("nhân viên hủy đơn: lỗi %v, muốn *ForbiddenError", err)
	}
	if err.Error() != "Anh/chị không có quyền hủy đơn" {
		t.Errorf("lời báo = %q", err)
	}
	if err := auth.Require(nil, auth.PermSell, "bán hàng"); !errors.As(err, &fe) {
		t.Errorf("chưa đăng nhập: lỗi %v, muốn *ForbiddenError", err)
	}
}

func TestCreateUserVaDangNhap(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_auth", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, u.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$2") || strings.Contains(hash, "mat-khau-dai-du") {
		t.Fatalf("mật khẩu phải lưu dạng bcrypt, got %q", hash)
	}
	got, err := auth.Authenticate(ctx, tx, "CHU_AUTH", "mat-khau-dai-du")
	if err != nil || got.ID != u.ID {
		t.Fatalf("đăng nhập đúng bị từ chối: %v", err)
	}
	if _, err := auth.Authenticate(ctx, tx, "chu_auth", "sai"); !errors.Is(err, auth.ErrBadLogin) {
		t.Fatalf("sai mật khẩu: got %v", err)
	}
	if _, err := auth.Authenticate(ctx, tx, "khong_co", "x"); !errors.Is(err, auth.ErrBadLogin) {
		t.Fatalf("không có tài khoản: got %v", err)
	}
	if _, err := auth.CreateUser(ctx, tx, "x", "ngan", auth.RoleCashier); err == nil {
		t.Fatal("mật khẩu dưới 10 ký tự phải bị từ chối (FR-032)")
	}
	if _, err := auth.CreateUser(ctx, tx, "z", strings.Repeat("a", 73), auth.RoleCashier); err == nil {
		t.Fatal("mật khẩu quá 72 byte phải bị từ chối")
	}
	if _, err := auth.CreateUser(ctx, tx, "y", "mat-khau-dai-du", "admin"); err == nil {
		t.Fatal("vai trò lạ phải bị từ chối")
	}
}

// data-model.md sessions.token_hash: lưu băm của token, không lưu token.
func TestPhien(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "phien_test", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token, err := auth.NewSession(ctx, tx, u.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 {
		t.Fatalf("token quá ngắn: %d", len(token))
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE token_hash = convert_to($1, 'UTF8')`, token).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("không được lưu token gốc")
	}
	got, err := auth.UserBySession(ctx, tx, token, now)
	if err != nil || got.ID != u.ID || got.Role != auth.RoleCashier {
		t.Fatalf("đọc phiên: %v %+v", err, got)
	}
	if _, err := auth.UserBySession(ctx, tx, token+"x", now); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("token sai: got %v", err)
	}
	if err := auth.DeleteSession(ctx, tx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, token, now); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("đã đăng xuất: got %v", err)
	}

	expired, err := auth.NewSession(ctx, tx, u.ID, now.Add(-8*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, expired, now); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("phiên hết hạn: got %v", err)
	}
}
