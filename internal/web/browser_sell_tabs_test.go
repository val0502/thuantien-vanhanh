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

// T086: màn hình bán hàng, tab chứng từ, dải bước, tự lưu, Mở đơn (spec.md tiêu chí 11.1–11.10).

// Đoạn JS đọc trạng thái màn hình bán hàng.
const sellJS = `
window.S = {
  tabs: function () { return [].slice.call(document.querySelectorAll('[data-tab-list] [data-tab]')).map(function (t) {
    return t.dataset.tab + ':' + t.querySelector('.tab-kind').textContent.trim() + ':' + t.querySelector('.tab-name').textContent.trim() + (t.classList.contains('on') ? '*' : ''); }).join('|'); },
  doc: function () { var d = document.querySelector('#work .doc:not([hidden])'); return d ? d.dataset.doc + ':' + d.dataset.id : ''; },
  steps: function () { return document.querySelector('[data-steps]').textContent.replace(/\s+/g, ' ').trim(); },
  focus: function () { var a = document.activeElement; return a ? (a.dataset.find !== undefined ? 'find' : a.name || a.tagName) : ''; },
  toast: function () { var t = document.querySelector('[data-toast]'); return t && !t.hidden ? t.textContent : ''; }
};`

func (b *browser) sellOpen() {
	b.t.Helper()
	b.open("/sell")
	b.exec(sellJS)
	b.waitJS("màn hình bán hàng sẵn sàng", `document.querySelector('#sell').dataset.ready === '1'`)
}

func (b *browser) key(k string, mods ...chromedp.Modifier) {
	b.t.Helper()
	var opts []chromedp.KeyOption
	if len(mods) > 0 {
		opts = append(opts, chromedp.KeyModifiers(mods...))
	}
	b.run(chromedp.KeyEvent(k, opts...))
}

func TestTrinhDuyet_BanHang_Tab(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	ctx := context.Background()
	owner := chuUser(t, b.s)

	// 11.1: chưa có tab nào → có sẵn một nháp trống, con trỏ ở ô tìm; trang có thanh tab, dải bước, hai cột.
	b.sellOpen()
	b.waitJS("có một tab nháp", `S.tabs().split('|').length === 1 && S.doc().indexOf('draft:') === 0`)
	first := strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:")
	if got := evalJS[string](b, `S.tabs()`); got != fmt.Sprintf("draft:%s:Nháp:Nháp %s*", first, first) {
		t.Errorf("tab đầu = %q", got)
	}
	if !b.truthy(`document.querySelector('#work .doc .doc-left') && document.querySelector('#work .doc .doc-right')`) {
		t.Error("vùng làm việc thiếu hai cột")
	}
	b.waitJS("con trỏ ở ô tìm", `S.focus() === 'find'`)
	if got := evalJS[string](b, `S.steps()`); !strings.Contains(got, "Nháp "+first+" (đang lập)") || !strings.Contains(got, "Hóa đơn khi thanh toán") {
		t.Errorf("dải bước nháp = %q", got)
	}

	// 11.3: F2 → nháp mới ở tab mới, con trỏ ở ô tìm.
	b.key(kb.F2)
	b.waitJS("tab thứ hai", `S.tabs().split('|').length === 2 && S.doc() !== 'draft:`+first+`'`)
	second := strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:")
	b.waitJS("con trỏ ở ô tìm của nháp mới", `S.focus() === 'find'`)

	// 11.6: sửa là lưu ngay, dải bước ghi giờ lưu. Nháp cần có hàng (giảm đơn không quá tiền hàng).
	var sid int64
	fmt.Sscan(second, &sid)
	b.locked(func() {
		if _, err := sales.AddDraftLine(ctx, b.s.DB, owner, time.Now(), sid, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("2")}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab="draft:` + second + `"]').click()`) // mở lại tab: tải mảnh mới
	b.waitJS("dòng hàng hiện", `document.querySelectorAll('#work .doc:not([hidden]) [data-line]').length === 1`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) input[name=order_disc]`, "5000"+kb.Tab))
	// Chờ máy chủ tính lại (74.000 − 5.000), không chỉ chờ chữ "đã lưu".
	b.waitJS("nháp tự lưu", `S.steps().indexOf('✓ Nháp tự lưu lúc') >= 0 && document.querySelector('#work .doc').dataset.due === '69000'`)
	b.locked(func() {
		if d, err := sales.GetDraft(ctx, b.s.DB, sid); err != nil || d.OrderDisc == nil || *d.OrderDisc != 5000 {
			t.Errorf("giảm đơn chưa lưu lên máy chủ: %+v %v", d, err)
		}
	})

	// 11.6: mất mạng → báo đỏ, giữ chữ đang gõ; có mạng lại thì sửa tiếp lưu được. Mất mạng giả bằng fetch
	// luôn hỏng như trình duyệt báo khi rớt mạng (TypeError).
	b.exec(`S.fetch = window.fetch; window.fetch = function () { return Promise.reject(new TypeError('Failed to fetch')); }`)
	b.run(chromedp.SetValue(`#work .doc:not([hidden]) input[name=order_disc]`, ""), chromedp.SendKeys(`#work .doc:not([hidden]) input[name=order_disc]`, "7000"+kb.Tab))
	b.waitJS("báo lưu không được", `document.querySelector('[data-steps] .save-err')`)
	if v := evalJS[string](b, `document.querySelector('#work .doc:not([hidden]) input[name=order_disc]').value`); v != "7000" {
		t.Errorf("mất mạng: ô giảm đơn thành %q, muốn giữ 7000", v)
	}
	b.exec(`window.fetch = S.fetch`)
	b.waitJS("tự lưu lại khi có mạng (không gõ thêm)", `!document.querySelector('[data-steps] .save-err') && document.querySelector('#work .doc').dataset.due === '67000'`)
	b.locked(func() {
		if d, err := sales.GetDraft(ctx, b.s.DB, sid); err != nil || d.OrderDisc == nil || *d.OrderDisc != 7000 {
			t.Errorf("sau khi có mạng: giảm đơn %+v %v, muốn 7000", d, err)
		}
	})

	// 11.2: tải lại trang vẫn còn hai tab (nhớ theo tài khoản trên máy), tab đang mở giữ nguyên.
	b.sellOpen()
	b.waitJS("tải lại còn hai tab", `S.tabs().split('|').length === 2`)
	if got := evalJS[string](b, `S.doc()`); got != "draft:"+second {
		t.Errorf("tải lại: đang mở %q, muốn draft:%s", got, second)
	}

	// 11.4: đóng tab nháp đầu → không mất, nằm trong Nháp chờ; bấm thì mở lại thành tab.
	b.exec(`document.querySelector('[data-tab="draft:` + first + `"] [data-close]').click()`)
	b.waitJS("còn một tab", `S.tabs().split('|').length === 1`)
	b.waitJS("Nháp chờ (1)", `document.querySelector('[data-waiting-n]').textContent === '1'`)
	b.exec(`document.querySelector('[data-waiting]').click()`)
	b.waitJS("danh sách Nháp chờ", `document.querySelector('[data-waiting-pop] [data-draft="`+first+`"]')`)
	if strings.Contains(evalJS[string](b, `document.querySelector('[data-waiting-pop]').textContent`), "Nháp "+second) {
		t.Error("Nháp chờ có nháp đang mở ở máy này")
	}
	b.exec(`document.querySelector('[data-waiting-pop] [data-draft="` + first + `"]').click()`)
	b.waitJS("mở lại nháp đầu", `S.doc() === 'draft:`+first+`' && S.tabs().split('|').length === 2`)

	// 11.8: thanh toán → tab nháp thành tab hóa đơn tại chỗ; dải bước đổi.
	price := int64(37000)
	var fid int64
	fmt.Sscan(first, &fid)
	b.locked(func() {
		if _, err := sales.AddDraftLine(ctx, b.s.DB, owner, time.Now(), fid, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("2")}); err != nil {
			t.Error(err)
		}
	})
	_ = price
	b.exec(`document.querySelector('[data-tab="draft:` + first + `"]').click()`) // mở lại tab: tải mảnh mới từ máy chủ
	b.waitJS("dòng mới hiện", `document.querySelectorAll('#work .doc:not([hidden]) [data-line]').length === 1`)
	pos := evalJS[int](b, `[].indexOf.call(document.querySelectorAll('[data-tab-list] [data-tab]'), document.querySelector('[data-tab="draft:`+first+`"]'))`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) input[name=cash]`, "100000"))
	b.key(kb.F9)
	b.complete() // 003: khung xem trước
	b.waitJS("tab thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
	tabs := strings.Split(evalJS[string](b, `S.tabs()`), "|")
	if len(tabs) != 2 || !strings.HasPrefix(tabs[pos], "sale:") || !strings.Contains(tabs[pos], ":Hóa đơn:BH") {
		t.Errorf("sau thanh toán tab = %v; muốn tab hóa đơn ở vị trí %d", tabs, pos)
	}
	if got := evalJS[string](b, `S.steps()`); !strings.Contains(got, "Nháp "+first+" ✓") || !strings.Contains(got, "Hóa đơn BH") {
		t.Errorf("dải bước hóa đơn = %q", got)
	}
	// 11.10: hóa đơn chỉ xem: ô tìm mờ, không có ô sửa dòng.
	if !b.truthy(`document.querySelector('#work .doc:not([hidden]) .find-q').disabled && !document.querySelector('#work .doc:not([hidden]) [data-line-form]')`) {
		t.Error("tab hóa đơn còn sửa được")
	}
	saleCode := evalJS[string](b, `document.querySelector('#work .doc:not([hidden])').dataset.code`)

	// 11.9: ô Mở đơn: mã đang mở → chuyển sang; mã khác → tab mới; mã không có → báo.
	b.exec(`document.querySelector('[data-tab="draft:` + second + `"]').click()`)
	b.waitJS("về nháp hai", `S.doc() === 'draft:`+second+`'`)
	b.key(kb.F6)
	b.waitJS("con trỏ ở ô Mở đơn", `document.activeElement && document.activeElement.name === 'code'`)
	b.run(chromedp.SendKeys(`[data-open-doc] input`, strings.ToLower(saleCode)+kb.Enter))
	b.waitJS("chuyển sang hóa đơn đã mở", `S.doc().indexOf('sale:') === 0 && S.tabs().split('|').length === 2`)
	b.run(chromedp.SendKeys(`[data-open-doc] input`, "BH999999"+kb.Enter))
	b.waitJS("báo không có mã", `S.toast().indexOf('Không có') >= 0`)

	// Alt+1 sang tab thứ nhất.
	b.key("1", chromedp.ModifierAlt)
	b.waitJS("Alt+1", `S.tabs().split('|')[0].slice(-1) === '*'`)
}

// sellDraftWithLine mở /sell, thêm 2 mét NANO9-394 (74.000 đ) vào nháp đang mở, tải lại mảnh; trả mã nháp.
func sellDraftWithLine(t *testing.T, b *browser) int64 {
	t.Helper()
	b.sellOpen()
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:"), &id)
	b.locked(func() {
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("2")}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng hàng hiện", `document.querySelectorAll('#work [data-line]').length === 1 && document.querySelector('#work .doc').dataset.due === '74000'`)
	return id
}

// 11.6, lỗi tìm ra khi viết T086: kết quả lần lưu trước về muộn không được đè lần sửa sau. Kết quả lần lưu
// đầu về chậm 1,5 giây, các lần sau về ngay: gõ giảm đơn 1.000 rồi 2.000; cuối cùng trang và máy chủ còn
// 2.000 (trang không quay về kết quả 1.000).
func TestTrinhDuyet_BanHang_LuuChongNhau(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(`S.fetch = window.fetch; S.posts = 0; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); if (!o || o.method !== 'POST' || S.posts++ > 0) return p; return p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 1500); }); }); }`)
	in := `#work .doc input[name=order_disc]`
	b.run(chromedp.SendKeys(in, "1000"+kb.Tab), chromedp.SetValue(in, ""), chromedp.SendKeys(in, "2000"+kb.Tab))
	time.Sleep(2500 * time.Millisecond) // quá giờ kết quả đầu về
	b.waitJS("hết lưu", `!document.querySelector('[data-steps] .save-err')`)
	if got := evalJS[string](b, `document.querySelector('#work .doc').dataset.due + ' ' + document.querySelector('`+in+`').value`); got != "72000 2.000" {
		t.Errorf("sau hai lần sửa liền: %q, muốn \"72000 2.000\"", got)
	}
	b.locked(func() {
		if d, err := sales.GetDraft(context.Background(), b.s.DB, id); err != nil || d.OrderDisc == nil || *d.OrderDisc != 2000 {
			t.Errorf("máy chủ: %+v %v, muốn giảm đơn 2000", d, err)
		}
	})
}

// 11.6: đang gõ ô khác (tiền khách đưa) lúc kết quả lưu về thì chữ đang gõ còn nguyên, con trỏ còn ở ô.
func TestTrinhDuyet_BanHang_LuuKhongXoaChuDangGo(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(`S.fetch = window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); return (o && o.method === 'POST') ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 800); }); }) : p; }`)
	b.run(chromedp.SendKeys(`#work .doc input[name=order_disc]`, "1000"+kb.Tab), chromedp.SendKeys(`#work .doc input[name=cash]`, "50000"))
	b.waitJS("lưu giảm đơn xong", `document.querySelector('#work .doc').dataset.due === '73000'`)
	if got := evalJS[string](b, `document.activeElement.name + ' ' + document.activeElement.value`); got != "cash 50000" {
		t.Errorf("sau khi lưu về: ô đang gõ %q, muốn \"cash 50000\"", got)
	}
}

// 11.6 + 11.8: gõ giảm đơn rồi F9 ngay (chưa rời ô; mạng chậm: lần lưu tới máy chủ sau 500 ms, thanh toán
// tới ngay) thì hóa đơn vẫn theo giảm đơn vừa gõ, và tiền khách đưa đã gõ không mất.
func TestTrinhDuyet_BanHang_ThanhToanSauKhiLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(`S.fetch = window.fetch; window.fetch = function (u, o) { if (!o || o.method !== 'POST' || /\/pay$/.test(u)) return S.fetch.call(window, u, o); return new Promise(function (ok) { setTimeout(ok, 500); }).then(function () { return S.fetch.call(window, u, o); }); }`)
	b.run(chromedp.SendKeys(`#work .doc input[name=cash]`, "71000"), chromedp.SendKeys(`#work .doc input[name=order_disc]`, "3000"))
	b.key(kb.F9)
	b.complete() // 003: khung xem trước
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:"), &id)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, id)
		if err != nil || o.DiscountAmount != 3000 || o.AmountDue != 71000 || o.Debt != 0 {
			t.Errorf("hóa đơn: %+v %v; muốn giảm 3000, cần trả 71000, không nợ", o, err)
		}
	})
}
