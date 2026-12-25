package web

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// T038: phần thêm 2 của specs/004-giao-hang trong trình duyệt: cột phải màn bán hàng (bản vẽ 10), khung chi
// tiết chuyến (bản vẽ 11), kéo thả thẻ (quyết định 33) [GH-02].

// Câu chuyện 7: ô Giao hàng đủ địa chỉ, số thì thu gọn; F10 mở; chọn xe, tài xế, phụ lúc bán là lưu vào nháp.
func TestTrinhDuyet_BanHang_CotPhaiNguoiDiGiao(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var car, tai, hau int64
	b.locked(func() { car, tai, hau = setupFleet(t, b.s) })
	id := sellDraftWithLine(t, b)
	b.locked(func() {
		if err := sales.SetDraftShipping(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077"}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.exec(shipJS)
	b.waitJS("ô giao thu gọn", `!!G.f() && G.f().classList.contains('folded') && G.shown('[data-ship-sum]') && !G.shown('[data-ship-fields]')`)
	if got := evalJS[string](b, `G.f().querySelector('[data-ship-sum]').textContent.replace(/\s+/g, ' ').trim()`); !hasAll(got, "Ấp 3, gần cầu sắt", "0900 000 077") {
		t.Errorf("tóm tắt: %q", got)
	}
	// Ô ghi chú đơn dưới Khách cần trả là ô chữ: canh trái (anh Dũng thử 25/12/2026).
	if al := evalJS[string](b, `getComputedStyle(document.querySelector('#work .doc:not([hidden]) [data-blk=money] input[name=note]')).textAlign`); al != "left" && al != "start" {
		t.Errorf("ô ghi chú đơn canh %q, muốn trái", al)
	}
	b.key(kb.F10)
	b.waitJS("F10 mở ô, con trỏ ở cách giao", `G.shown('[data-ship-crew]') && G.shown('[data-ship-own]') && document.activeElement.name === 'method'`)
	pick := func(name, v string) {
		b.exec(fmt.Sprintf(`(function () { var e = G.f().elements[%q]; e.value = %q; e.dispatchEvent(new Event('change', { bubbles: true })); })()`, name, v))
	}
	pick("vehicle_id", fmt.Sprint(car))
	b.waitJS("lưu xe", fmt.Sprintf(`G.v('vehicle_id') === '%d' && G.shown('[data-ship-crew]')`, car))
	pick("driver_id", fmt.Sprint(tai))
	b.waitJS("lưu tài xế, ô còn mở", fmt.Sprintf(`G.v('driver_id') === '%d' && G.shown('[data-ship-crew]')`, tai))
	b.exec(fmt.Sprintf(`G.f().querySelector('[name=helpers][value="%d"]').closest('label').click()`, hau))
	b.waitJS("lưu phụ", fmt.Sprintf(`!!G.f().querySelector('[name=helpers][value="%d"]:checked')`, hau))
	deadline := time.Now().Add(10 * time.Second)
	for {
		s := shipDraft(t, b, id)
		if s.VehicleID != nil && *s.VehicleID == car && s.DriverID != nil && *s.DriverID == tai && len(s.Helpers) == 1 && s.Helpers[0] == hau {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nháp chưa có người đi giao: %+v", s)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Câu chuyện 8: khung chi tiết trượt ra; chọn người thấy "✓ Đã lưu"; nút ở đáy khung; Enter bấm nút bước.
func TestTrinhDuyet_GiaoHang_ChiTiet(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var car, tai int64
	b.locked(func() { car, tai, _ = setupFleet(t, b.s) })
	trip := delivSale(t, b, 0, 37000)
	b.open("/deliveries")
	b.exec(delivJS)
	b.run(chromedp.Click(fmt.Sprintf(`[data-trip="%d"] .who`, trip)))
	b.waitJS("khung trượt ra", `!!D.detail() && getComputedStyle(D.detail()).animationName === 'sheet-in' && !!D.detail().querySelector('[data-stepbar] .cur')`)
	b.exec(fmt.Sprintf(`D.pick('vehicle', '%d')`, car))
	b.waitJS("✓ Đã lưu", `!!document.querySelector('[data-trip-detail] [data-saved].show')`)
	b.waitJS("chữ Đã lưu tắt sau 1,5 giây", `!!document.querySelector('[data-saved]') && !document.querySelector('[data-saved].show')`)
	if !evalJS[bool](b, `D.detail().classList.contains('still')`) {
		t.Error("vẽ lại sau khi lưu mà khung trượt lại")
	}
	b.exec(fmt.Sprintf(`D.pick('driver', '%d')`, tai))
	b.waitJS("lưu tài xế", fmt.Sprintf(`D.dlg().elements.driver.value === '%d' && !!document.querySelector('[data-saved]')`, tai))
	// Đáy khung: Đã soạn (Enter), rồi Xe đi; khung còn mở, thanh bước theo bước mới.
	b.exec(`document.activeElement.blur()`)
	b.key(kb.Enter)
	b.waitJS("Enter: Đã soạn", fmt.Sprintf(`D.col(%d) === 'prepared' && !!D.detail() && D.detail().dataset.step === 'prepared'`, trip))
	b.run(chromedp.Click(`[data-trip-detail] [data-sheet-foot] [data-next="on_road"]`))
	b.waitJS("Xe đi, khung còn mở", fmt.Sprintf(`D.col(%d) === 'on_road' && D.detail().dataset.step === 'on_road' && D.detail().querySelector('[data-stepbar] .cur').textContent === 'Đang giao'`, trip))
	b.run(chromedp.Click(`[data-trip-detail] [data-sheet-foot] [data-undo]`))
	b.waitJS("Lùi ở đáy", fmt.Sprintf(`D.col(%d) === 'prepared' && D.detail().dataset.step === 'prepared'`, trip))
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!D.detail()`)
}

// dragJS kéo thẻ trip thả vào cột col bằng sự kiện kéo thả của trang (chuột).
func dragJS(trip int64, col string) string {
	return fmt.Sprintf(`(function () {
  var card = document.querySelector('[data-trip="%d"]'), to = document.querySelector('[data-col="%s"]');
  var dt = new DataTransfer();
  card.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
  setTimeout(function () {
    window.D.dragCls = to.className;
    to.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt }));
    to.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt }));
    card.dispatchEvent(new DragEvent('dragend', { bubbles: true, dataTransfer: dt }));
  }, 30);
})()`, trip, col)
}

// Quyết định 33: kéo sang cột kế; kéo thiếu người thì thẻ về chỗ cũ, mở khung chi tiết báo ở khối người.
func TestTrinhDuyet_GiaoHang_KeoTha(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	trip := delivSale(t, b, 0, 37000)
	b.open("/deliveries")
	b.exec(delivJS)
	b.exec(dragJS(trip, "prepared"))
	b.waitJS("kéo sang Đã soạn", fmt.Sprintf(`D.col(%d) === 'prepared'`, trip))
	if c := evalJS[string](b, `D.dragCls || ''`); !hasAll(c, "drop-ok") {
		t.Errorf("cột thả được khi đang kéo: %q, muốn có drop-ok", c)
	}
	b.exec(dragJS(trip, "delivered"))
	b.waitJS("thiếu người: khung chi tiết báo", `!!D.detail() && !!document.querySelector('[data-crew-error]')`)
	if c := evalJS[string](b, fmt.Sprintf(`D.col(%d)`, trip)); c != "prepared" {
		t.Errorf("kéo không được mà thẻ rời chỗ: %q", c)
	}
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!D.detail()`)
	// Kéo lùi một cột: được (như nút ↶ Lùi).
	b.exec(dragJS(trip, "waiting"))
	b.waitJS("kéo lùi một cột", fmt.Sprintf(`D.col(%d) === 'waiting'`, trip))
	b.locked(func() {
		tr, err := delivery.Get(context.Background(), b.s.DB, trip)
		if err != nil || tr.Step != "waiting" {
			t.Errorf("bước sau khi kéo lùi: %+v %v", tr, err)
		}
	})
}

// Review phần thêm 2: khối Người đi giao lưu chồng nhau. Lần lưu đầu về chậm 1,5 giây, các lần sau 0,3 giây; chọn
// xe rồi tài xế liền, bấm Xe đi khi chưa lưu xong: Xe đi chạy sau khi lưu (không báo thiếu người), kết quả lưu cũ
// về sau không vẽ đè khung; máy chủ có cả xe, tài xế.
func TestTrinhDuyet_GiaoHang_LuuNguoiChongNhau(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var car, tai int64
	b.locked(func() { car, tai, _ = setupFleet(t, b.s) })
	trip := delivSale(t, b, 0, 37000)
	b.locked(func() {
		if err := delivery.Step(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), trip, "waiting", "prepared"); err != nil {
			t.Fatal(err)
		}
	})
	b.open("/deliveries")
	b.exec(delivJS)
	b.run(chromedp.Click(fmt.Sprintf(`[data-trip="%d"] .who`, trip)))
	b.waitJS("khung trượt xong", `!!D.dlg() && D.detail().getAnimations().length === 0`)
	b.exec(`D.fetch = window.fetch; D.n = 0; window.fetch = function (u, o) { var p = D.fetch.call(window, u, o); if (String(u).indexOf('/assign') < 0) return p; var ms = D.n++ ? 300 : 1500; return p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, ms); }); }); }`)
	b.exec(fmt.Sprintf(`D.pick('vehicle', '%d'); D.pick('driver', '%d')`, car, tai))
	b.run(chromedp.Click(`[data-trip-detail] [data-sheet-foot] [data-next="on_road"]`))
	b.waitJS("Xe đi sau khi lưu", fmt.Sprintf(`D.col(%d) === 'on_road' && !!D.detail() && D.detail().dataset.step === 'on_road'`, trip))
	time.Sleep(2 * time.Second) // quá giờ kết quả lưu đầu về
	if got := evalJS[string](b, `D.detail() ? D.detail().dataset.step : ''`); got != "on_road" {
		t.Errorf("kết quả lưu cũ vẽ đè khung: bước %q, muốn on_road", got)
	}
	b.locked(func() {
		tr, err := delivery.Get(context.Background(), b.s.DB, trip)
		if err != nil || tr.VehicleID == nil || *tr.VehicleID != car || tr.DriverID == nil || *tr.DriverID != tai {
			t.Errorf("máy chủ: %+v %v", tr, err)
		}
	})
	if got := evalJS[bool](b, `!document.querySelector('[data-crew-error]')`); !got {
		t.Error("khung báo thiếu người dù đã chọn đủ")
	}
}
