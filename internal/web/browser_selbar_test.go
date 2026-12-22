package web

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Cụm "Đã chọn" nằm trong thanh nút, thay chỗ các nút + Thêm hàng, Nhập file, Xuất Excel (giao-dien.md
// "Bảng danh sách" mục 8, anh Dũng chốt 18/12/2026 hướng 1): tick một dòng thì bảng không nhích, ô tìm và
// Cột ▾ vẫn hiện; bỏ chọn thì các nút hiện lại. Cả máy tính, điện thoại, và khi đổi cỡ lúc đang chọn.
const selbarJS = `;
P.top = function () { return document.querySelector('.table-scroll').getBoundingClientRect().top; };
P.toolbar = function () { return document.querySelector('.list-pane .bar'); };
P.acts = function () { return P.toolbar().querySelector('a[href="/catalog/import"]').parentElement; };
P.visible = function (el) { return !!el && getComputedStyle(el).display !== 'none' && getComputedStyle(el).visibility !== 'hidden' && el.getClientRects().length > 0; };
P.inBar = function (el) { var a = el.getBoundingClientRect(), b = P.toolbar().getBoundingClientRect(); return a.top >= b.top && a.bottom <= b.bottom; };`

// Chữ rộng hơn (phông khác máy: Linux không có Segoe UI, lỗi thấy ở GitHub 21/12/2026) và phóng to 125%
// (cửa sổ 1280 còn 1024 điểm ảnh) cũng không được làm thanh nút đổi chiều cao. Giãn chữ thay vì đổi phông
// để máy nào cũng rộng như nhau.
const wideTextJS = `;(function () { var st = document.createElement('style'); st.textContent = '* { letter-spacing: .08em !important; }'; document.head.appendChild(st); })();`

func TestTrinhDuyet_ThanhChonKhongDayBang(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		js   string
	}{{"máy tính", 1280, 900, ""}, {"điện thoại", 390, 800, ""},
		{"máy tính chữ rộng", 1280, 900, wideTextJS}, {"phóng to 125%", 1024, 720, ""},
		{"điện thoại chữ rộng", 390, 800, wideTextJS}} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBrowser(t, tc.w, tc.h, true, false)
			b.open("/products")
			b.exec(selJS + selbarJS + tc.js)
			top := evalJS[float64](b, `P.top()`)
			b.exec(`P.cols = P.visible(document.querySelector('[data-colmenu] > summary'))`)
			// Cột ▾ (nếu có) vẫn dùng được: khung mở ra nằm gọn trong phần danh sách, không chui dưới thanh lọc
			// (chữ rộng từng đẩy Cột ▾ xuống dòng riêng sát mép trái, khung mở sang trái, bấm không tới).
			if b.truthy(`P.cols`) {
				b.exec(`document.querySelector('[data-colmenu]').open = true`)
				if !b.truthy(`(function () { var p = document.querySelector('[data-colmenu] .colmenu-pop').getBoundingClientRect(), l = document.querySelector('.list-pane').getBoundingClientRect(); return p.left >= l.left && p.right <= l.right; })()`) {
					t.Errorf("khung Cột ▾ tràn khỏi phần danh sách: khung %s, danh sách %s",
						evalJS[string](b, `JSON.stringify(document.querySelector('[data-colmenu] .colmenu-pop').getBoundingClientRect())`),
						evalJS[string](b, `JSON.stringify(document.querySelector('.list-pane').getBoundingClientRect())`))
				}
				b.exec(`document.querySelector('[data-colmenu]').open = false`)
			}

			b.exec(`P.boxes()[0].click()`)
			b.waitJS("Đã chọn 1", `P.shown() && P.text() === 'Đã chọn 1 hàng'`)
			if got := evalJS[float64](b, `P.top()`); got != top {
				t.Errorf("chọn 1 hàng: bảng nhích từ %v xuống %v", top, got)
			}
			if !b.truthy(`P.visible(P.bar()) && P.inBar(P.bar())`) {
				t.Error("đang chọn: cụm Đã chọn phải hiện trong thanh nút")
			}
			if b.truthy(`P.visible(P.acts())`) {
				t.Error("đang chọn: các nút Thêm hàng, Nhập file, Xuất Excel phải ẩn")
			}
			if !b.truthy(`P.visible(document.querySelector('input[name=q]')) && (!P.cols || P.visible(document.querySelector('[data-colmenu] > summary')))`) {
				t.Error("đang chọn: ô tìm, Cột ▾ (nếu đang có) phải còn")
			}

			// Chọn cả trang, rồi chọn cả các hàng đang lọc (chữ dài hơn): bảng vẫn không nhích.
			b.exec(`P.page().click()`)
			b.waitJS("chọn cả trang", `P.shown() && P.text() !== 'Đã chọn 1 hàng'`)
			if got := evalJS[float64](b, `P.top()`); got != top {
				t.Errorf("chọn cả trang: bảng nhích từ %v xuống %v", top, got)
			}
			b.exec(`P.bar().querySelector('[data-sel-all]').click()`)
			b.waitJS("chọn cả hàng đang lọc", `P.idle() && P.bar().querySelector('[data-sel-all]').hidden`)
			if got := evalJS[float64](b, `P.top()`); got != top {
				t.Errorf("chọn cả hàng đang lọc (%s): bảng nhích từ %v xuống %v", evalJS[string](b, `P.text()`), top, got)
			}

			// Bỏ chọn bằng nút trên cụm: các nút hiện lại, con trỏ bàn phím về ô tìm (không rơi mất).
			b.exec(`P.bar().querySelector('[data-sel-none]').focus(); P.bar().querySelector('[data-sel-none]').click()`)
			b.waitJS("bỏ chọn", `!P.shown() && P.visible(P.acts())`)
			if got := evalJS[float64](b, `P.top()`); got != top {
				t.Errorf("bỏ chọn: bảng ở %v, lúc đầu %v", got, top)
			}
			if !b.truthy(`document.activeElement === document.querySelector('input[name=q]')`) {
				t.Errorf("bỏ chọn: con trỏ phải về ô tìm, đang ở %s", evalJS[string](b, `document.activeElement ? document.activeElement.outerHTML.slice(0, 80) : ''`))
			}
		})
	}
}

// Đổi cỡ cửa sổ lúc đang chọn (vd xoay điện thoại): bỏ chọn thì bảng vẫn ở chỗ cũ.
func TestTrinhDuyet_ThanhChonKhiDoiCo(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(selJS + selbarJS)
	b.exec(`P.boxes()[0].click()`)
	b.waitJS("Đã chọn 1", `P.shown()`)
	b.run(chromedp.EmulateViewport(390, 800))
	selTop := evalJS[float64](b, `P.top()`)
	b.exec(`P.bar().querySelector('[data-sel-none]').click()`)
	b.waitJS("bỏ chọn", `!P.shown() && P.visible(P.acts())`)
	if got := evalJS[float64](b, `P.top()`); got != selTop {
		t.Errorf("sau đổi cỡ: lúc chọn bảng ở %v, bỏ chọn bảng ở %v", selTop, got)
	}
}
