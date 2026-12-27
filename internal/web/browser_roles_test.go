package web

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/auth"
)

// T011: quyền riêng trên trình duyệt (specs/007-tai-khoan-phan-quyen câu chuyện 2) [QT-01]: Giám đốc bấm Bật riêng
// Xem giá vốn cho `lan` (lưu ngay, dòng tô nền): `lan` thấy cột Giá vốn; Trả về quyền của vai trò thì mất; có quyền
// riêng mà đổi vai trò thì hỏi xác nhận, bấm Hủy thì không đổi.
func TestTrinhDuyet_PhanQuyen_QuyenRieng(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	var id int64
	b.locked(func() {
		u, err := auth.CreateUser(context.Background(), b.s.DB, "lan", "mat-khau-lan-1", auth.RoleCashier)
		if err != nil {
			t.Fatal(err)
		}
		id = u.ID
	})
	seesCost := func() bool {
		t.Helper()
		var has bool
		b.locked(func() {
			c := &client{t: t, srv: b.s}
			c.login("lan", "mat-khau-lan-1")
			_, body := get(c, "/products", nil)
			has = strings.Contains(body, `value="cost"`)
		})
		return has
	}
	if seesCost() {
		t.Fatal("Thu ngân ban đầu không có cột Giá vốn")
	}
	b.open("/accounts/" + id64(id))
	b.run(chromedp.Click(chromedp.CSS(`tr[data-perm="view_cost"] input[value="on"]`)))
	b.waitJS("đã lưu Bật riêng", `(function () { var r = document.querySelector('tr[data-perm="view_cost"]');
		return r.classList.contains('ovr') && r.querySelector('input[value="on"]').checked && r.textContent.indexOf('✓ có') >= 0; })()`)
	if !seesCost() {
		t.Error("bật riêng Xem giá vốn: lan phải thấy cột Giá vốn")
	}

	b.open("/accounts/" + id64(id))
	b.exec(`window.__asked = ''; window.confirm = function (m) { window.__asked = m; return false; }`)
	b.exec(`var s = document.querySelector('[data-role-form] select'); s.value = s.querySelector('option:not([selected]):not([disabled])').value;
		s.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("hỏi xác nhận, không đổi", `window.__asked.indexOf('1 quyền riêng') >= 0 && location.pathname === '/accounts/`+id64(id)+`' &&
		document.querySelector('[data-role-form] select').selectedOptions[0].textContent === 'Thu ngân'`)

	b.load(chromedp.Click(chromedp.CSS(`form[action$="/reset-perms"] button`)))
	b.waitJS("trả về quyền vai trò", `!document.querySelector('tr.ovr') && document.querySelector('tr[data-perm="view_cost"] input[value="role"]').checked`)
	if seesCost() {
		t.Error("Trả về quyền của vai trò: lan mất cột Giá vốn")
	}
}
