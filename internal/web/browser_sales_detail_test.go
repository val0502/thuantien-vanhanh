package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T108: khung chi tiết trên trang Đơn hàng (tiêu chí 9.10, 9.13, 9.14) [BH-02].

const orderDetJS = `window.D = {
  box: function () { return document.querySelector('[data-detail-box]'); },
  open: function () { var b = D.box(); return b && !b.hidden && getComputedStyle(b).position === 'fixed' ? (b.querySelector('[data-detail]') || {dataset: {}}).dataset.detail || '' : ''; },
  xem: function () { return new URLSearchParams(location.search).get('xem') || ''; },
  text: function () { return D.box().textContent.replace(/\s+/g, ' '); }
};`

func TestTrinhDuyet_DonHang_KhungChiTiet(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var a, c *sales.Order
	var ret *sales.Return
	b.locked(func() {
		ctx, chu := context.Background(), chuUser(t, b.s)
		p := int64(100000)
		mk := func(at time.Time, cash int64) *sales.Order {
			o, err := sales.Create(ctx, b.s.DB, chu, at, sales.OrderInput{Cash: cash, Lines: []sales.LineInput{
				{ProductID: productID(t, b.s, "SH-3X6-12"), Qty: units.MustDecimal("2"), Price: &p}}})
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		now := time.Now()
		a = mk(now.Add(-2*time.Hour), 50000) // còn nợ 150.000
		c = mk(now.Add(-time.Hour), 200000)
		var err error
		ret, err = sales.CreateReturn(ctx, b.s.DB, chu, now.Add(-30*time.Minute), c.ID,
			sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: c.Lines[0].ID, Qty: units.MustDecimal("1")}}, RefundCash: 100000})
		if err != nil {
			t.Fatal(err)
		}
	})
	b.run(chromedp.Navigate(b.base + "/sales"))
	b.waitJS("trang Đơn hàng", `!!document.querySelector('#order-rows')`)
	b.exec(orderDetJS)

	// Bấm dòng: khung hiện đè lên danh sách, địa chỉ có xem=, không rời trang.
	b.exec(`document.querySelector('#order-rows tr[data-xem="sale-` + fmt.Sprint(a.ID) + `"] td:nth-child(2)').click()`)
	b.waitJS("khung đơn a", `D.open() === 'sale-`+fmt.Sprint(a.ID)+`'`)
	if got := evalJS[string](b, `location.pathname + '|' + D.xem()`); got != "/sales|sale-"+fmt.Sprint(a.ID) {
		t.Errorf("địa chỉ = %q", got)
	}
	if txt := evalJS[string](b, `D.text()`); !strings.Contains(txt, a.Code) || !strings.Contains(txt, "150.000") {
		t.Errorf("khung thiếu mã, còn nợ: %s", txt)
	}

	// Tải lại: vẫn mở đúng khung.
	b.run(chromedp.Reload())
	b.waitJS("tải lại", `!!document.querySelector('#order-rows')`)
	b.exec(orderDetJS)
	b.waitJS("tải lại vẫn mở khung", `D.open() === 'sale-`+fmt.Sprint(a.ID)+`'`)

	// ↑↓: sang đơn kế trong danh sách (Loại mặc định Hóa đơn, mới nhất trước: c, a). Đầu danh sách: ↑ đứng yên.
	b.key(kb.ArrowUp)
	b.waitJS("↑ sang c", `D.open() === 'sale-`+fmt.Sprint(c.ID)+`'`)
	b.key(kb.ArrowUp)
	time.Sleep(300 * time.Millisecond)
	if got := evalJS[string](b, `D.open()`); got != "sale-"+fmt.Sprint(c.ID) {
		t.Errorf("↑ ở đầu danh sách: %q, muốn đứng yên ở c", got)
	}
	b.key(kb.ArrowDown)
	b.waitJS("↓ về a", `D.open() === 'sale-`+fmt.Sprint(a.ID)+`'`)
	b.key(kb.ArrowUp)
	b.waitJS("↑ lại c", `D.open() === 'sale-`+fmt.Sprint(c.ID)+`'`)
	// Khung c: bấm phiếu đổi trả thì sang khung phiếu.
	b.exec(`D.box().querySelector('[data-xem="return-` + fmt.Sprint(ret.ID) + `"]').click()`)
	b.waitJS("sang khung phiếu đổi trả", `D.open() === 'return-`+fmt.Sprint(ret.ID)+`' && D.xem() === 'return-`+fmt.Sprint(ret.ID)+`'`)
	// Khung phiếu: bấm mã đơn gốc thì sang khung đơn gốc.
	b.exec(`D.box().querySelector('[data-xem="sale-` + fmt.Sprint(c.ID) + `"]').click()`)
	b.waitJS("về đơn gốc", `D.open() === 'sale-`+fmt.Sprint(c.ID)+`'`)

	// Esc đóng, ✕ đóng, bấm ra ngoài đóng; địa chỉ bỏ xem=.
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `D.open() === '' && D.xem() === ''`)
	b.exec(`document.querySelector('#order-rows tr[data-xem="sale-` + fmt.Sprint(a.ID) + `"] td:nth-child(2)').click()`)
	b.waitJS("mở lại", `D.open() !== ''`)
	b.exec(`D.box().querySelector('[data-detail-x]').click()`)
	b.waitJS("✕ đóng", `D.open() === ''`)
	b.exec(`document.querySelector('#order-rows tr[data-xem="sale-` + fmt.Sprint(a.ID) + `"] td:nth-child(2)').click()`)
	b.waitJS("mở lại lần 2", `D.open() !== ''`)
	b.exec(`D.box().dispatchEvent(new MouseEvent('click', {bubbles: true}))`)
	b.waitJS("bấm ngoài đóng", `D.open() === ''`)

	// Thu nợ: thu quá nợ thì báo, khung nhỏ còn mở với số đã gõ; thu 100.000 thì còn nợ 50.000, dòng cập nhật.
	b.exec(`document.querySelector('#order-rows tr[data-xem="sale-` + fmt.Sprint(a.ID) + `"] td:nth-child(2)').click()`)
	b.waitJS("mở a", `D.open() === 'sale-`+fmt.Sprint(a.ID)+`'`)
	b.exec(`D.box().querySelector('[data-detail-act="debt"]').click()`)
	amt := `[data-detail-box] [data-detail-form="debt"] input[name=amount]`
	b.typeIn(amt, "999999")
	b.exec(`D.box().querySelector('[data-detail-form="debt"] [type=submit]').click()`)
	b.waitJS("báo thu quá nợ", `!!D.box().querySelector('.doc-msg.error')`)
	if got := evalJS[string](b, `(function () { var f = D.box().querySelector('[data-detail-form="debt"]'); return (f.hidden ? 'ẩn' : 'mở') + ' ' + f.querySelector('input[name=amount]').value; })()`); got != "mở 999999" {
		t.Errorf("sau lỗi: khung nhỏ %q, muốn còn mở với 999999", got)
	}
	b.typeIn(amt, "100000")
	b.exec(`D.box().querySelector('[data-detail-form="debt"] [type=submit]').click()`)
	b.waitJS("đã lập phiếu thu", `/Đã lập phiếu thu/.test(D.text()) && /Còn nợ\s*50\.000/.test(D.text())`)
	// Ô Còn nợ (cột 8 từ khi có cột Khách, 003 tiêu chí 4.6) của dòng a: 150.000 → 50.000 (so cả ô: "150.000" cũng chứa "50.000").
	b.waitJS("dòng trong danh sách cập nhật", `document.querySelector('#order-rows tr[data-xem="sale-`+fmt.Sprint(a.ID)+`"] td:nth-child(8)').textContent.trim() === '50.000'`)
	if got := evalJS[string](b, `D.open()`); got != "sale-"+fmt.Sprint(a.ID) {
		t.Errorf("sau khi bảng cập nhật khung phải còn mở: %q", got)
	}
	// Review T110: bảng tải lại sau Thu nợ không được làm mất xem= trên địa chỉ (tải lại trang vẫn mở khung).
	time.Sleep(400 * time.Millisecond)
	if got := evalJS[string](b, `D.xem()`); got != "sale-"+fmt.Sprint(a.ID) {
		t.Errorf("sau Thu nợ địa chỉ xem=%q, muốn sale-%d", got, a.ID)
	}

	// Đổi trả: link mở màn hình bán hàng ở tab trình duyệt mới, đúng đơn.
	if got := evalJS[string](b, `(function () { var l = [].filter.call(D.box().querySelectorAll('a'), function (x) { return x.textContent.trim() === 'Đổi trả'; })[0]; return l ? l.getAttribute('href') + ' ' + l.target : ''; })()`); got != fmt.Sprintf("/sell?mo=return-%d _blank", a.ID) {
		t.Errorf("nút Đổi trả = %q", got)
	}
	b.run(chromedp.Navigate(b.base + fmt.Sprintf("/sell?mo=return-%d", a.ID)))
	b.exec(payJS)
	b.waitJS("màn hình bán hàng mở tab đổi trả của a", `P.d() && P.d().dataset.doc === 'return-new' && P.d().dataset.order === '`+fmt.Sprint(a.ID)+`'`)
}

// Review T110: đang chờ máy chủ trả lời Thu nợ của đơn A mà bấm sang đơn B, thì trả lời chậm của A không được
// đè khung B (bảng vẫn cập nhật).
func TestTrinhDuyet_DonHang_KhungChiTiet_TraLoiCham(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var a, c *sales.Order
	b.locked(func() {
		ctx, chu := context.Background(), chuUser(t, b.s)
		p := int64(100000)
		mk := func(at time.Time) *sales.Order {
			o, err := sales.Create(ctx, b.s.DB, chu, at, sales.OrderInput{Cash: 50000, Lines: []sales.LineInput{
				{ProductID: productID(t, b.s, "SH-3X6-12"), Qty: units.MustDecimal("2"), Price: &p}}})
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		a = mk(time.Now().Add(-2 * time.Hour))
		c = mk(time.Now().Add(-time.Hour))
	})
	b.run(chromedp.Navigate(b.base + "/sales"))
	b.waitJS("trang Đơn hàng", `!!document.querySelector('#order-rows')`)
	b.exec(orderDetJS + `;window.S = window.S || {}`)
	row := func(o *sales.Order) string {
		return `document.querySelector('#order-rows tr[data-xem="sale-` + fmt.Sprint(o.ID) + `"] td:nth-child(2)').click()`
	}
	b.exec(row(a))
	b.waitJS("mở a", `D.open() === 'sale-`+fmt.Sprint(a.ID)+`'`)
	b.exec(`D.box().querySelector('[data-detail-act="debt"]').click()`)
	b.typeIn(`[data-detail-box] [data-detail-form="debt"] input[name=amount]`, "10000")
	b.slowPOST(1500)
	b.exec(`D.box().querySelector('[data-detail-form="debt"] [type=submit]').click()`)
	b.exec(row(c))
	b.waitJS("mở c", `D.open() === 'sale-`+fmt.Sprint(c.ID)+`'`)
	time.Sleep(2500 * time.Millisecond)
	if got := evalJS[string](b, `D.open() + ' ' + D.xem()`); got != fmt.Sprintf("sale-%d sale-%d", c.ID, c.ID) {
		t.Errorf("trả lời chậm của a đè khung c: %q", got)
	}
	b.waitJS("bảng vẫn cập nhật nợ của a", `document.querySelector('#order-rows tr[data-xem="sale-`+fmt.Sprint(a.ID)+`"] td:nth-child(8)').textContent.trim() === '140.000'`)
}
