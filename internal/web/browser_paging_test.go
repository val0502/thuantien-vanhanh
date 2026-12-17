package web

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Bảng danh sách hàng, tiêu chí 3 trên trình duyệt (đợt A, 17/12/2026): bấm trang, tải lại vẫn ở trang
// đó; gõ tìm, đổi "Mỗi trang" thì về trang 1; bảng nạp lại khi danh mục đổi thì giữ trang.
func TestTrinhDuyet_ChiaTrang(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(`window.__khongTaiLai = 1; window.R = function () { var e = document.querySelector('#rows .pg-range'); return e ? e.textContent : ''; };
		window.P = function () { return new URLSearchParams(location.search).get('page'); }`)
	if got := evalJS[string](b, `R()`); got != "1–20 / 1.516 dòng · 2.356 hàng" {
		t.Fatalf("mở lần đầu: %q", got)
	}

	// Bấm trang 2: bảng đổi tại chỗ, địa chỉ ghi trang.
	b.run(chromedp.Click(chromedp.CSS(`#rows .pg a[href*="page=2"]`)))
	b.waitJS("sang trang 2", `R().indexOf('21–40 /') === 0 && P() === '2'`)
	if !b.truthy(`window.__khongTaiLai === 1`) {
		t.Fatal("bấm trang không được tải lại cả trang")
	}
	// Bảng nạp lại khi danh mục đổi (vd sửa hàng trong popup): vẫn trang 2.
	b.exec(`window.__cu = document.querySelector('#rows table'); htmx.trigger(document.body, 'catalog-changed')`)
	b.waitJS("bảng nạp lại", `document.querySelector('#rows table') !== window.__cu`)
	if got := evalJS[string](b, `R() + ' ' + P()`); got != "21–40 / 1.516 dòng · 2.356 hàng 2" {
		t.Fatalf("nạp lại khi danh mục đổi phải giữ trang 2: %q", got)
	}

	// Tải lại trang: vẫn trang 2.
	b.load(chromedp.Reload())
	b.exec(`window.R = function () { var e = document.querySelector('#rows .pg-range'); return e ? e.textContent : ''; };
		window.P = function () { return new URLSearchParams(location.search).get('page'); }`)
	if got := evalJS[string](b, `R()`); got != "21–40 / 1.516 dòng · 2.356 hàng" {
		t.Fatalf("tải lại phải ở trang 2: %q", got)
	}

	// Sang trang 3 rồi gõ tìm: về trang 1.
	b.run(chromedp.Click(chromedp.CSS(`#rows .pg a[href*="page=3"]`)))
	b.waitJS("sang trang 3", `R().indexOf('41–60 /') === 0`)
	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=q]`), "sat"))
	b.waitJS("gõ tìm về trang 1", `R().indexOf('1–20 /') === 0 && P() === null && new URLSearchParams(location.search).get('q') === 'sat'`)

	// Sang trang 2 của kết quả tìm rồi chọn 50 dòng một trang: về trang 1, 50 dòng.
	b.run(chromedp.Click(chromedp.CSS(`#rows .pg a[href*="page=2"]`)))
	b.waitJS("trang 2 kết quả tìm", `R().indexOf('21–40 /') === 0`)
	// Chờ htmx gắn xong xử lý cho phần bảng mới (hết lớp htmx-settling) rồi mới đổi ô chọn.
	b.waitJS("htmx xong", `!document.querySelector('.htmx-request, .htmx-swapping, .htmx-settling')`)
	b.run(chromedp.SetValue(chromedp.CSS(`#rows select[name=size]`), "50"))
	b.exec(`document.querySelector('#rows select[name=size]').dispatchEvent(new Event('change', {bubbles: true}))`)
	b.waitJS("50 dòng, trang 1", `R().indexOf('1–50 /') === 0 && P() === null && new URLSearchParams(location.search).get('size') === '50'`)

	// Lần sau mở (không ghi size trong địa chỉ) vẫn 50 dòng một trang: nhớ theo tài khoản (T091). Địa chỉ
	// trang không đổi sang địa chỉ lưu.
	if got := evalJS[string](b, `location.pathname`); got != "/products" {
		t.Fatalf("địa chỉ trang đổi thành %s", got)
	}
	b.open("/products")
	b.exec(`window.R = function () { var e = document.querySelector('#rows .pg-range'); return e ? e.textContent : ''; }`)
	if got := evalJS[string](b, `R()`); got != "1–50 / 1.516 dòng · 2.356 hàng" {
		t.Fatalf("lần sau mở phải vẫn 50 dòng: %q", got)
	}

}
