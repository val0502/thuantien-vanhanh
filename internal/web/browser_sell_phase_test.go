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
)

// Review cả phase màn hình bán hàng (23/12/2026, T097): các lỗi người dùng gặp được, mỗi test tái hiện một
// lỗi [BH-01].

const lineQty = `#work .doc:not([hidden]) [data-line] input[name=qty]`

// draftCount đếm hóa đơn đã lập (để biết F9 có thanh toán không).
func orderCount(t *testing.T, b *browser) int {
	var n int
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT count(*) FROM sale_orders`).Scan(&n); err != nil {
			t.Fatal(err)
		}
	})
	return n
}

// 11.6: hết phiên đăng nhập lúc đang sửa: về trang đăng nhập (không xóa trắng vùng làm việc); máy chủ lỗi
// (500): báo, vùng làm việc vẫn là nháp (không nhét trang lỗi vào).
func TestTrinhDuyet_BanHang_LoiPhienMayChu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(payJS)

	b.exec(`S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') return Promise.resolve(new Response('<!doctype html><html><body><h1>Lỗi máy chủ</h1></body></html>', {status: 500})); return S.fetch.call(window, u, o); }`)
	b.typeIn(lineQty, "3")
	b.key(kb.Tab)
	b.waitJS("báo lỗi lưu", `/lưu/i.test(document.querySelector('[data-toast]').textContent) && !document.querySelector('[data-toast]').hidden`)
	if got := evalJS[string](b, `(P.d() && P.d().dataset.doc || '') + '|' + document.querySelector('#work').textContent.indexOf('Lỗi máy chủ')`); got != "draft|-1" {
		t.Errorf("máy chủ lỗi 500: vùng làm việc = %q, muốn vẫn là nháp, không có trang lỗi", got)
	}
	b.exec(`window.fetch = S.fetch`)

	b.locked(func() {
		if _, err := b.s.DB.Exec(context.Background(), `DELETE FROM sessions`); err != nil {
			t.Fatal(err)
		}
	})
	b.typeIn(lineQty, "4")
	b.key(kb.Tab)
	b.waitJS("hết phiên: về trang đăng nhập", `location.pathname === '/login'`)
}

// F9 không được thanh toán khi lần lưu nó chờ bị từ chối (422), hoặc khi tổng tiền vừa đổi so với lúc nhấn.
func TestTrinhDuyet_BanHang_F9SauLuuLoi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(payJS)
	before := orderCount(t, b)

	// Số lượng 4 chữ số lẻ (bị từ chối), gõ tiền, F9 ngay: không thanh toán, báo.
	b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, "100000")
	b.typeIn(lineQty, "2,1234")
	b.slowPOST(500)
	b.key(kb.F9)
	time.Sleep(1500 * time.Millisecond)
	if n := orderCount(t, b); n != before {
		t.Fatalf("lưu bị từ chối mà F9 vẫn thanh toán (%d hóa đơn mới)", n-before)
	}
	if b.truthy(`!!document.querySelector('[data-preview]')`) {
		t.Error("lưu bị từ chối mà F9 vẫn mở khung xem trước (003)")
	}
	if got := evalJS[string](b, `S.doc()`); got != fmt.Sprintf("draft:%d", id) {
		t.Errorf("tab sau F9 = %s, muốn còn nháp", got)
	}

	// Bấm "Khách trả đủ" (74.000), thêm 1 (lưu chậm), F9 trong lúc lưu: tổng thành 111.000, không thanh toán.
	b.exec(`window.fetch = S.fetch`)
	b.typeIn(lineQty, "2")
	b.key(kb.Tab)
	b.waitJS("lưu lại 2", `P.d().dataset.due === '74000'`)
	b.exec(`var c = P.d().querySelector('input[name=cash]'); c.value = ''; c.dispatchEvent(new Event('input', {bubbles: true}))`)
	b.exec(`P.d().querySelector('[data-pay-full]').click()`)
	b.slowPOST(800)
	b.exec(`P.d().querySelector('[data-line] [data-plus]').click()`)
	b.key(kb.F9)
	time.Sleep(2 * time.Second)
	if n := orderCount(t, b); n != before {
		t.Errorf("tổng đổi trong lúc chờ mà F9 vẫn thanh toán (%d hóa đơn mới)", n-before)
	}
	if b.truthy(`!!document.querySelector('[data-preview]')`) {
		t.Error("tổng đổi trong lúc chờ mà F9 vẫn mở khung xem trước theo số cũ (003)")
	}
	if !strings.Contains(evalJS[string](b, `document.querySelector('[data-toast]').textContent`), "111.000") {
		t.Errorf("phải báo tổng mới 111.000: %q", evalJS[string](b, `document.querySelector('[data-toast]').textContent`))
	}
}

// 11.31: Enter thêm hàng, Tab, gõ số ngay khi dòng mới chưa lưu xong: số vào đúng dòng mới, dòng cũ giữ nguyên.
func TestTrinhDuyet_BanHang_TabDongDangLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(payJS)
	b.run(chromedp.Focus(`#work .doc:not([hidden]) [data-find]`))
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-find]`, "SH-3X6-12"))
	b.waitJS("có kết quả", `!!P.d().querySelector('[data-hits] [data-hit]')`)
	b.slowPOST(700)
	b.key(kb.Enter)
	b.key(kb.Tab)
	b.run(chromedp.KeyEvent("5"))
	b.exec(`window.fetch = S.fetch`)
	b.waitJS("hai dòng", `P.d().querySelectorAll('[data-line]').length === 2`)
	time.Sleep(1500 * time.Millisecond)
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil || len(d.Lines) != 2 {
			t.Fatalf("nháp: %v %v", d, err)
		}
		if a, c := d.Lines[0].Qty.RatString(), d.Lines[1].Qty.RatString(); a != "2" || c != "5" {
			t.Errorf("số lượng = %s, %s; muốn 2 (dòng cũ giữ nguyên), 5 (dòng mới)", a, c)
		}
	})
}

// 11.11: đang lập phiếu đổi trả (chưa lưu) mà sang tab khác rồi quay lại: số trả đã chọn còn nguyên.
func TestTrinhDuyet_BanHang_DoiTraGiuKhiDoiTab(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	f := newSaleFx(t, b)
	b.sellOpen()
	b.exec(payJS)
	b.openReturn(f.debt.Code)
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`)
	b.waitJS("đã tính", `P.text('[data-ret-refund]') !== '' && P.text('[data-ret-refund]') !== '0'`)
	refund := evalJS[string](b, `P.text('[data-ret-refund]')`)
	b.key("1", chromedp.ModifierAlt)
	b.waitJS("sang tab 1", `S.doc().indexOf('return-new') < 0`)
	n := evalJS[int](b, `S.tabs().split('|').length`)
	b.key(fmt.Sprint(n), chromedp.ModifierAlt)
	b.waitJS("về tab đổi trả", `P.d() && P.d().dataset.doc === 'return-new'`)
	b.waitJS("số trả còn nguyên", `P.d().querySelector('[data-ret-line] input[name=qty]').value === '1' && P.text('[data-ret-refund]') === '`+refund+`'`)
}

// Review T110: mất mạng (lưu dòng mới cứ thất bại, chờ gửi lại) mà nhấn Tab ở ô tìm trống: chờ dòng mới có
// giới hạn, sau đó gõ được ở ô khác (trước đây mọi phím bị nuốt tới khi có mạng).
func TestTrinhDuyet_BanHang_TabKhiMatMang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(payJS)
	find := `#work .doc:not([hidden]) [data-find]`
	b.run(chromedp.Focus(find))
	b.run(chromedp.SendKeys(find, "SH-3X6-12"))
	b.waitJS("có kết quả", `!!P.d().querySelector('[data-hits] [data-hit]')`)
	b.exec(`S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') return Promise.reject(new TypeError('Failed to fetch')); return S.fetch.call(window, u, o); }`)
	b.key(kb.Enter)
	b.key(kb.Tab)
	time.Sleep(3 * time.Second)
	// Phím của chromedp vẫn chèn chữ dù trang chặn keydown; người gõ thật thì bị chặn hẳn. Nên kiểm thẳng: phím
	// gõ ở ô ghi chú đơn có bị trang chặn (defaultPrevented) không.
	blocked := evalJS[bool](b, `(function () { var n = P.d().querySelector('input[name=note]'); n.focus();
		var ev = new KeyboardEvent('keydown', {key: 'a', bubbles: true, cancelable: true}); n.dispatchEvent(ev); return ev.defaultPrevented; })()`)
	if blocked {
		t.Error("3 giây sau khi Tab lúc mất mạng, phím gõ ở ô ghi chú đơn vẫn bị chặn")
	}
	b.exec(`window.fetch = S.fetch`)
}
