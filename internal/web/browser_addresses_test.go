package web

import (
	"context"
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
