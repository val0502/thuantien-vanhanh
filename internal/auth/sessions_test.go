package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"thuantien/internal/auth"
)

// Tiêu chí 6.7: hết hạn sau 12 giờ không thao tác, hoặc 7 ngày kể từ lúc đăng nhập.
func TestUS6_AC7_PhienHetHan(t *testing.T) {
	tx, u := loginEnv(t)
	ctx := context.Background()
	tok, err := auth.NewSession(ctx, tx, u.ID, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, tok, t0.Add(11*time.Hour)); err != nil {
		t.Fatalf("11 giờ: %v", err)
	}
	// Vừa thao tác ở giờ 11 nên giờ 22 vẫn còn (chưa quá 12 giờ không thao tác).
	if _, err := auth.UserBySession(ctx, tx, tok, t0.Add(22*time.Hour)); err != nil {
		t.Fatalf("22 giờ, có thao tác ở giờ 11: %v", err)
	}
	if _, err := auth.UserBySession(ctx, tx, tok, t0.Add(34*time.Hour+time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("quá 12 giờ không thao tác: %v", err)
	}
	// Dùng đều nhưng quá 7 ngày.
	tok2, _ := auth.NewSession(ctx, tx, u.ID, t0)
	at := t0
	for at.Before(t0.Add(7 * 24 * time.Hour)) {
		if _, err := auth.UserBySession(ctx, tx, tok2, at); err != nil {
			t.Fatalf("%v: %v", at.Sub(t0), err)
		}
		at = at.Add(10 * time.Hour)
	}
	if _, err := auth.UserBySession(ctx, tx, tok2, t0.Add(7*24*time.Hour+time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("quá 7 ngày: %v", err)
	}
}

// Tiêu chí 6.4.
func TestUS6_AC4_DoiMatKhauKhoaTaiKhoanHuyPhien(t *testing.T) {
	tx, u := loginEnv(t)
	ctx := context.Background()
	a, _ := auth.NewSession(ctx, tx, u.ID, t0)
	b, _ := auth.NewSession(ctx, tx, u.ID, t0)
	if err := auth.SetPassword(ctx, tx, "THUNGAN", "mat-khau-moi-2026"); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{a, b} {
		if _, err := auth.UserBySession(ctx, tx, tok, t0.Add(time.Minute)); !errors.Is(err, auth.ErrNoSession) {
			t.Fatalf("đổi mật khẩu phải hủy phiên: %v", err)
		}
	}
	if _, _, err := auth.Login(ctx, tx, auth.Attempt{Username: "thungan", Password: "mat-khau-moi-2026", IP: "1.1.1.1", At: t0.Add(time.Minute)}); err != nil {
		t.Fatalf("mật khẩu mới: %v", err)
	}
	c, _ := auth.NewSession(ctx, tx, u.ID, t0)
	if err := auth.SetActive(ctx, tx, "thungan", false); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, c, t0.Add(time.Minute)); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("khóa tài khoản phải hủy phiên: %v", err)
	}
	if _, _, err := auth.Login(ctx, tx, auth.Attempt{Username: "thungan", Password: "mat-khau-moi-2026", IP: "1.1.1.1", At: t0.Add(2 * time.Minute)}); !errors.Is(err, auth.ErrBadLogin) {
		t.Fatalf("tài khoản khóa không đăng nhập được: %v", err)
	}
	if err := auth.SetActive(ctx, tx, "thungan", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.Login(ctx, tx, auth.Attempt{Username: "thungan", Password: "mat-khau-moi-2026", IP: "1.1.1.1", At: t0.Add(3 * time.Minute)}); err != nil {
		t.Fatalf("mở khóa: %v", err)
	}
	if err := auth.SetActive(ctx, tx, "khong_co", false); err == nil {
		t.Fatal("tài khoản không có phải báo lỗi")
	}
}
