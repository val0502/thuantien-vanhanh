package web

import (
	"strconv"
	"testing"

	"github.com/chromedp/chromedp"
)

// Bảng danh sách hàng tiêu chí 7, phần chọn (T093; giao-dien.md "Bảng danh sách" mục 8): ô đầu dòng, ô cả
// trang có dấu (–) khi chọn một phần, thanh "Đã chọn N hàng", "Chọn cả M hàng đang lọc", "Bỏ chọn";
// chuyển trang, đổi số dòng một trang, đổi cột vẫn giữ; đổi lọc, gõ tìm thì bỏ chọn.
const selJS = `
window.P = {
  boxes: function () { return [].slice.call(document.querySelectorAll('#rows tr[data-row] input[data-sel]')); },
  page: function () { return document.querySelector('#rows input[data-sel-page]'); },
  bar: function () { return document.querySelector('[data-selbar]'); },
  shown: function () { var b = P.bar(); return !!b && !b.hidden && getComputedStyle(b).display !== 'none'; },
  text: function () { return P.bar().querySelector('[data-sel-count]').textContent.trim(); },
  checked: function () { return P.boxes().filter(function (b) { return b.checked; }).length; },
  idle: function () { return !document.querySelector('.htmx-request, .htmx-swapping, .htmx-settling') && !document.documentElement.hasAttribute('data-sel-loading'); }
};`

func TestTrinhDuyet_ChonNhieu(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(selJS)
	if !b.truthy(`P.bar() && !P.shown()`) {
		t.Fatal(`chưa chọn: thanh "Đã chọn" phải ẩn`)
	}
	n := evalJS[int](b, `P.boxes().length`)
	if n < 10 {
		t.Fatalf("trang 1 có %d ô chọn", n)
	}

	// 3 hàng ở trang 1.
	for i := 0; i < 3; i++ {
		b.exec(`P.boxes()[` + strconv.Itoa(i) + `].click()`)
	}
	b.waitJS("Đã chọn 3", `P.shown() && P.text() === 'Đã chọn 3 hàng'`)
	if !b.truthy(`P.boxes()[0].closest('tr').classList.contains('sel') && P.page().indeterminate && !P.page().checked`) {
		t.Error("dòng đã chọn có nền riêng; ô cả trang có dấu (–) khi chọn một phần")
	}
	if !b.truthy(`!/[?&]q=/.test(location.search) && location.pathname === '/products' && P.boxes().length > 0`) {
		t.Error("tick ô chọn không được lọc lại danh sách")
	}
	// Tick ô chọn không mở dòng chi tiết.
	if b.truthy(`document.querySelector('#rows tr.detail')`) {
		t.Error("tick ô chọn không được mở phần chi tiết")
	}

	// Trang 2: chọn thêm 2 → 5; quay lại trang 1 vẫn 3 ô đã tick.
	b.run(chromedp.Click(chromedp.CSS(`.pg a[aria-label="Trang sau"]`)))
	b.waitJS("sang trang 2", `document.querySelector('.pg .cur') && document.querySelector('.pg .cur').textContent === '2' && P.idle()`)
	if got := evalJS[int](b, `P.checked()`); got != 0 {
		t.Fatalf("trang 2: %d ô đã tick, muốn 0", got)
	}
	b.exec(`P.boxes()[0].click(); P.boxes()[1].click()`)
	b.waitJS("Đã chọn 5", `P.text() === 'Đã chọn 5 hàng'`)
	b.run(chromedp.Click(chromedp.CSS(`.pg a[aria-label="Trang trước"]`)))
	b.waitJS("về trang 1", `document.querySelector('.pg .cur').textContent === '1' && P.idle()`)
	if got := evalJS[int](b, `P.checked()`); got != 3 {
		t.Fatalf("về trang 1: %d ô đã tick, muốn 3", got)
	}
	if !b.truthy(`P.text() === 'Đã chọn 5 hàng'`) {
		t.Fatalf("về trang 1: %q", evalJS[string](b, `P.text()`))
	}

	// Ô cả trang: chọn hết trang 1; bấm lại thì bỏ hết trang 1 (trang 2 vẫn giữ).
	b.exec(`P.page().click()`)
	b.waitJS("chọn cả trang", `P.checked() === P.boxes().length && P.page().checked && !P.page().indeterminate`)
	if got, want := evalJS[string](b, `P.text()`), "Đã chọn "+strconv.Itoa(n+2)+" hàng"; got != want {
		t.Errorf("chọn cả trang: %q, muốn %q", got, want)
	}
	b.exec(`P.page().click()`)
	b.waitJS("bỏ cả trang", `P.checked() === 0 && P.text() === 'Đã chọn 2 hàng'`)

	// Đổi số dòng một trang, đổi cột: vẫn giữ.
	b.exec(`P.boxes()[0].click()`)
	b.waitJS("Đã chọn 3 (lần 2)", `P.text() === 'Đã chọn 3 hàng'`)
	b.exec(`var s = document.querySelector('select[name=size]'); s.value = '50'; s.dispatchEvent(new Event('change', {bubbles: true}))`)
	b.waitJS("50 dòng", `P.boxes().length > 40 && P.idle()`)
	if !b.truthy(`P.text() === 'Đã chọn 3 hàng' && P.checked() >= 3`) {
		t.Errorf("đổi số dòng một trang phải giữ hàng đã chọn: %q, %d ô tick", evalJS[string](b, `P.text()`), evalJS[int](b, `P.checked()`))
	}

	// Chọn cả M hàng đang lọc.
	total := evalJS[string](b, `document.querySelector('#rows [data-total]').dataset.total`)
	if got := evalJS[string](b, `P.bar().querySelector('[data-sel-all]').textContent.trim()`); got != "Chọn cả 2.356 hàng đang lọc" {
		t.Errorf("nút chọn cả: %q (data-total %s)", got, total)
	}
	b.exec(`P.bar().querySelector('[data-sel-all]').click()`)
	b.waitJS("chọn cả 2.356", `P.text() === 'Đã chọn 2.356 hàng' && P.checked() === P.boxes().length`)
	if b.truthy(`(function () { var a = P.bar().querySelector('[data-sel-all]'); return a && !a.hidden && getComputedStyle(a).display !== 'none'; })()`) {
		t.Error(`đã chọn cả thì ẩn "Chọn cả M hàng đang lọc"`)
	}

	// Bỏ chọn.
	b.exec(`P.bar().querySelector('[data-sel-none]').click()`)
	b.waitJS("bỏ chọn", `!P.shown() && P.checked() === 0`)

	// Đổi lọc, gõ tìm thì bỏ chọn.
	b.exec(`P.boxes()[0].click(); P.boxes()[1].click()`)
	b.waitJS("Đã chọn 2", `P.text() === 'Đã chọn 2 hàng'`)
	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=q]`), "sat hop"))
	b.waitJS("tìm xong, bỏ chọn", `/q=sat/.test(location.search) && P.idle() && !P.shown()`)
	if got := evalJS[int](b, `P.checked()`); got != 0 {
		t.Errorf("gõ tìm: còn %d ô tick", got)
	}
	if !b.truthy(`P.bar().querySelector('[data-sel-all]').textContent.indexOf('đang lọc') > 0`) {
		t.Error("thiếu nút chọn cả")
	}
}

// Review T093: "chọn cả trang" chỉ lấy dòng đang thấy (hàng con của nhóm đang gập thì không); đổi cột vẫn
// giữ hàng đã chọn; danh mục đổi (lưu, xóa, nhập file: catalog-changed) hoặc đổi bộ lọc thì bỏ chọn.
func TestTrinhDuyet_ChonNhieuNhomCotLoc(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products?size=100")
	b.exec(selJS + `;window.G = document.querySelector('#rows tr.group');
		window.visible = function () { return P.boxes().filter(function (x) { return !x.closest('tr').hidden; }); };`)
	if !b.truthy(`G`) {
		t.Fatal("trang đầu phải có dòng nhóm")
	}
	// Xổ nhóm rồi gập lại: hàng con nằm sẵn trong bảng nhưng ẩn.
	b.exec(`G.click()`)
	b.waitJS("xổ nhóm", `document.querySelector('#rows tr[data-member-of="' + G.dataset.family + '"]:not([hidden])') && P.idle()`)
	b.exec(`G.click()`)
	b.waitJS("gập nhóm", `!document.querySelector('#rows tr[data-member-of="' + G.dataset.family + '"]:not([hidden])')`)
	if !b.truthy(`visible().length < P.boxes().length`) {
		t.Fatal("cần hàng con đang ẩn để kiểm")
	}
	b.exec(`P.page().click()`)
	want := evalJS[int](b, `visible().length`)
	b.waitJS("chọn cả trang", `P.shown()`)
	if got := evalJS[string](b, `P.text()`); got != "Đã chọn "+strconv.Itoa(want)+" hàng" {
		t.Errorf("chọn cả trang: %q, muốn %d hàng đang thấy", got, want)
	}
	if !b.truthy(`P.page().checked && !P.page().indeterminate && P.boxes().filter(function (x) { return x.closest('tr').hidden && x.checked; }).length === 0`) {
		t.Error("hàng con đang ẩn không được chọn; ô cả trang tick đủ")
	}

	// Đổi cột: vẫn giữ.
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] > summary`)), chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="brand"]`)))
	b.waitJS("bật Thương hiệu", `document.querySelector('#rows th[data-col="brand"]') && P.idle() && !document.documentElement.hasAttribute('data-cols-saving')`)
	if got := evalJS[string](b, `P.text()`); got != "Đã chọn "+strconv.Itoa(want)+" hàng" || evalJS[int](b, `P.checked()`) != want {
		t.Errorf("đổi cột phải giữ hàng đã chọn: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`input[name=q]`)))

	// Danh mục đổi: bỏ chọn.
	b.exec(`htmx.trigger(document.body, 'catalog-changed')`)
	b.waitJS("danh mục đổi thì bỏ chọn", `!P.shown() && P.idle() && P.checked() === 0`)

	// Đổi bộ lọc trạng thái: bỏ chọn.
	b.exec(`P.boxes()[0].click(); P.boxes()[1].click()`)
	b.waitJS("Đã chọn 2", `P.text() === 'Đã chọn 2 hàng'`)
	b.run(chromedp.Click(chromedp.CSS(`input[name=status][value=all]`)))
	b.waitJS("đổi lọc thì bỏ chọn", `/status=all/.test(location.search) && P.idle() && !P.shown() && P.checked() === 0`)
}
