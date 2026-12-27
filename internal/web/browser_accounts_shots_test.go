package web

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/auth"
)

// Ảnh chụp các trang tài khoản, vai trò, nhân viên, nhật ký, thiết lập để so với bản vẽ 14
// (specs/007-tai-khoan-phan-quyen T020). Chỉ chạy khi có biến SHOT_DIR; không kiểm gì, chỉ chụp.
func TestTrinhDuyet_TaiKhoan_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	var sau, acc, role string
	b.locked(func() {
		owner := &client{t: t, srv: b.s}
		owner.login("chu", "mat-khau-chu-1")
		sau = newStaffWeb(t, owner, b.s, "Tài xế Sáu", "Tài xế")
		newStaffWeb(t, owner, b.s, "Phụ xe Bảy", "Phụ xe")
		rawTripWeb(t, b.s, "BH800101", sau)
		if rec := owner.do("POST", "/staff/"+sau, url.Values{"name": {"Tài xế Sáu"}, "job": {jobIDWeb(t, b.s, "Tài xế")}, "phone": {"0900000001"},
			"joined_on": {"2026-01-05"}, "contract_kind": {"official"}, "contract_from": {"2026-01-05"}, "contract_to": {"2027-01-10"},
			"license_class": {"C"}, "license_no": {"000000000"}, "license_until": {"2026-12-30"}}); rec.Code != 303 {
			t.Logf("sửa hồ sơ: %d", rec.Code)
		}
		if _, err := auth.CreateUser(context.Background(), b.s.DB, "sau", "mat-khau-sau-1", auth.RoleCashier); err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.DB.Exec(context.Background(), `UPDATE users SET employee_id = $1 WHERE username = 'sau'`, sau); err != nil {
			t.Fatal(err)
		}
		acc, role = accountID(t, b.s, "thungan"), roleIDWeb(t, b.s, "Thu ngân")
		owner.do("POST", "/accounts/"+acc+"/perms", url.Values{"perm": {string(auth.PermEditCatalog)}, "state": {"on"}})
	})
	shot := func(name string) {
		buf, err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []struct{ path, name string }{
		{"/accounts", "1-tai-khoan.png"},
		{"/accounts/" + acc, "2-tai-khoan-thungan.png"},
		{"/roles", "3-vai-tro.png"},
		{"/roles/" + role, "4-vai-tro-thu-ngan.png"},
		{"/staff", "5-nhan-vien.png"},
		{"/staff/" + sau, "6-ho-so.png"},
		{"/staff/" + sau + "/stop", "7-ngung-lam-viec.png"},
		{"/audit", "8-nhat-ky.png"},
		{"/settings/store", "9-thiet-lap-cua-hang.png"},
		{"/account/password", "10-doi-mat-khau.png"},
	} {
		b.open(p.path)
		shot(p.name)
	}
}
