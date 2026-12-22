package web

import (
	"testing"

	"github.com/chromedp/chromedp/kb"
)

// Sửa giao diện bán hàng theo anh Dũng 22/12/2026 [BH-01]:
// thanh tab không hiện thanh cuộn dọc (mũi tên lên xuống vô nghĩa);
// "Cả hai": ô Tiền mặt khách đưa và ô Chuyển khoản không dính sát nhau.
func TestTrinhDuyet_BanHang_BoCuc(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.waitJS("có một tab nháp", `S.tabs().split('|').length === 1`)
	b.key(kb.F2)
	b.waitJS("hai tab", `S.tabs().split('|').length === 2`)

	// Tab đang chọn nhích xuống 1px để nối với vùng làm việc; dải tab không được vì thế mà cuộn dọc.
	if b.truthy(`(function () { var l = document.querySelector('[data-tab-list]'); return l.scrollHeight > l.clientHeight && getComputedStyle(l).overflowY !== 'hidden'; })()`) {
		t.Error("dải tab cuộn dọc được: trình duyệt hiện mũi tên lên xuống")
	}

	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-paytab=both]').click()`)
	b.waitJS("hiện hai ô tiền", `(function () { var d = document.querySelector('#work .doc:not([hidden])'); return !d.querySelector('[data-pay=cash]').hidden && !d.querySelector('[data-pay=transfer]').hidden; })()`)
	gap := evalJS[float64](b, `(function () { var d = document.querySelector('#work .doc:not([hidden])');
	  return d.querySelector('input[name=transfer]').getBoundingClientRect().top - d.querySelector('input[name=cash]').getBoundingClientRect().bottom; })()`)
	if gap < 8 {
		t.Errorf("khoảng giữa ô Tiền mặt và ô Chuyển khoản = %.1fpx, cần ít nhất 8px", gap)
	}
}
