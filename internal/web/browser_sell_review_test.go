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

// Review T084–T087: chuyển tab giữa lúc lưu, thanh toán, tải hỏng; thùng rác; tab nhớ trong máy đã hỏng.

// slowPOST làm kết quả mọi yêu cầu POST (trừ khi skip khớp địa chỉ) về chậm ms mili giây.
func (b *browser) slowPOST(ms int) {
	b.exec(fmt.Sprintf(`S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); if (!o || o.method !== 'POST') return p; return p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, %d); }); }); }`, ms))
}

// twoDrafts: nháp A có 2 mét NANO9-394 (74.000), rồi F2 mở nháp B; trả mã A, B; đang mở B.
func twoDrafts(t *testing.T, b *browser) (int64, int64) {
	a := sellDraftWithLine(t, b)
	b.key(kb.F2)
	b.waitJS("nháp B", `S.tabs().split('|').length === 2 && S.doc() !== 'draft:`+fmt.Sprint(a)+`'`)
	var bid int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:"), &bid)
	return a, bid
}

func (b *browser) clickTab(key string) {
	b.t.Helper()
	b.exec(`document.querySelector('[data-tab="` + key + `"]').click()`)
}

// Sửa nháp A (lần lưu về chậm, lần sửa sau còn xếp hàng) rồi chuyển sang B: B không bị mảnh A đè, lần sửa
// sau cùng của A vẫn lên máy chủ.
func TestTrinhDuyet_BanHang_ChuyenTabKhiDangLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a, bid := twoDrafts(t, b)
	b.clickTab(fmt.Sprintf("draft:%d", a))
	b.waitJS("về A", fmt.Sprintf(`S.doc() === 'draft:%d' && document.querySelector('#work .doc').dataset.due === '74000'`, a))
	b.slowPOST(800)
	in := `#work .doc input[name=order_disc]`
	b.run(chromedp.SendKeys(in, "1000"+kb.Tab), chromedp.SetValue(in, ""), chromedp.SendKeys(in, "2000"+kb.Tab))
	b.clickTab(fmt.Sprintf("draft:%d", bid))
	b.waitJS("sang B", fmt.Sprintf(`S.doc() === 'draft:%d'`, bid))
	time.Sleep(2500 * time.Millisecond) // hai lần lưu của A về hết
	if got := evalJS[string](b, `S.doc()`); got != fmt.Sprintf("draft:%d", bid) {
		t.Errorf("sau khi lưu A về: đang hiện %q, muốn B (draft:%d)", got, bid)
	}
	b.locked(func() {
		if d, err := sales.GetDraft(context.Background(), b.s.DB, a); err != nil || d.OrderDisc == nil || *d.OrderDisc != 2000 {
			t.Errorf("nháp A trên máy chủ: %+v %v, muốn giảm đơn 2000", d, err)
		}
	})
	b.clickTab(fmt.Sprintf("draft:%d", a))
	b.waitJS("A còn 2.000", `document.querySelector('#work .doc').dataset.due === '72000'`)
}

// Mất mạng khi sửa A rồi chuyển sang B sửa tiếp: không lần sửa nào bị bỏ, có mạng lại thì cả hai tự lưu.
func TestTrinhDuyet_BanHang_ChuyenTabKhiMatMang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a, bid := twoDrafts(t, b)
	b.locked(func() {
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), bid, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")}); err != nil {
			t.Error(err)
		}
	})
	b.clickTab(fmt.Sprintf("draft:%d", a))
	b.waitJS("về A", fmt.Sprintf(`S.doc() === 'draft:%d' && document.querySelector('#work .doc').dataset.due === '74000'`, a))
	b.exec(`S.fetch = window.fetch; S.off = true; window.fetch = function (u, o) { return S.off && o && o.method === 'POST' ? Promise.reject(new TypeError('Failed to fetch')) : S.fetch.call(window, u, o); }`)
	b.run(chromedp.SendKeys(`#work .doc input[name=order_disc]`, "4000"+kb.Tab))
	b.waitJS("báo chưa lưu", `document.querySelector('[data-steps] .save-err')`)
	b.clickTab(fmt.Sprintf("draft:%d", bid))
	b.waitJS("sang B", fmt.Sprintf(`S.doc() === 'draft:%d' && document.querySelector('#work .doc').dataset.due === '37000'`, bid))
	b.run(chromedp.SendKeys(`#work .doc input[name=order_disc]`, "1000"+kb.Tab))
	b.waitJS("B báo chưa lưu", `document.querySelector('[data-steps] .save-err')`)
	if !b.truthy(fmt.Sprintf(`document.querySelector('[data-tab="draft:%d"]').classList.contains('unsaved')`, a)) {
		t.Error("tab A không có dấu chưa lưu khi đang ở tab B")
	}
	b.exec(`S.off = false`)
	b.waitJS("tab A hết dấu chưa lưu", fmt.Sprintf(`!document.querySelector('[data-tab="draft:%d"]').classList.contains('unsaved')`, a))
	b.locked(func() {
		if d, err := sales.GetDraft(context.Background(), b.s.DB, a); err != nil || d.OrderDisc == nil || *d.OrderDisc != 4000 {
			t.Errorf("nháp A: %+v %v, muốn giảm đơn 4000 sau khi có mạng", d, err)
		}
	})
	b.waitJS("B lưu xong", `document.querySelector('#work .doc').dataset.due === '36000'`)
	b.locked(func() {
		if d, err := sales.GetDraft(context.Background(), b.s.DB, bid); err != nil || d.OrderDisc == nil || *d.OrderDisc != 1000 {
			t.Errorf("nháp B: %+v %v, muốn giảm đơn 1000 sau khi có mạng", d, err)
		}
	})
	if got := evalJS[string](b, `S.doc()`); got != fmt.Sprintf("draft:%d", bid) {
		t.Errorf("lưu A xong lại hiện %q, muốn vẫn ở B", got)
	}
}

// Bấm thanh toán A (kết quả về chậm) rồi sang B: B giữ nguyên; tab A thành hóa đơn tại chỗ.
func TestTrinhDuyet_BanHang_ChuyenTabKhiThanhToan(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a, bid := twoDrafts(t, b)
	b.clickTab(fmt.Sprintf("draft:%d", a))
	b.waitJS("về A", fmt.Sprintf(`S.doc() === 'draft:%d' && document.querySelector('#work .doc').dataset.due === '74000'`, a))
	b.run(chromedp.SendKeys(`#work .doc input[name=cash]`, "74000"))
	b.slowPOST(800)
	b.key(kb.F9)
	b.complete() // 003: Hoàn thành ở khung xem trước, rồi sang B khi kết quả chưa về
	b.clickTab(fmt.Sprintf("draft:%d", bid))
	b.waitJS("sang B", fmt.Sprintf(`S.doc() === 'draft:%d'`, bid))
	b.waitJS("tab A thành hóa đơn", `S.tabs().split('|')[0].indexOf('sale:') === 0`)
	if got := evalJS[string](b, `S.doc()`); got != fmt.Sprintf("draft:%d", bid) {
		t.Errorf("thanh toán A xong lại hiện %q, muốn vẫn ở B", got)
	}
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, bid)
		if err != nil || d.Status != sales.DraftOpen {
			t.Errorf("nháp B: %+v %v, muốn còn mở (không bị thanh toán nhầm)", d, err)
		}
	})
}

// Bấm sang tab khác lúc mất mạng: báo, vẫn ở tab cũ (tab đánh dấu và nội dung khớp nhau).
func TestTrinhDuyet_BanHang_MoTabHongMang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a, bid := twoDrafts(t, b)
	b.exec(`S.fetch = window.fetch; window.fetch = function () { return Promise.reject(new TypeError('Failed to fetch')); }`)
	b.clickTab(fmt.Sprintf("draft:%d", a))
	b.waitJS("báo không tải được", `S.toast().indexOf('Không tải được') >= 0`)
	tabs := evalJS[string](b, `S.tabs()`)
	if !strings.Contains(tabs, fmt.Sprintf("draft:%d:Nháp:Nháp %d*", bid, bid)) || evalJS[string](b, `S.doc()`) != fmt.Sprintf("draft:%d", bid) {
		t.Errorf("tải hỏng: tab %q, nội dung %q; muốn vẫn đánh dấu và hiện B", tabs, evalJS[string](b, `S.doc()`))
	}
}

// Thùng rác bỏ dòng tại chỗ, vẫn ở màn hình bán hàng.
func TestTrinhDuyet_BanHang_ThungRac(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(`document.querySelector('#work .trash').click()`)
	b.waitJS("dòng bị bỏ", `document.querySelectorAll('#work [data-line]').length === 0`)
	if p := evalJS[string](b, `location.pathname`); p != "/sell" {
		t.Errorf("bấm thùng rác chuyển sang %q", p)
	}
	b.locked(func() {
		if d, err := sales.GetDraft(context.Background(), b.s.DB, id); err != nil || len(d.Lines) != 0 {
			t.Errorf("máy chủ còn dòng: %+v %v", d, err)
		}
	})
}

// Danh sách tab trong máy hỏng hoặc trỏ tới nháp không còn: bỏ tab hỏng, báo, không hiện chữ "undefined".
func TestTrinhDuyet_BanHang_TabNhoHong(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	good := strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:")
	b.exec(`var k = 'sell.tabs.' + document.getElementById('sell').dataset.user; localStorage.setItem(k, JSON.stringify({tabs: [{t: 'x<b>', id: '1'}, {t: 'draft', id: 'abc'}, {t: 'draft', id: '999999'}, {t: 'draft', id: '` + good + `'}], on: 7}))`)
	b.sellOpen()
	b.waitJS("còn đúng tab tốt", `S.tabs() === 'draft:`+good+`:Nháp:Nháp `+good+`*' && S.doc() === 'draft:`+good+`'`)
	if b.truthy(`document.getElementById('tabs').textContent.indexOf('undefined') >= 0 || document.querySelector('[data-tab-list] b')`) {
		t.Error("thanh tab hiện chữ undefined hoặc thẻ lạ từ dữ liệu trong máy")
	}
	if got := evalJS[string](b, `S.doc()`); got != "draft:"+good {
		t.Errorf("đang hiện %q, muốn draft:%s", got, good)
	}
	// Tab hỏng (loại lạ, mã không phải số) bị bỏ ngay khi đọc, không gửi yêu cầu nào theo nó.
	if bad := evalJS[string](b, `performance.getEntriesByType('resource').map(function (e) { return e.name; }).filter(function (n) { return /order=1\b|\/draft\/abc/.test(n); }).join(' ')`); bad != "" {
		t.Errorf("đã gửi yêu cầu theo tab hỏng: %s", bad)
	}
}
