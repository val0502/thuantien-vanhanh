package web

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T019: bảng Chờ giao của đơn đặt trong trình duyệt (specs/005-don-dat câu chuyện 2–6, bản vẽ 12) [BH-06, GH-02,
// GH-03].

const bboardJS = `
window.P = {
  card: function (id) { return document.querySelector('[data-part="' + id + '"]'); },
  col: function (id) { var c = P.card(id); return c ? c.closest('section[data-col]').dataset.col : ''; },
  run: function (id) { var c = P.card(id); var f = c && c.closest('[data-run]'); return f ? f.dataset.run : ''; },
  text: function (id) { var c = P.card(id); return c ? c.textContent.replace(/\s+/g, ' ').trim() : ''; },
  sheet: function () { return document.querySelector('[data-part-detail]'); },
  still: function () { var s = document.querySelector('.sheet'); return !!s && s.getAnimations().length === 0; }, // khung trượt xong: bấm được
  rsheet: function () { return document.querySelector('[data-run-detail]'); },
  crew: function () { return document.querySelector('[data-run-detail] [data-crew-form]'); },
  pick: function (name, v) { var e = P.crew().elements[name]; e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); },
  q: function (v) { var i = P.sheet().querySelector('[data-q-form] input[type=number]'); i.value = v; },
  cards: function (col) { return [].map.call(document.querySelectorAll('section[data-col="' + col + '"] [data-part]'), function (c) { return c.dataset.part; }); },
  drag: function (part, sel) {
    var card = P.card(part), to = document.querySelector(sel), dt = new DataTransfer();
    card.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
    setTimeout(function () {
      P.dragCls = to.className;
      to.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt }));
      to.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt }));
      card.dispatchEvent(new DragEvent('dragend', { bubbles: true, dataTransfer: dt }));
    }, 30);
  }
};`

// browserBooking lập đơn đặt qty mét NANO9-394 (37.000 một mét) Xe nhà (pickup: hẹn lấy) cho khách lẻ, trả trước
// cash; trả đơn đặt.
func browserBooking(t *testing.T, b *browser, qty string, pickup bool, cash int64) *booking.Booking {
	t.Helper()
	var out *booking.Booking
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		d, err := sales.NewDraft(ctx, b.s.DB, u, time.Now())
		if err == nil {
			_, err = sales.AddDraftLine(ctx, b.s.DB, u, time.Now(), d.ID, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal(qty)})
		}
		in := sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077"}
		if pickup {
			in = sales.ShippingInput{Method: "later"}
		}
		if err == nil {
			err = sales.SetDraftCustomer(ctx, b.s.DB, u, time.Now(), d.ID, bookingCust(t, b))
		}
		if err == nil {
			err = sales.SetDraftShipping(ctx, b.s.DB, u, time.Now(), d.ID, in)
		}
		if err == nil {
			out, err = booking.Book(ctx, b.s.DB, u, time.Now(), d.ID, booking.BookInput{Cash: cash})
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	return out
}

var bookingCustN int

// bookingCust lập một khách mới (khách lẻ phải trả đủ lúc đặt, nên đơn đặt trả sau cần khách); gọi trong b.locked.
func bookingCust(t *testing.T, b *browser) int64 {
	t.Helper()
	bookingCustN++
	c, err := customers.Create(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), customers.Input{Name: fmt.Sprintf("Khách đặt %d", bookingCustN), Phone: fmt.Sprintf("0920 000 %03d", bookingCustN)})
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// partsOf đọc các phần của đơn đặt id (theo thứ tự tạo).
func partsOf(t *testing.T, b *browser, id int64) []booking.Part {
	t.Helper()
	var ps []booking.Part
	b.locked(func() {
		var err error
		if ps, err = booking.Parts(context.Background(), b.s.DB, id); err != nil {
			t.Fatal(err)
		}
	})
	return ps
}

func partIn(t *testing.T, b *browser, id int64, col string) booking.Part {
	t.Helper()
	for _, p := range partsOf(t, b, id) {
		if p.Col == col {
			return p
		}
	}
	t.Fatalf("đơn đặt %d không có phần ở %s", id, col)
	return booking.Part{}
}

func qtyOf(p booking.Part) string {
	for _, q := range p.Qty {
		return q.RatString()
	}
	return ""
}

// Câu chuyện 2–3 trọn vẹn: tách món sang Soạn hàng, Soạn xong, tích chọn hai thẻ, Xếp lên xe mới, Xe đi thiếu người
// (con trỏ ở ô Xe), chọn xe, tài xế (lưu ngay), Xe đi: hai thẻ sang Đang giao.
func TestTrinhDuyet_DonDat_TachXepXeDi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var car, tai int64
	b.locked(func() { car, tai, _ = setupFleet(t, b.s) })
	a := browserBooking(t, b, "10", false, 0)
	c := browserBooking(t, b, "2", false, 0)
	pa, pc := partsOf(t, b, a.ID)[0], partsOf(t, b, c.ID)[0]
	b.open("/deliveries")
	b.exec(bboardJS)
	if got := evalJS[string](b, fmt.Sprintf(`P.col(%d) + '|' + P.col(%d)`, pa.ID, pc.ID)); got != "order|order" {
		t.Fatalf("cột ban đầu: %q", got)
	}
	// Khung thẻ: chọn 4 mét, Đưa món đã chọn sang Soạn hàng: thẻ mới 4 mét ở Soạn hàng, khung mở thẻ mới.
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] .who`, pa.ID)))
	b.waitJS("khung thẻ trượt ra", fmt.Sprintf(`!!P.sheet() && P.sheet().dataset.partDetail === '%d' && getComputedStyle(P.sheet()).animationName === 'sheet-in'`, pa.ID))
	b.waitJS("khung trượt xong", `P.still()`)
	b.exec(`P.q('4')`)
	b.run(chromedp.Click(`[data-part-detail] [data-sub="move"]`))
	b.waitJS("tách sang Soạn hàng", `P.cards('prep').length === 1 && !!P.sheet() && P.sheet().dataset.col === 'prep' && P.still()`)
	prep := partIn(t, b, a.ID, booking.ColPrep)
	if qtyOf(prep) != "4" || qtyOf(partIn(t, b, a.ID, booking.ColOrder)) != "6" {
		t.Errorf("tách: Soạn hàng %s, Đơn đặt %s", qtyOf(prep), qtyOf(partIn(t, b, a.ID, booking.ColOrder)))
	}
	b.run(chromedp.Click(`[data-part-detail] [data-sheet-foot] [data-close]`)) // nút Xong
	b.waitJS("Xong đóng khung", `!P.sheet()`)
	// Thẻ đơn kia: Soạn cả đơn; hai thẻ Soạn xong.
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] [data-act="move"]`, pc.ID)))
	b.waitJS("Soạn cả đơn", fmt.Sprintf(`P.col(%d) === 'prep'`, pc.ID))
	for _, id := range []int64{prep.ID, pc.ID} {
		b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] [data-act="ready"]`, id)))
		b.waitJS("Soạn xong", fmt.Sprintf(`P.text(%d).indexOf('✓ soạn xong') >= 0`, id))
	}
	// Tích chọn hai thẻ: thanh Xếp lên xe mới; bấm: khung chuyến màu 1 chứa hai thẻ, khung chuyến mở.
	for _, id := range []int64{prep.ID, pc.ID} {
		b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] [data-pick]`, id)))
	}
	b.waitJS("thanh xếp xe", `!document.querySelector('[data-selbar]').hidden && document.querySelector('[data-selbar]').textContent.indexOf('Đã chọn 2 thẻ') >= 0`)
	b.run(chromedp.Click(`[data-selbar] [data-sel-new]`))
	b.waitJS("khung chuyến", fmt.Sprintf(`!!P.rsheet() && P.run(%d) !== '' && P.run(%d) === P.run(%d) && document.querySelector('[data-run]').classList.contains('trip-1') && P.still()`, prep.ID, prep.ID, pc.ID))
	if !evalJS[bool](b, `document.querySelector('[data-selbar]').hidden`) {
		t.Error("xếp xong mà thanh chọn còn")
	}
	// Xe đi thiếu người: khối Người đi giao báo, con trỏ ở ô Xe.
	b.run(chromedp.Click(`[data-run-detail] [data-sheet-foot] [data-run-act="go"]`))
	b.waitJS("thiếu người", `!!P.crew() && !!document.querySelector('[data-run-detail] [data-crew-error]') && document.activeElement.name === 'vehicle'`)
	b.exec(fmt.Sprintf(`P.pick('vehicle', '%d')`, car))
	b.waitJS("lưu xe", fmt.Sprintf(`!!P.crew() && P.crew().elements.vehicle.value === '%d' && !!document.querySelector('[data-run-detail] [data-saved]')`, car))
	b.exec(fmt.Sprintf(`P.pick('driver', '%d')`, tai))
	b.waitJS("lưu tài xế", fmt.Sprintf(`!!P.crew() && P.crew().elements.driver.value === '%d' && document.querySelector('[data-run] .th').textContent.indexOf('Tài') >= 0`, tai))
	b.run(chromedp.Click(`[data-run-detail] [data-sheet-foot] [data-run-act="go"]`))
	b.waitJS("Xe đi: hai thẻ Đang giao", fmt.Sprintf(`P.col(%d) === 'road' && P.col(%d) === 'road'`, prep.ID, pc.ID))
	b.locked(func() {
		var n int
		b.s.DB.QueryRow(context.Background(), `SELECT count(*) FROM sale_orders WHERE booking_id IN ($1, $2)`, a.ID, c.ID).Scan(&n)
		if n != 2 {
			t.Errorf("Xe đi: %d hóa đơn phần, muốn 2", n)
		}
	})
}

// roadBooking: đơn đặt qty mét, cả đơn trên một chuyến Đang giao (qua lõi booking); trả đơn đặt, phần.
func roadBooking(t *testing.T, b *browser, qty string) (*booking.Booking, booking.Part) {
	t.Helper()
	bk := browserBooking(t, b, qty, false, 0)
	b.locked(func() {
		ctx, u, now := context.Background(), chuUser(t, b.s), time.Now()
		car, tai, _ := setupFleet(t, b.s)
		ps, _ := booking.Parts(ctx, b.s.DB, bk.ID)
		p, err := booking.Move(ctx, b.s.DB, u, now, ps[0].ID, ps[0].Version, booking.ColPrep, nil)
		if err == nil {
			err = booking.Ready(ctx, b.s.DB, u, now, p.ID, p.Version)
		}
		var r *booking.Run
		if err == nil {
			p, _ = booking.GetPart(ctx, b.s.DB, p.ID)
			r, err = booking.NewRun(ctx, b.s.DB, u, now, []booking.PartRef{{ID: p.ID, Version: p.Version}})
		}
		if err == nil {
			err = booking.SetCrew(ctx, b.s.DB, u, now, r.ID, r.Version, delivery.AssignInput{Method: "own", VehicleID: &car, DriverID: &tai})
		}
		if err == nil {
			r, _ = booking.GetRun(ctx, b.s.DB, r.ID)
			err = booking.Go(ctx, b.s.DB, u, now, r.ID, r.Version)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	return bk, partIn(t, b, bk.ID, booking.ColRoad)
}

// Câu chuyện 4: khung thẻ Đang giao nhập số giao được, "Chỉ giao số đã nhập": phần giao được sang Xong hôm nay, phần
// thiếu về Đơn đặt; liên ký trên thẻ.
func TestTrinhDuyet_DonDat_GiaoThieu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	bk, road := roadBooking(t, b, "10")
	b.open("/deliveries")
	b.exec(bboardJS)
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] .who`, road.ID)))
	b.waitJS("khung thẻ Đang giao", `!!P.sheet() && P.sheet().textContent.indexOf('Giao được') >= 0 && P.still()`)
	b.exec(`P.q('3')`)
	b.run(chromedp.Click(`[data-part-detail] [data-sub="short"]`))
	b.waitJS("giao thiếu", `P.cards('done').length === 1 && P.cards('order').length === 1`)
	done, back := partIn(t, b, bk.ID, booking.ColDone), partIn(t, b, bk.ID, booking.ColOrder)
	if qtyOf(done) != "3" || qtyOf(back) != "7" {
		t.Errorf("giao thiếu: xong %s, về Đơn đặt %s", qtyOf(done), qtyOf(back))
	}
	if got := evalJS[string](b, fmt.Sprintf(`P.text(%d)`, done.ID)); !hasAll(got, "chưa nhận liên ký", "phần") {
		t.Errorf("thẻ xong: %q", got)
	}
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!P.sheet()`)
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] [data-act="sign"]`, done.ID)))
	b.waitJS("liên ký", fmt.Sprintf(`P.text(%d).indexOf('đã nhận liên ký') >= 0`, done.ID))
}

// Câu chuyện 5: phiếu thu, bớt hàng chưa giao ngay trong khung thẻ.
func TestTrinhDuyet_DonDat_TienDoiTra(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	bk := browserBooking(t, b, "10", false, 0) // 370.000
	p := partsOf(t, b, bk.ID)[0]
	b.open("/deliveries")
	b.exec(bboardJS)
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] .who`, p.ID)))
	b.waitJS("khung thẻ", `!!P.sheet() && P.sheet().textContent.indexOf('Cả đơn 370.000') >= 0 && P.still()`)
	b.run(chromedp.SetValue(`[data-part-detail] [data-sec="money"] [name=amount]`, "100.000"),
		chromedp.Click(`[data-part-detail] [data-sec="money"] button[type=submit]`))
	b.waitJS("phiếu thu", `!!P.sheet() && P.sheet().textContent.indexOf('Đã lập phiếu thu') >= 0 && P.sheet().textContent.indexOf('đã trả 100.000') >= 0`)
	// Bớt hàng chưa giao: mở khối, bớt 2 mét, lý do; tổng đơn giảm.
	b.exec(`document.querySelector('[data-part-detail] [data-sec="return"] [data-toggle="reduce"]').click()`)
	b.waitJS("khối bớt hàng", `!document.querySelector('[data-box="reduce"]').hidden`)
	b.run(chromedp.SetValue(`[data-box="reduce"] input[type=number]`, "2"),
		chromedp.SetValue(`[data-box="reduce"] [name=reason]`, "khách đổi ý"),
		chromedp.Click(`[data-box="reduce"] button[type=submit]`))
	b.waitJS("bớt hàng", `!!P.sheet() && P.sheet().textContent.indexOf('Cả đơn 296.000') >= 0`)
	if got := qtyOf(partsOf(t, b, bk.ID)[0]); got != "8" {
		t.Errorf("sau bớt: %s", got)
	}
	// Bớt không lý do: báo trong khung, khối còn mở.
	b.exec(`document.querySelector('[data-part-detail] [data-sec="return"] [data-toggle="reduce"]').click()`)
	b.run(chromedp.SetValue(`[data-box="reduce"] input[type=number]`, "1"), chromedp.Click(`[data-box="reduce"] button[type=submit]`))
	b.waitJS("báo thiếu lý do", `!!P.sheet() && P.sheet().textContent.indexOf('Bớt hàng phải ghi lý do') >= 0 && !document.querySelector('[data-box="reduce"]').hidden`)
}

// Câu chuyện 3 tiêu chí 2, 12: kéo thẻ vào khung chuyến là thêm, kéo ra là Rút khỏi xe; kéo Đơn đặt sang Soạn hàng;
// thẻ hẹn lấy kéo vào khung chuyến thì báo.
func TestTrinhDuyet_DonDat_KeoThaChuyen(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a := browserBooking(t, b, "2", false, 0)
	c := browserBooking(t, b, "3", false, 0)
	k := browserBooking(t, b, "1", true, 0)
	b.locked(func() {
		ctx, u, now := context.Background(), chuUser(t, b.s), time.Now()
		pa, _ := booking.Parts(ctx, b.s.DB, a.ID)
		x, err := booking.Move(ctx, b.s.DB, u, now, pa[0].ID, pa[0].Version, booking.ColPrep, nil)
		if err == nil {
			_, err = booking.NewRun(ctx, b.s.DB, u, now, []booking.PartRef{{ID: x.ID, Version: x.Version}})
		}
		pk, _ := booking.Parts(ctx, b.s.DB, k.ID)
		if err == nil {
			_, err = booking.Move(ctx, b.s.DB, u, now, pk[0].ID, pk[0].Version, booking.ColPrep, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	pc, pk := partsOf(t, b, c.ID)[0], partIn(t, b, k.ID, booking.ColPrep)
	b.open("/deliveries")
	b.exec(bboardJS)
	b.exec(fmt.Sprintf(`P.drag(%d, 'section[data-col="prep"]')`, pc.ID))
	b.waitJS("kéo Đơn đặt sang Soạn hàng", fmt.Sprintf(`P.col(%d) === 'prep'`, pc.ID))
	if cls := evalJS[string](b, `P.dragCls || ''`); !hasAll(cls, "drop-ok") {
		t.Errorf("cột thả được khi kéo: %q", cls)
	}
	b.exec(fmt.Sprintf(`P.drag(%d, '[data-run]')`, pc.ID))
	b.waitJS("kéo vào khung chuyến", fmt.Sprintf(`P.run(%d) !== ''`, pc.ID))
	b.exec(fmt.Sprintf(`P.drag(%d, 'section[data-col="prep"] > h2')`, pc.ID))
	b.waitJS("kéo ra: rút khỏi xe", fmt.Sprintf(`P.col(%d) === 'prep' && P.run(%d) === ''`, pc.ID, pc.ID))
	b.exec(fmt.Sprintf(`P.drag(%d, '[data-run]')`, pk.ID))
	b.waitJS("hẹn lấy: báo", `!!document.querySelector('.deliv-toast') && document.querySelector('.deliv-toast').textContent.indexOf('không lên xe') >= 0`)
	if evalJS[string](b, fmt.Sprintf(`P.run(%d)`, pk.ID)) != "" {
		t.Error("thẻ hẹn lấy lên xe")
	}
}

// Câu chuyện 6: mỗi cột một thanh cuộn; cuộn một cột không cuộn cột khác, trang không cuộn.
func TestTrinhDuyet_DonDat_CotCuonRieng(t *testing.T) {
	b := newBrowser(t, 1366, 800, true, false)
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		for i := 0; i < 14; i++ {
			d, err := sales.NewDraft(ctx, b.s.DB, u, time.Now())
			if err == nil {
				_, err = sales.AddDraftLine(ctx, b.s.DB, u, time.Now(), d.ID, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")})
			}
			if err == nil {
				err = sales.SetDraftCustomer(ctx, b.s.DB, u, time.Now(), d.ID, bookingCust(t, b))
			}
			if err == nil {
				err = sales.SetDraftShipping(ctx, b.s.DB, u, time.Now(), d.ID, sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 077"})
			}
			if err == nil {
				_, err = booking.Book(ctx, b.s.DB, u, time.Now(), d.ID, booking.BookInput{})
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	})
	b.open("/deliveries")
	b.exec(bboardJS)
	ok := evalJS[bool](b, `(function () {
  var o = document.querySelector('section[data-col="order"]'), p = document.querySelector('section[data-col="prep"]');
  return getComputedStyle(o).overflowY === 'auto' && o.scrollHeight > o.clientHeight && document.documentElement.scrollHeight <= window.innerHeight + 2;
})()`)
	if !ok {
		t.Fatal("cột Đơn đặt không có thanh cuộn riêng, hay trang dài hơn màn hình")
	}
	b.exec(`document.querySelector('section[data-col="order"]').scrollTop = 300`)
	if got := evalJS[string](b, `document.querySelector('section[data-col="order"]').scrollTop + '|' + document.querySelector('section[data-col="prep"]').scrollTop + '|' + window.scrollY`); got == "0|0|0" || got[len(got)-4:] != "|0|0" {
		t.Errorf("cuộn cột Đơn đặt: %q, muốn chỉ cột đó cuộn", got)
	}
	// Bảng làm mới (máy khác đổi) giữ chỗ cuộn của cột.
	var p booking.Part
	b.locked(func() {
		var id int64
		b.s.DB.QueryRow(context.Background(), `SELECT id FROM bookings ORDER BY id LIMIT 1`).Scan(&id)
		ps, _ := booking.Parts(context.Background(), b.s.DB, id)
		p = ps[0]
		if _, err := booking.Move(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), p.ID, p.Version, booking.ColPrep, nil); err != nil {
			t.Fatal(err)
		}
	})
	b.waitJS("bảng làm mới", fmt.Sprintf(`P.col(%d) === 'prep'`, p.ID))
	if top := evalJS[float64](b, `document.querySelector('section[data-col="order"]').scrollTop`); top < 100 {
		t.Errorf("bảng làm mới mà cột cuộn về đầu: %v", top)
	}
}

// FR-320: làm không cần chuột: Tab tới thẻ, Enter mở khung; Enter trong khung bấm nút chính; Esc đóng; nút Xong.
func TestTrinhDuyet_DonDat_BanPhim(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	bk := browserBooking(t, b, "2", false, 0)
	p := partsOf(t, b, bk.ID)[0]
	b.open("/deliveries")
	b.exec(bboardJS)
	b.exec(fmt.Sprintf(`P.card(%d).focus()`, p.ID))
	b.key(kb.Enter)
	b.waitJS("Enter mở khung thẻ", fmt.Sprintf(`!!P.sheet() && P.sheet().dataset.partDetail === '%d'`, p.ID))
	b.exec(`document.activeElement.blur()`)
	b.key(kb.Enter) // nút chính: Soạn cả đơn
	b.waitJS("Enter: Soạn cả đơn", fmt.Sprintf(`P.col(%d) === 'prep' && !!P.sheet() && P.sheet().dataset.col === 'prep'`, p.ID))
	b.exec(`document.activeElement.blur()`)
	b.key(kb.Enter) // Soạn xong
	b.waitJS("Enter: Soạn xong", fmt.Sprintf(`P.text(%d).indexOf('✓ soạn xong') >= 0`, p.ID))
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!P.sheet()`)
	b.exec(fmt.Sprintf(`P.card(%d).focus()`, p.ID))
	b.key(kb.Enter)
	b.waitJS("mở lại", `!!P.sheet() && P.still()`)
	b.run(chromedp.Click(`[data-part-detail] [data-sheet-foot] [data-close]`))
	b.waitJS("Xong đóng", `!P.sheet()`)
}

// T022 (so bản vẽ 12): khung thẻ, khung chuyến: bảng hàng rộng hết khối (không ăn kiểu lưới .ln của màn bán hàng);
// tên, nhãn bước ở đầu khung một dòng; nút đáy khung một hàng; "Xe đi" chưa đủ điều kiện thì mờ.
func TestTrinhDuyet_DonDat_BoCucKhung(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	a := browserBooking(t, b, "10", false, 0)
	pa := partsOf(t, b, a.ID)[0]
	b.open("/deliveries")
	b.exec(bboardJS)
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] .who`, pa.ID)))
	b.waitJS("khung thẻ", `!!P.sheet() && P.still()`)
	oneLine := `(function (sel) { var e = document.querySelector(sel); var lh = parseFloat(getComputedStyle(e).lineHeight) || 24; return e.getBoundingClientRect().height < lh * 1.6; })`
	if !evalJS[bool](b, `(function () { var t = document.querySelector('[data-part-detail] table.ln'), s = t.closest('.s'); return getComputedStyle(t).display === 'table' && t.offsetWidth >= s.clientWidth - 30; })()`) {
		t.Error("bảng hàng khung thẻ không rộng hết khối")
	}
	if !evalJS[bool](b, oneLine+`('[data-part-detail] .sh-head .badge')`) {
		t.Error("nhãn bước khung thẻ xuống dòng")
	}
	foot := `(function (sel) { var bs = document.querySelectorAll(sel + ' [data-sheet-foot] > .btn, ' + sel + ' [data-sheet-foot] > .more > summary'); var top = bs[0].getBoundingClientRect().top; for (var i = 1; i < bs.length; i++) if (Math.abs(bs[i].getBoundingClientRect().top - top) > 6) return false; return bs.length >= 3; })`
	if !evalJS[bool](b, foot+`('[data-part-detail]')`) {
		t.Error("nút đáy khung thẻ không cùng một hàng")
	}
	// Khung chuyến chưa soạn xong: tên chuyến một dòng, Xe đi mờ.
	b.run(chromedp.Click(`[data-part-detail] [data-sheet-foot] [data-act="move"]`))
	b.waitJS("soạn cả đơn", fmt.Sprintf(`P.col(%d) === 'prep'`, pa.ID))
	b.waitJS("khung thẻ vẽ lại", `!!P.sheet() && P.still()`)
	b.run(chromedp.Click(`[data-part-detail] [data-sheet-foot] [data-close]`))
	b.waitJS("đóng khung thẻ", `!P.sheet()`)
	b.exec(fmt.Sprintf(`document.querySelector('[data-part="%d"] [data-pick]').click()`, pa.ID))
	b.waitJS("thanh xếp xe", `!document.querySelector('[data-selbar]').hidden`)
	b.run(chromedp.Click(`[data-selbar] [data-sel-new]`))
	b.waitJS("khung chuyến", `!!P.rsheet() && P.still()`)
	if !evalJS[bool](b, oneLine+`('[data-run-detail] .sh-head h2')`) || !evalJS[bool](b, oneLine+`('[data-run-detail] .sh-head .badge')`) {
		t.Error("tên chuyến hoặc nhãn bước xuống dòng")
	}
	if !evalJS[bool](b, `(function () { var x = document.querySelector('[data-run-detail] [data-run-act="go"]'); return x.disabled && parseFloat(getComputedStyle(x).opacity) < 0.7; })()`) {
		t.Error("Xe đi chưa soạn xong mà không mờ")
	}
	if !evalJS[bool](b, `(function () { var x = document.querySelector('[data-run] [data-run-go]'); return x.disabled && parseFloat(getComputedStyle(x).opacity) < 0.7; })()`) {
		t.Error("Xe đi trên khung chuyến ở bảng không mờ")
	}
}
