package web

import (
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// Tiêu chí 7 phần xuất (T094): có hàng đã chọn thì "Xuất Excel" và "Xuất các hàng đã chọn" chỉ xuất các
// hàng đó (kể cả hàng chọn ở trang khác); không chọn thì xuất theo bộ lọc, ô tìm đang dùng (không kèm
// trang, số dòng). Test bắt địa chỉ tải về (chặn tải thật); nội dung file kiểm ở TestXuatTheoLocVaHangDaChon.
func TestTrinhDuyet_XuatTheoChon(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products?size=20")
	b.exec(selJS + `;window.__dl = [];
		window.addEventListener('click', function (e) { var a = e.target.closest && e.target.closest('a[data-export]'); if (a) { e.preventDefault(); __dl.push(a.getAttribute('href')); } });`)
	ids := func() []string {
		v := evalJS[[]string](b, `P.boxes().filter(function (x) { return x.checked; }).map(function (x) { return x.value; })`)
		return v
	}
	b.exec(`P.boxes()[0].click(); P.boxes()[2].click(); P.boxes()[4].click()`)
	want := ids()
	b.run(chromedp.Click(chromedp.CSS(`.pg a[aria-label="Trang sau"]`)))
	b.waitJS("trang 2", `document.querySelector('.pg .cur').textContent === '2' && P.idle()`)
	b.exec(`P.boxes()[1].click(); P.boxes()[3].click()`)
	want = append(want, ids()...)
	b.waitJS("Đã chọn 5", `P.text() === 'Đã chọn 5 hàng'`)

	got := func(i int) []string {
		t.Helper()
		href := evalJS[string](b, `__dl[`+itoaJS(i)+`] || ''`)
		u, err := url.Parse(href)
		if err != nil || u.Path != "/catalog/export" {
			t.Fatalf("địa chỉ xuất %q", href)
		}
		v := u.Query()["id"]
		sort.Strings(v)
		return v
	}
	sort.Strings(want)
	// Địa chỉ của link đã theo hàng đã chọn trước khi bấm (mở tab mới, bấm chuột giữa; review T094).
	if href := evalJS[string](b, `P.bar().querySelector('a[data-export]').getAttribute('href')`); strings.Count(href, "id=") != 5 {
		t.Errorf("link chưa bấm phải đã có 5 hàng đã chọn: %q", href)
	}
	b.exec(`P.bar().querySelector('a[data-export]').click()`)
	if g := got(0); strings.Join(g, ",") != strings.Join(want, ",") {
		t.Errorf("Xuất các hàng đã chọn: %v, muốn %v", g, want)
	}
	b.exec(`document.querySelector('.list-pane .bar a[data-export]').click()`)
	if g := got(1); strings.Join(g, ",") != strings.Join(want, ",") {
		t.Errorf("Xuất Excel khi có chọn: %v, muốn %v", g, want)
	}

	// Chọn nhiều (quá 200 hàng): gửi bằng POST (địa chỉ quá dài), đủ mã hàng.
	b.exec(`window.__post = null; window.addEventListener('submit', function (e) { if (e.target.action.indexOf('/catalog/export') >= 0) { e.preventDefault(); __post = {m: e.target.method, n: e.target.querySelectorAll('input[name=id]').length}; } }, true)`)
	b.exec(`P.bar().querySelector('[data-sel-all]').click()`)
	b.waitJS("chọn cả", `P.text() === 'Đã chọn 2.356 hàng'`)
	b.exec(`P.bar().querySelector('a[data-export]').click()`)
	b.waitJS("gửi POST", `window.__post`)
	if got := evalJS[string](b, `__post.m + ' ' + __post.n`); got != "post 2356" {
		t.Errorf("xuất 2.356 hàng đã chọn: %q, muốn post 2356", got)
	}
	b.exec(`P.bar().querySelector('[data-sel-none]').click()`)

	// Không chọn: theo bộ lọc, ô tìm; bỏ trang, số dòng.
	b.open("/products?q=sat+hop&status=all&page=2&size=50")
	if href := evalJS[string](b, `document.querySelector('.list-pane .bar a[data-export]').getAttribute('href')`); !strings.Contains(href, "q=sat") || strings.Contains(href, "page=") {
		t.Errorf("mở trang có lọc: link xuất chưa bấm phải đã theo bộ lọc: %q", href)
	}
	b.exec(selJS + `;window.__dl = [];
		window.addEventListener('click', function (e) { var a = e.target.closest && e.target.closest('a[data-export]'); if (a) { e.preventDefault(); __dl.push(a.getAttribute('href')); } });`)
	b.exec(`document.querySelector('.list-pane .bar a[data-export]').click()`)
	href := evalJS[string](b, `__dl[0]`)
	u, _ := url.Parse(href)
	if u.Path != "/catalog/export" || u.Query().Get("q") != "sat hop" || u.Query().Get("status") != "all" || u.Query().Has("page") || u.Query().Has("size") || u.Query().Has("id") {
		t.Errorf("Xuất Excel theo bộ lọc: %q", href)
	}
	// Bỏ lọc: cả danh mục như cũ.
	b.open("/products")
	b.exec(`window.__dl = []; window.addEventListener('click', function (e) { var a = e.target.closest && e.target.closest('a[data-export]'); if (a) { e.preventDefault(); __dl.push(a.getAttribute('href')); } });`)
	b.exec(`document.querySelector('.list-pane .bar a[data-export]').click()`)
	if href := evalJS[string](b, `__dl[0]`); href != "/catalog/export" {
		t.Errorf("không lọc: %q, muốn /catalog/export", href)
	}
}

func itoaJS(i int) string { return string(rune('0' + i)) }

// specs/010-bao-cao câu chuyện 6.2 [QT-05]: nút "Xuất bảng đang xem" mang bộ lọc và ô tìm đang dùng (lấy lúc bấm,
// sau khi htmx đổi lọc), bỏ trang và số dòng.
func TestTrinhDuyet_XuatBangDangXem(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products?size=20&page=2&q=ton")
	b.waitJS("nút", `!!document.querySelector('a[data-export-view]')`)
	b.waitJS("href theo lọc", `(function () {
		var a = document.querySelector('a[data-export-view]');
		a.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
		var u = new URL(a.href);
		return u.pathname === '/products' && u.searchParams.get('q') === 'ton' && u.searchParams.get('format') === 'xlsx' &&
			!u.searchParams.has('page') && !u.searchParams.has('size');
	})()`)
}
