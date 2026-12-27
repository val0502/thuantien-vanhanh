package web

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/booking"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T012: ô Giao hàng trên màn bán hàng trong trình duyệt (specs/004-giao-hang câu chuyện 1, bản vẽ 9 tab A)
// [GH-01, GH-08].

const shipJS = `
window.G = {
  f: function () { return document.querySelector('#work .doc:not([hidden]) [data-ship-form]'); },
  v: function (n) { return G.f().elements[n].value; },
  m: function () { var c = G.f().querySelector('input[name=method]:checked'); return c ? c.value : ''; },
  shown: function (sel) { var e = G.f().querySelector(sel); return !!e && e.offsetParent !== null; },
  // Khung chọn địa chỉ (specs/008-so-dia-chi-giao): các dòng đang hiện, khi khung mở.
  drop: function () { var d = document.querySelector('[data-addr-pick]'); return d && !d.hidden ? [].map.call(d.querySelectorAll('[data-addr-res] .o'), function (o) { return o.dataset.a; }) : []; }
};`

// shipDraft đọc ô giao của nháp trên máy chủ.
func shipDraft(t *testing.T, b *browser, id int64) sales.Shipping {
	t.Helper()
	var s sales.Shipping
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil {
			t.Fatal(err)
		}
		s = d.Shipping
	})
	return s
}

func TestTrinhDuyet_GiaoHang_OGiao(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	// A đã có một đơn giao tới "Ấp 5, sau trường" (Chị B).
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		d, err := sales.NewDraft(ctx, b.s.DB, u, time.Now())
		if err == nil {
			_, err = sales.AddDraftLine(ctx, b.s.DB, u, time.Now(), d.ID, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")})
		}
		if err == nil {
			err = sales.SetDraftCustomer(ctx, b.s.DB, u, time.Now(), d.ID, fx.a.ID)
		}
		if err == nil {
			err = sales.SetDraftShipping(ctx, b.s.DB, u, time.Now(), d.ID, sales.ShippingInput{Method: "own", Address: "Ấp 5, sau trường", Phone: "0900 000 077"})
		}
		if err == nil { // từ 0.6.0 đơn có giao Lưu đơn đặt (005 FR-301)
			_, err = booking.Book(ctx, b.s.DB, u, time.Now(), d.ID, booking.BookInput{Cash: 37000})
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	id := sellDraftWithLine(t, b)
	b.exec(custJS + shipJS)
	if got := evalJS[string](b, `G.m() + "|" + G.shown("[data-ship-fields]")`); got != "pickup|false" {
		t.Errorf("nháp mới: %q, muốn Khách lấy, ẩn các ô", got)
	}
	// Chọn khách A.
	b.key(kb.F4)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, fx.a.Code))
	b.waitJS("danh sách", `K.hits('customer').length > 0 && K.hits('customer')[0].indexOf('>`+fx.a.Code+`') === 0`)
	b.key(kb.Enter)
	b.waitJS("thẻ khách A", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	// F10 tới ô cách giao; → chọn Xe nhà: điền sẵn theo lần giao gần nhất.
	b.key(kb.F10)
	b.waitJS("F10: con trỏ ở cách giao", `document.activeElement && document.activeElement.name === 'method'`)
	b.key(kb.ArrowRight)
	b.waitJS("Xe nhà điền sẵn", `G.m() === 'own' && G.shown('[data-ship-fields]') && G.v('address') === 'Ấp 5, sau trường'`)
	if got := evalJS[string](b, `!G.f().elements.receiver + '|' + G.v('phone') + '|' + G.shown('[data-ship-out]') + '|' + G.f().querySelector('[data-ship-time]').disabled`); got != "true|0900 000 077|false|true" {
		t.Errorf("Xe nhà: %q", got)
	}
	// Bấm ô địa chỉ: khung chọn có địa chỉ cũ và địa chỉ của khách, chọn "Ấp 1" (thay danh sách thả xuống,
	// specs/008-so-dia-chi-giao câu chuyện 1).
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("danh sách địa chỉ cũ", `G.drop().length === 2`)
	b.key(kb.ArrowDown)
	b.key(kb.ArrowDown)
	b.key(kb.Enter)
	b.waitJS("chọn Ấp 1", `G.v('address') === 'Ấp 1' && G.v('phone') === '0900 000 019'`)
	waitFor(t, "lưu Ấp 1", func() bool { s := shipDraft(t, b, id); return s.Address == "Ấp 1" && s.Phone == "0900 000 019" })
	// Ô ngày giao không tràn khung.
	if out := evalJS[bool](b, `(function(){ var f = G.f().getBoundingClientRect(); return [].some.call(G.f().querySelectorAll('input:not([type=radio])'), function (i) { var r = i.getBoundingClientRect(); return r.width > 0 && (r.right > f.right + 0.5 || r.left < f.left - 0.5); }); })()`); out {
		t.Error("có ô tràn khung Giao hàng")
	}
	// Xe ngoài: hiện Người chở, Xe thu.
	// Bấm bằng JS: ô Giao hàng có thể vừa được thay sau lần lưu trước (chromedp giữ nút cũ thì báo mất nút).
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-ship-form] input[value=outside]').click()`)
	b.waitJS("Xe ngoài", `G.shown('[data-ship-out]') && G.shown('[name=carrier_fee]')`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [name=carrier]`, "Anh Tám"+kb.Tab))
	// Mất mạng giữa chừng: gõ Xe thu, có mạng lại thì vẫn lưu.
	b.exec(`S.fetch = window.fetch; S.off = true; window.fetch = function (u, o) { return S.off && o && o.method === 'POST' ? Promise.reject(new TypeError('Failed to fetch')) : S.fetch.call(window, u, o); }`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [name=carrier_fee]`, "60000"+kb.Tab))
	time.Sleep(300 * time.Millisecond)
	b.exec(`S.off = false`)
	waitFor(t, "lưu Xe thu khi có mạng lại", func() bool {
		s := shipDraft(t, b, id)
		return s.Method == "outside" && s.Carrier == "Anh Tám" && s.CarrierFee != nil && *s.CarrierFee == 60000
	})
	// Xóa SĐT: F9 không có nút lưu; nhập lại thì Lưu đơn đặt (005), đơn đặt có giao.
	b.exec(`G.f().elements.phone.select()`) // xóa bằng phím như người dùng (đặt value bằng JS không có sự kiện change)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [name=phone]`, kb.Backspace+kb.Tab))
	waitFor(t, "lưu SĐT trống", func() bool { return shipDraft(t, b, id).Phone == "" })
	b.key(kb.F9)
	b.waitJS("xem trước báo thiếu", `!!K.pv() && K.pvText().indexOf('Đơn giao cần địa chỉ và số điện thoại người nhận') >= 0 && !K.pv().querySelector('[data-complete]')`)
	b.key(kb.Escape)
	b.waitJS("đóng xem trước", `!K.pv()`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [name=phone]`, "0900 000 019"+kb.Tab))
	waitFor(t, "lưu SĐT", func() bool { return shipDraft(t, b, id).Phone == "0900 000 019" })
	b.key(kb.F9)
	b.waitJS("xem trước có Giao tới", `!!K.pv() && !!K.pv().querySelector('[data-pv-ship]') && !!K.pv().querySelector('[data-complete]')`)
	if strings.Contains(evalJS[string](b, `K.pvText()`), "60.000") {
		t.Error("xem trước có Xe thu")
	}
	b.complete()
	b.waitJS("tab đơn đặt có Giao tới", `!!document.querySelector('#work .doc:not([hidden]) [data-booking-ship]')`)
}

// waitFor đợi tới khi ok() đúng (tối đa 5 giây), như waitJS nhưng xem phía máy chủ.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("đợi %s: quá 5 giây", what)
}
