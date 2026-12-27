package auth_test

import (
	"context"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// Tài khoản he_thong (migration 00021; data-model.md 002): có sẵn, không đăng nhập, không mở khóa, không đặt
// mật khẩu, không tạo trùng được (review T074).
func TestSystemUser_KhongDungDuoc(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	if err := auth.SetActive(ctx, tx, "he_thong", true); err == nil {
		t.Error("mở khóa được he_thong")
	}
	if err := auth.SetPassword(ctx, tx, "HE_THONG", "mat-khau-dai-9"); err == nil {
		t.Error("đặt mật khẩu được he_thong")
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT active FROM users WHERE username = $1`, auth.SystemUsername).Scan(&active); err != nil || active {
		t.Errorf("he_thong: active=%v, %v; muốn có sẵn và khóa", active, err)
	}
	// Tạo trùng: lỗi (giao dịch hỏng sau đó nên để cuối).
	if _, err := auth.CreateUser(ctx, tx, "he_thong", "mat-khau-dai-9", auth.RoleDirector); err == nil {
		t.Error("tạo được tài khoản trùng he_thong")
	}
}
