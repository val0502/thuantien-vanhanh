package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/delivery"
)

// Khung chọn địa chỉ (addr_pick.js) trong trình duyệt.
const addrJS = `
window.P = {
  box: function () { return document.querySelector('[data-addr-pick]'); },
  open: function () { var b = P.box(); return !!b && !b.hidden; },
  rows: function () { return P.open() ? [].map.call(P.box().querySelectorAll('[data-addr-res] .o'), function (o) { return o.dataset.a; }) : []; },
  cur: function () { var o = P.open() && P.box().querySelector('[data-addr-res] .o.cur'); return o ? o.dataset.a : ''; },
  kb: function () { var o = P.open() && P.box().querySelector('[data-addr-res] .o.on'); return o ? o.dataset.a : ''; },
  text: function () { return P.open() ? P.box().textContent : ''; },
  addrBox: function () { return document.querySelector('#work .doc:not([hidden]) [data-addr-box]'); },
  shown: function () { var t = P.addrBox() && P.addrBox().querySelector('[data-addr-text]'); return t ? t.textContent : ''; }
};`

// specs/008-so-dia-chi-giao câu chuyện 1 tiêu chí 2–8, 11; bản vẽ 15 [GH-08].
func TestTrinhDuyet_SoDiaChi_BanHang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	long := "Công trình nhà kho mới xây phía sau chợ, tổ 7, ấp Bình Phú, xã B, gọi trước khi tới vì hẻm nhỏ xe tải không vào được, đổ hàng ở đầu hẻm"
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		for _, r := range []struct {
			a, p, code string
			day        int
		}{{"Tổ 5, ấp Vĩnh Lợi", "0900 000 789", "BH000901", 2}, {long, "0900 000 456", "BH000902", 20}} {
			if err := delivery.Remember(ctx, b.s.DB, u.ID, fx.a.ID, r.a, r.p, time.Date(2026, 12, r.day, 8, 0, 0, 0, time.Local), r.code); err != nil {
				t.Fatal(err)
			}
		}
	})
	id := sellDraftWithLine(t, b)
	b.exec(custJS + shipJS + addrJS)
	b.key(kb.F4)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, fx.a.Code))
	b.waitJS("danh sách khách", `K.hits('customer').length > 0 && K.hits('customer')[0].indexOf('>`+fx.a.Code+`') === 0`)
	b.key(kb.Enter)
	b.waitJS("thẻ khách A", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	b.key(kb.F10)
	b.waitJS("F10", `document.activeElement && document.activeElement.name === 'method'`)
	b.key(kb.ArrowRight)
	// 1.2: điền sẵn địa chỉ dài (dùng gần nhất), ô hiện đủ chữ, xuống dòng, không tràn.
	b.waitJS("điền sẵn địa chỉ dài", `G.v('address') === `+jsq(long)+` && P.shown() === `+jsq(long))
	if got := evalJS[string](b, `(function(){ var e = P.addrBox(), f = G.f().getBoundingClientRect(), r = e.getBoundingClientRect(); return (e.scrollWidth <= e.clientWidth + 1) + '|' + (r.height > 40) + '|' + (r.right <= f.right + 0.5); })()`); got != "true|true|true" {
		t.Errorf("ô địa chỉ dài (không cắt|xuống dòng|không tràn): %s", got)
	}
	if got := evalJS[string](b, `G.v('phone')`); got != "0900 000 456" {
		t.Errorf("SĐT điền sẵn: %q", got)
	}

	// 1.3: bấm ô → khung mở, con trỏ ở ô tìm; dòng mới trước; dòng đang chọn có dấu; dòng địa chỉ của khách.
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung mở", `P.rows().length === 3 && document.activeElement === P.box().querySelector('[data-addr-q]')`)
	if got := evalJS[string](b, `P.rows().join('|') + '#' + P.cur()`); got != long+"|Tổ 5, ấp Vĩnh Lợi|Ấp 1#"+long {
		t.Errorf("khung chọn: %q", got)
	}
	for _, want := range []string{"Địa chỉ giao · " + fx.a.Code, "✓ đang chọn", "(địa chỉ của khách)", "BH000902", "+ Thêm địa chỉ mới"} {
		if !strings.Contains(evalJS[string](b, `P.text()`), want) {
			t.Errorf("khung chọn thiếu %q", want)
		}
	}
	// Esc: đóng, không đổi gì.
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!P.open() && G.v('address') === `+jsq(long))

	// 1.4, 1.5: mở bằng Enter khi ô đang chọn; gõ lọc, ↓ Enter chọn → ô và SĐT đổi, khung đóng, nháp lưu.
	b.exec(`P.addrBox().focus()`)
	b.key(kb.Enter)
	b.waitJS("Enter mở khung", `P.rows().length === 3`)
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-q]`, "  VĨNH lợi"))
	b.waitJS("lọc vĩnh lợi", `P.rows().join('|') === 'Tổ 5, ấp Vĩnh Lợi' && P.kb() === 'Tổ 5, ấp Vĩnh Lợi'`)
	b.key(kb.Enter)
	b.waitJS("chọn Tổ 5", `!P.open() && G.v('address') === 'Tổ 5, ấp Vĩnh Lợi' && G.v('phone') === '0900 000 789' && P.shown() === 'Tổ 5, ấp Vĩnh Lợi'`)
	waitFor(t, "lưu Tổ 5", func() bool {
		s := shipDraft(t, b, id)
		return s.Address == "Tổ 5, ấp Vĩnh Lợi" && s.Phone == "0900 000 789"
	})
	time.Sleep(500 * time.Millisecond)
	if evalJS[bool](b, `P.open()`) {
		t.Error("khung mở lại sau khi Enter chọn dòng")
	}

	// 1.4, 1.6, 1.7: tìm không khớp, Enter mở phần thêm với chữ đã gõ; thiếu SĐT báo; đủ thì vào sổ, được chọn.
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung mở lại", `P.rows().length === 3`)
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-q]`, "Nhà con gái, ấp Bình Hòa"))
	b.waitJS("không khớp", `P.rows().length === 0 && P.text().indexOf('Không có địa chỉ khớp') >= 0`)
	// trim: chromedp gửi ký tự của Enter sau khi con trỏ đã sang ô địa chỉ (trình duyệt thật bỏ vì keydown đã chặn).
	b.key(kb.Enter)
	b.waitJS("phần thêm", `!P.box().querySelector('[data-addr-new]').hidden && P.box().querySelector('[data-addr-new] textarea').value.trim() === 'Nhà con gái, ấp Bình Hòa' && document.activeElement === P.box().querySelector('[data-addr-new] textarea')`)
	b.key(kb.Enter, chromedp.ModifierCtrl)
	b.waitJS("thiếu SĐT", `!P.box().querySelector('[data-addr-err]').hidden && P.box().querySelector('[data-addr-err]').textContent === 'Ghi địa chỉ và số điện thoại người nhận'`)
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-new] [name=phone]`, "0900 000 321"+kb.Enter))
	b.waitJS("thêm và chọn", `!P.open() && G.v('address') === 'Nhà con gái, ấp Bình Hòa' && G.v('phone') === '0900 000 321'`)
	b.waitJS("báo đã thêm", `document.querySelector('[data-toast]') && document.querySelector('[data-toast]').textContent.indexOf('Đã thêm vào sổ địa chỉ của `+fx.a.Code+`') >= 0`)
	waitFor(t, "lưu địa chỉ mới", func() bool { return shipDraft(t, b, id).Address == "Nhà con gái, ấp Bình Hòa" })
	var inBook bool
	b.locked(func() {
		list, err := delivery.Book(context.Background(), b.s.DB, fx.a.ID, "bình hòa")
		inBook = err == nil && len(list) == 1 && list[0].OrderCode == ""
	})
	if !inBook {
		t.Error("địa chỉ mới chưa vào sổ (chưa dùng)")
	}

	// 1.8: thêm trùng (khác hoa thường) → chọn dòng cũ, báo đã có.
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung có dòng mới", `P.rows().length === 4 && P.cur() === 'Nhà con gái, ấp Bình Hòa'`)
	b.run(chromedp.Click(`[data-addr-pick] [data-addr-add]`))
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-new] textarea`, "TỔ 5,  ẤP VĨNH LỢI"))
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-new] [name=phone]`, "0999"))
	b.run(chromedp.Click(`[data-addr-pick] [data-addr-save]`))
	b.waitJS("trùng chọn dòng cũ", `!P.open() && G.v('address') === 'Tổ 5, ấp Vĩnh Lợi' && G.v('phone') === '0900 000 789'`)
	b.waitJS("báo đã có", `document.querySelector('[data-toast]').textContent.indexOf('Địa chỉ này đã có trong sổ, đã chọn') >= 0`)
}

// jsq viết chuỗi Go thành chuỗi JS (nháy kép).
func jsq(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// specs/008-so-dia-chi-giao câu chuyện 2 tiêu chí 1–4: mục Địa chỉ giao trong khung chi tiết khách [GH-08].
func TestTrinhDuyet_SoDiaChi_KhachHang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		for _, a := range [][2]string{{"Tổ 5, ấp Vĩnh Lợi", "0900 000 789"}, {"Công trình chợ mới", "0900 000 456"}} {
			if _, _, err := delivery.AddAddress(ctx, b.s.DB, u, fx.a.ID, a[0], a[1]); err != nil {
				t.Fatal(err)
			}
		}
	})
	b.open(fmt.Sprintf("/customers?xem=%d", fx.a.ID))
	b.exec(`window.Q = {
  box: function () { return document.querySelector('[data-cust-detail] [data-sec=addrs]'); },
  rows: function () { var x = Q.box(); return x ? [].map.call(x.querySelectorAll('[data-addr-row]:not([hidden]) .addr-text'), function (td) { return td.textContent; }) : []; },
  head: function () { var x = Q.box(); return x ? x.querySelector('h3').textContent : ''; },
  edits: function () { var x = Q.box(); return x ? x.querySelectorAll('.addr-edit:not([hidden])').length : -1; }
}`)
	b.waitJS("mục Địa chỉ giao", `Q.head() === 'Địa chỉ giao (2)' && Q.rows().join('|') === 'Công trình chợ mới|Tổ 5, ấp Vĩnh Lợi' && Q.edits() === 0`)

	// Sửa tại chỗ: dòng thành ô sửa, Hủy về như cũ; Lưu thì đổi.
	b.exec(`Q.box().querySelector('[data-addr-row] [data-addr-edit]').click()`)
	b.waitJS("dòng sửa", `Q.edits() === 1 && Q.rows().join('|') === 'Tổ 5, ấp Vĩnh Lợi' && document.activeElement.tagName === 'TEXTAREA'`)
	b.exec(`Q.box().querySelector('.addr-edit:not([hidden]) [data-addr-cancel]').click()`)
	b.waitJS("Hủy sửa", `Q.edits() === 0 && Q.rows().length === 2 && !!document.querySelector('[data-cust-sheet]:not([hidden])')`)
	b.exec(`Q.box().querySelector('[data-addr-row] [data-addr-edit]').click()`)
	b.run(chromedp.SendKeys(`[data-sec=addrs] .addr-edit:not([hidden]) textarea`, ", đầu hẻm 3"))
	b.key(kb.Enter, chromedp.ModifierCtrl)
	b.waitJS("Lưu sửa", `Q.rows().join('|') === 'Công trình chợ mới, đầu hẻm 3|Tổ 5, ấp Vĩnh Lợi' && Q.edits() === 0`)

	// Esc trong dòng sửa: chỉ bỏ dòng sửa, khung khách còn mở.
	b.exec(`Q.box().querySelector('[data-addr-add]').click()`)
	b.waitJS("dòng thêm", `Q.edits() === 1 && document.activeElement === Q.box().querySelector('[data-addr-new] textarea')`)
	b.key(kb.Escape)
	b.waitJS("Esc bỏ dòng thêm", `Q.edits() === 0 && !!document.querySelector('[data-cust-sheet]:not([hidden])')`)

	// Thêm: thiếu SĐT báo, giữ chữ; đủ thì vào sổ, đầu bảng.
	b.exec(`Q.box().querySelector('[data-addr-add]').click()`)
	b.run(chromedp.SendKeys(`[data-sec=addrs] [data-addr-new] textarea`, "Nhà con gái, ấp Bình Hòa"))
	b.run(chromedp.SendKeys(`[data-sec=addrs] [data-addr-new] [name=phone]`, kb.Enter))
	b.waitJS("thiếu SĐT", `(document.querySelector('[data-cust-detail] .doc-msg.error') || {}).textContent === 'Ghi địa chỉ và số điện thoại người nhận' && Q.box().querySelector('[data-addr-new] textarea').value === 'Nhà con gái, ấp Bình Hòa' && !Q.box().querySelector('[data-addr-new]').hidden`)
	b.run(chromedp.SendKeys(`[data-sec=addrs] [data-addr-new] [name=phone]`, "0900 000 321"+kb.Enter))
	b.waitJS("thêm", `Q.head() === 'Địa chỉ giao (3)' && Q.rows()[0] === 'Nhà con gái, ấp Bình Hòa' && Q.edits() === 0`)

	// Xóa hỏi trước: Hủy không đổi; đồng ý thì mất.
	b.exec(`window.__asked = ''; window.confirm = function (m) { window.__asked = m; return false; }`)
	b.exec(`[].filter.call(Q.box().querySelectorAll('[data-addr-del]'), function (f) { return f.dataset.a === 'Tổ 5, ấp Vĩnh Lợi'; })[0].querySelector('button').click()`)
	time.Sleep(300 * time.Millisecond)
	if got := evalJS[string](b, `window.__asked + '#' + Q.head()`); got != `Xóa "Tổ 5, ấp Vĩnh Lợi" khỏi sổ địa chỉ? Đơn đã bán không đổi.#Địa chỉ giao (3)` {
		t.Errorf("hỏi xóa, Hủy: %q", got)
	}
	b.exec(`window.confirm = function () { return true; }`)
	b.exec(`[].filter.call(Q.box().querySelectorAll('[data-addr-del]'), function (f) { return f.dataset.a === 'Tổ 5, ấp Vĩnh Lợi'; })[0].querySelector('button').click()`)
	b.waitJS("xóa", `Q.head() === 'Địa chỉ giao (2)' && Q.rows().indexOf('Tổ 5, ấp Vĩnh Lợi') < 0`)
	var n int
	b.locked(func() {
		l, err := delivery.Book(context.Background(), b.s.DB, fx.a.ID, "vĩnh lợi")
		if err != nil {
			t.Fatal(err)
		}
		n = len(l)
	})
	if n != 0 {
		t.Error("đã xóa mà sổ còn dòng")
	}
}

// Review 008: khung chọn địa chỉ đang mở thì phím tắt của trang không chạy (F2, F9), Esc luôn đóng khung chọn trước;
// Enter gõ nhanh không chọn theo danh sách cũ; bấm Lưu hai lần không lỗi [GH-08].
func TestTrinhDuyet_SoDiaChi_KhungChonPhim(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	b.locked(func() {
		if err := delivery.Remember(context.Background(), b.s.DB, chuUser(t, b.s).ID, fx.a.ID, "Tổ 5, ấp Vĩnh Lợi", "0900 000 789", time.Now().Add(-time.Hour), "BH000901"); err != nil {
			t.Fatal(err)
		}
	})
	sellDraftWithLine(t, b)
	b.exec(custJS + shipJS + addrJS + `; window.__errs = []; window.addEventListener('error', function (e) { window.__errs.push(e.message); });
window.__posts = 0; (function () { var f = window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST' && /\/addresses$/.test(u)) window.__posts++; return f.apply(this, arguments); }; })();`)
	b.key(kb.F4)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, fx.a.Code))
	b.waitJS("danh sách khách", `K.hits('customer').length > 0 && K.hits('customer')[0].indexOf('>`+fx.a.Code+`') === 0`)
	b.key(kb.Enter)
	b.waitJS("thẻ khách", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	b.key(kb.F10)
	b.key(kb.ArrowRight)
	b.waitJS("điền sẵn", `G.v('address') === 'Tổ 5, ấp Vĩnh Lợi'`)
	tabs := evalJS[int](b, `document.querySelectorAll('[data-tab-list] [data-tab]').length`)

	// F2, F9 khi khung chọn mở: không nháp mới, không xem trước thanh toán; khung chọn còn mở.
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung mở", `P.rows().length === 2 && P.cur() === 'Tổ 5, ấp Vĩnh Lợi'`)
	b.key(kb.F2)
	b.key(kb.F9)
	time.Sleep(500 * time.Millisecond)
	if got := evalJS[string](b, `document.querySelectorAll('[data-tab-list] [data-tab]').length + '|' + P.open() + '|' + !!K.pv()`); got != fmt.Sprintf("%d|true|false", tabs) {
		t.Errorf("phím tắt khi khung chọn mở (tab|mở|xem trước): %q", got)
	}
	// Bấm vào tiêu đề (con trỏ rời ô tìm) rồi Esc: đóng khung chọn.
	b.run(chromedp.Click(`[data-addr-pick] [data-addr-title]`))
	b.key(kb.Escape)
	b.waitJS("Esc sau khi bấm tiêu đề", `!P.open() && G.v('address') === 'Tổ 5, ấp Vĩnh Lợi'`)

	// Gõ địa chỉ mới rồi Enter ngay (trước khi danh sách kịp lọc): mở phần thêm, không chọn dòng đang chọn.
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung mở lại", `P.rows().length === 2 && P.kb() === 'Tổ 5, ấp Vĩnh Lợi'`)
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-q]`, "Nhà ông Bảy"+kb.Enter))
	b.waitJS("phần thêm", `P.open() && !P.box().querySelector('[data-addr-new]').hidden && P.box().querySelector('[data-addr-new] textarea').value.trim() === 'Nhà ông Bảy'`)
	if got := evalJS[string](b, `G.v('address')`); got != "Tổ 5, ấp Vĩnh Lợi" {
		t.Errorf("Enter gõ nhanh đã chọn %q", got)
	}

	// Bấm Lưu hai lần liền: một lần gửi, không lỗi, địa chỉ được chọn.
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-new] [name=phone]`, "0900 000 777"))
	b.exec(`var s = P.box().querySelector('[data-addr-save]'); s.click(); s.click();`)
	b.waitJS("thêm và chọn", `!P.open() && G.v('address') === 'Nhà ông Bảy'`)
	time.Sleep(500 * time.Millisecond)
	if got := evalJS[string](b, `window.__posts + '|' + window.__errs.join(';')`); got != "1|" {
		t.Errorf("bấm Lưu hai lần (số lần gửi|lỗi): %q", got)
	}
}
