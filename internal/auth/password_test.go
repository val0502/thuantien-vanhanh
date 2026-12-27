package auth_test

import (
	"context"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// Tiêu chí 6.5, FR-032.
func TestUS6_AC5_MatKhauManh(t *testing.T) {
	cases := []struct{ user, pass, why string }{
		{"thungan", "ngan-9kt", "ít nhất 10 ký tự"},
		{"thungan01", "THUNGAN01x", ""}, // hợp lệ: khác tên đăng nhập
		{"thungan01", "Thungan01", "ít nhất 10"},
		{"thungan001", "THUNGAN001", "trùng tên đăng nhập"},
		{"a", "12345678910", "dễ đoán"},
		{"a", "password123", "dễ đoán"},
		{"a", "Thuantien1", "dễ đoán"},
		{"a", "1234567890", "dễ đoán"},
		{"a", "vat-lieu-xd-2026", ""},
	}
	for _, c := range cases {
		err := auth.CheckPassword(c.user, c.pass)
		switch {
		case c.why == "" && err != nil:
			t.Errorf("%q phải hợp lệ: %v", c.pass, err)
		case c.why != "" && (err == nil || !strings.Contains(err.Error(), c.why)):
			t.Errorf("%q: muốn lỗi chứa %q, got %v", c.pass, c.why, err)
		}
	}
	// CreateUser và SetPassword dùng chung luật.
	tx := testkit.Tx(t)
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, tx, "x", "password123", auth.RoleCashier); err == nil {
		t.Fatal("CreateUser phải kiểm mật khẩu")
	}
	if _, err := auth.CreateUser(ctx, tx, "x", "mat-khau-dai-du", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetPassword(ctx, tx, "x", "1234567890"); err == nil {
		t.Fatal("SetPassword phải kiểm mật khẩu")
	}
}
