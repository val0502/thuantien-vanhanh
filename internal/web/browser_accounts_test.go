package web

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// T008: tài khoản trên trình duyệt (specs/007-tai-khoan-phan-quyen câu chuyện 1) [QT-01]: Giám đốc mở ⚙ Tài khoản,
// bấm + Tài khoản (khung mở, mật khẩu tạm gợi ý sẵn, vai trò Thu ngân chọn sẵn), tạo `lan`; `lan` đăng nhập bằng mật
// khẩu tạm thì bị đưa tới trang đổi mật khẩu, đổi xong vào Bán hàng được, menu không có Nhập hàng.
func TestTrinhDuyet_TaiKhoan_TaoVaDoiMatKhau(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	b.open("/accounts")
	b.run(chromedp.Click(chromedp.CSS(`[data-acc-new]`)))
	b.waitJS("khung tạo mở", `document.getElementById('acc-new').open && document.querySelector('#acc-new input[name=password]').value.length >= 10 &&
		document.querySelector('#acc-new select[name=role]').selectedOptions[0].textContent === 'Thu ngân'`)
	temp := evalJS[string](b, `document.querySelector('#acc-new input[name=password]').value`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#acc-new input[name=username]`), "lan"))
	b.load(chromedp.Click(chromedp.CSS(`#acc-new .dlg-foot .btn.primary`)))
	b.waitJS("trang tài khoản lan", `document.querySelector('h1').textContent === 'lan' && document.body.textContent.indexOf('mật khẩu tạm') >= 0`)

	b.load(chromedp.Submit(chromedp.CSS(`form[action="/logout"] button`)))
	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=username]`), "lan"), chromedp.SendKeys(chromedp.CSS(`input[name=password]`), temp))
	b.load(chromedp.Submit(chromedp.CSS(`input[name=password]`)))
	b.waitJS("bị bắt đổi mật khẩu", `location.pathname === '/account/password' && document.body.textContent.indexOf('đang dùng mật khẩu tạm') >= 0`)
	b.open("/sell")
	b.waitJS("vẫn ở trang đổi mật khẩu", `location.pathname === '/account/password'`)
	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=current]`), temp),
		chromedp.SendKeys(chromedp.CSS(`input[name=new]`), "mat-khau-lan-9"),
		chromedp.SendKeys(chromedp.CSS(`input[name=again]`), "mat-khau-lan-9"))
	b.load(chromedp.Submit(chromedp.CSS(`input[name=again]`)))
	b.open("/sell")
	b.waitJS("vào Bán hàng, không có Nhập hàng", `location.pathname === '/sell' && !document.querySelector('header a[href="/purchases"]') &&
		document.querySelector('header a[href="/account/password"]') !== null && !document.querySelector('header a[href="/accounts"]')`)
}
