package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T018: trang Chờ giao trong trình duyệt (specs/004-giao-hang câu chuyện 2, 3; bản vẽ 9 tab B) [GH-02, GH-04].

const delivJS = `
window.D = {
  col: function (trip) { var c = document.querySelector('[data-trip="' + trip + '"]'); return c ? c.dataset.step : ''; }, // 005: cột mới gộp Chờ soạn, Đã soạn; bước chuyến cũ ở thẻ
  card: function (trip) { return document.querySelector('[data-trip="' + trip + '"]'); },
  text: function (trip) { var c = D.card(trip); return c ? c.textContent.replace(/\s+/g, ' ').trim() : ''; },
  detail: function () { return document.querySelector('[data-trip-detail]'); },
  dlg: function () { return document.querySelector('[data-trip-detail] [data-crew-form]'); },
  pick: function (name, v) { var e = D.dlg().elements[name]; e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); }
};`

// delivSale bán có giao 1 mét NANO9-394 (37.000) cho khách cust, trả cash; trả id chuyến. Đơn giao kiểu 0.5.0
// (legacyPayID; 005 FR-317): bảng mới thay ở việc viết lại trang Chờ giao.
func delivSale(t *testing.T, b *browser, cust int64, cash int64) int64 {
	t.Helper()
	var trip int64
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		d, err := sales.NewDraft(ctx, b.s.DB, u, time.Now())
		if err == nil {
			_, err = sales.AddDraftLine(ctx, b.s.DB, u, time.Now(), d.ID, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")})
		}
		if err == nil && cust != 0 {
			err = sales.SetDraftCustomer(ctx, b.s.DB, u, time.Now(), d.ID, cust)
		}
		if err == nil {
			err = sales.SetDraftShipping(ctx, b.s.DB, u, time.Now(), d.ID, sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077"})
		}
		if err != nil {
			t.Fatal(err)
		}
		order := legacyPayID(t, b.s, d.ID, cash, time.Now())
		if err := b.s.DB.QueryRow(ctx, `SELECT id FROM delivery_trips WHERE order_id = $1`, order).Scan(&trip); err != nil {
			t.Fatal(err)
		}
	})
	return trip
}

func TestTrinhDuyet_GiaoHang_ChoGiao(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var car, tai, hau int64
	var a *customers.Customer
	b.locked(func() {
		car, tai, hau = setupFleet(t, b.s)
		var err error
		a, err = customers.Create(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", ConfirmPhone: true})
		if err != nil {
			t.Fatal(err)
		}
	})
	t1 := delivSale(t, b, a.ID, 17000) // còn nợ 20.000
	t2 := delivSale(t, b, 0, 37000)
	b.open("/deliveries")
	b.exec(delivJS)
	if c := evalJS[string](b, fmt.Sprintf(`D.col(%d) + '|' + D.col(%d)`, t1, t2)); c != "waiting|waiting" {
		t.Fatalf("cột ban đầu: %q", c)
	}
	if got := evalJS[string](b, fmt.Sprintf(`D.text(%d)`, t1)); !hasAll(got, "Còn nợ 20.000", "Ấp 3, gần cầu sắt", a.Code, "chưa gán xe, người") {
		t.Errorf("thẻ: %q", got)
	}
	// Đã soạn → Xe đi chưa có người: khung chi tiết, khối Người đi giao báo thiếu, con trỏ ở ô Xe (quyết định 31:
	// không còn khung Gán người). Esc đóng, thẻ còn Đã soạn. Chọn trong khối là lưu; Xe đi ở đáy khung, khung còn mở.
	sel := func(trip int64, btn string) string { return fmt.Sprintf(`[data-trip="%d"] [%s]`, trip, btn) }
	b.run(chromedp.Click(sel(t1, `data-next="prepared"`)))
	b.waitJS("Đã soạn", fmt.Sprintf(`D.col(%d) === 'prepared'`, t1))
	b.run(chromedp.Click(sel(t1, `data-next="on_road"`)))
	b.waitJS("khối Người đi giao báo thiếu", `!!D.dlg() && !!document.querySelector('[data-crew-error]') && document.activeElement.name === 'vehicle'`)
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung", fmt.Sprintf(`!D.detail() && D.col(%d) === 'prepared'`, t1))
	b.run(chromedp.Click(sel(t1, `data-next="on_road"`)))
	b.waitJS("khối Người đi giao", `!!D.dlg()`)
	b.exec(fmt.Sprintf(`D.pick('vehicle', '%d')`, car))
	b.waitJS("lưu xe", fmt.Sprintf(`!!D.dlg() && D.dlg().elements.vehicle.value === '%d' && !!document.querySelector('[data-saved]')`, car))
	b.exec(fmt.Sprintf(`D.pick('driver', '%d')`, tai))
	b.waitJS("lưu tài xế", fmt.Sprintf(`!!D.dlg() && D.dlg().elements.driver.value === '%d' && D.text(%d).indexOf('Tài') >= 0`, tai, t1))
	b.exec(fmt.Sprintf(`document.querySelector('[data-trip-detail] [name=helpers][value="%d"]').closest('label').click()`, hau))
	b.waitJS("lưu phụ", fmt.Sprintf(`D.text(%d).indexOf('phụ Hậu') >= 0`, t1))
	b.run(chromedp.Click(`[data-trip-detail] [data-sheet-foot] [data-next="on_road"]`))
	b.waitJS("Xe đi ở đáy khung, khung còn mở", fmt.Sprintf(`D.col(%d) === 'on_road' && !!D.detail() && D.detail().dataset.step === 'on_road'`, t1))
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung", `!D.detail()`)
	if got := evalJS[string](b, fmt.Sprintf(`D.text(%d)`, t1)); !hasAll(got, "67C-123.45", "Tài", "phụ Hậu") {
		t.Errorf("thẻ đang giao: %q", got)
	}
	// Lùi một bước.
	b.run(chromedp.Click(sel(t1, `data-undo`)))
	b.waitJS("lùi về Đã soạn", fmt.Sprintf(`D.col(%d) === 'prepared'`, t1))
	// Bấm thẻ: khung chi tiết; Esc đóng.
	b.run(chromedp.Click(fmt.Sprintf(`[data-trip="%d"] .who`, t2)))
	b.waitJS("khung chi tiết", fmt.Sprintf(`!!D.detail() && D.detail().dataset.tripDetail === '%d'`, t2))
	b.key(kb.Escape)
	b.waitJS("Esc đóng chi tiết", `!D.detail()`)
	// Máy khác đổi: trong 10 giây bảng đổi; khung chi tiết đang mở vẫn còn.
	b.run(chromedp.Click(fmt.Sprintf(`[data-trip="%d"] .who`, t1)))
	b.waitJS("mở chi tiết t1", `!!D.detail()`)
	b.locked(func() {
		if err := delivery.Step(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), t2, "waiting", "prepared"); err != nil {
			t.Fatal(err)
		}
	})
	b.waitJS("máy khác đổi: bảng làm mới", fmt.Sprintf(`D.col(%d) === 'prepared'`, t2))
	if !evalJS[bool](b, `!!D.detail()`) {
		t.Error("bảng làm mới mà đóng khung chi tiết")
	}
	// Thu tiền ở khung chi tiết.
	b.run(chromedp.Click(`[data-trip-detail] [data-pay-form] button[type=submit]`))
	b.waitJS("đã thu", `!!D.detail() && D.detail().textContent.indexOf('Đã trả đủ') >= 0`)
	b.waitJS("thẻ hết nợ", fmt.Sprintf(`D.text(%d).indexOf('Còn nợ') < 0`, t1))
	b.key(kb.Escape)
	// Mất mạng: báo; có mạng lại thì tiếp.
	b.exec(`D.fetch = window.fetch; window.fetch = function () { return Promise.reject(new TypeError('Failed to fetch')); }`)
	b.waitJS("báo mất mạng", `document.querySelector('[data-deliv-status]').textContent.indexOf('Mất mạng') >= 0`)
	b.exec(`window.fetch = D.fetch`)
	b.waitJS("có mạng lại", `document.querySelector('[data-deliv-status]').textContent.indexOf('Mất mạng') < 0`)
	b.run(chromedp.Click(sel(t2, `data-next="on_road"`)))
	b.waitJS("Xe đi chưa gán t2: mở Gán người", `!!D.dlg()`)
}

func hasAll(s string, subs ...string) bool {
	for _, x := range subs {
		if !strings.Contains(s, x) {
			return false
		}
	}
	return true
}

// T029, câu chuyện 6: bấm Sửa trên thẻ (chọn địa chỉ cũ, dời ngày), bấm Khách không lấy (lý do bắt buộc), thẻ rời
// bảng [GH-02].
func TestTrinhDuyet_GiaoHang_SuaKhongLay(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var a *customers.Customer
	b.locked(func() {
		var err error
		a, err = customers.Create(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", ConfirmPhone: true})
		if err != nil {
			t.Fatal(err)
		}
	})
	t1 := delivSale(t, b, a.ID, 37000)
	t2 := delivSale(t, b, 0, 37000)
	b.open("/deliveries")
	b.exec(delivJS)
	// Sửa: khung điền sẵn, chọn địa chỉ cũ điền cả số, dời ngày sang mai.
	b.exec(fmt.Sprintf(`D.card(%d).querySelector('[data-edit]').click()`, t1))
	b.waitJS("khung Sửa", `!!document.querySelector('[data-edit-form]')`)
	if v := evalJS[string](b, `document.querySelector('[data-edit-form] [name=address]').value`); v != "Ấp 3, gần cầu sắt" {
		t.Errorf("khung Sửa điền sẵn địa chỉ: %q", v)
	}
	// Chọn địa chỉ cũ qua khung chọn địa chỉ (thay hàng nút "Địa chỉ cũ:", specs/008-so-dia-chi-giao câu chuyện 3).
	b.exec(`var f = document.querySelector('[data-edit-form]'); f.elements.address.value = ''; f.elements.phone.value = '';
		f.querySelector('[data-addr-box]').click()`)
	b.waitJS("khung chọn địa chỉ", `!!document.querySelector('[data-addr-pick]:not([hidden]) [data-addr-res] .o')`)
	if top := evalJS[bool](b, `(function(){var p=document.querySelector('[data-addr-pick] .modal').getBoundingClientRect(); var e=document.elementFromPoint(p.left+p.width/2, p.top+10); return !!e && !!e.closest('[data-addr-pick]');})()`); !top {
		t.Error("khung chọn địa chỉ bị khung Sửa che")
	}
	b.key(kb.Escape)
	b.waitJS("Esc chỉ đóng khung chọn", `document.querySelector('[data-addr-pick]').hidden && !!document.querySelector('[data-edit-form]')`)
	b.exec(`document.querySelector('[data-edit-form] [data-addr-box]').click()`)
	b.waitJS("mở lại khung chọn", `!!document.querySelector('[data-addr-pick]:not([hidden]) [data-addr-res] .o')`)
	b.exec(`document.querySelector('[data-addr-pick] [data-addr-res] .o').click()`)
	b.waitJS("chọn địa chỉ cũ", `(function(){var f=document.querySelector('[data-edit-form]');return f.elements.address.value+'|'+f.elements.phone.value})() === 'Ấp 3, gần cầu sắt|0900 000 077' && document.querySelector('[data-addr-pick]').hidden`)
	tomorrow := time.Now().AddDate(0, 0, 1)
	b.exec(`var f = document.querySelector('[data-edit-form]'); f.elements.date.value = '` + tomorrow.Format("2006-01-02") + `'; f.elements.phone.value = '0900 000 099'`)
	b.exec(`document.querySelector('[data-edit-form] [type=submit]').click()`)
	b.waitJS("lưu xong, thẻ đổi", fmt.Sprintf(`!document.querySelector('[data-edit-form]') && D.text(%d).indexOf('0900 000 099') >= 0 && D.text(%d).indexOf('giao %s') >= 0`, t1, t1, tomorrow.Format("02/01")))
	// Khách không lấy: lý do bắt buộc; có lý do thì thẻ rời bảng.
	b.exec(fmt.Sprintf(`D.card(%d).querySelector('[data-notake]').click()`, t2))
	b.waitJS("khung Khách không lấy", `!!document.querySelector('[data-notake-form]')`)
	b.exec(`document.querySelector('[data-notake-form] [type=submit]').click()`)
	b.waitJS("báo thiếu lý do", `(document.querySelector('[data-notake-form]') || {textContent: ''}).textContent.indexOf('Ghi lý do') >= 0`)
	b.run(chromedp.SendKeys(`[data-notake-form] [name=reason]`, "khách mua chỗ khác"+kb.Enter))
	b.waitJS("thẻ rời bảng", fmt.Sprintf(`!document.querySelector('[data-notake-form]') && !D.card(%d) && !!D.card(%d)`, t2, t1))
}
