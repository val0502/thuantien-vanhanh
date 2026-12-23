package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/textnorm"
	"thuantien/internal/units"
)

// Trang Đơn hàng trên trình duyệt (tiêu chí 9.3–9.11, bản vẽ 7; T102). Hôm nay: thứ Ba 22/12/2026 10:00.

const ordJS = `;window.O = {
  form: function () { return document.querySelector('form.orders'); },
  rows: function () { return [].map.call(document.querySelectorAll('#order-rows tr[data-href]'), function (r) { return r.dataset.code || 'nháp'; }).join(' '); },
  sum: function () { var s = document.querySelector('#order-rows [data-sum]'); return s ? s.textContent.replace(/\s+/g, ' ').trim() : ''; },
  idle: function () { return !document.querySelector('.htmx-request'); },
  chips: function () { return [].map.call(document.querySelectorAll('[data-chips] .chip'), function (c) { return c.textContent.replace('×', '').replace(/\s+/g, ' ').trim(); }).join('|'); },
  hint: function () { var h = document.querySelector('[data-hint]'); return h ? h.textContent.trim() : ''; },
  pill: function (name, value) { return document.querySelector('.filters input[name=' + name + '][value=' + value + ']').closest('label'); },
  visible: function (el) { return !!el && el.getClientRects().length > 0 && getComputedStyle(el).visibility !== 'hidden'; }
};`

type ordFx struct {
	b                     *browser
	old, debt, paid, canc *sales.Order
	draftID               int64
	word                  string // một chữ trong tên hàng SH-3X6-12 (gõ không dấu, viết hoa)
}

func newOrdFx(t *testing.T) *ordFx {
	b := newBrowser(t, 1366, 900, true, false)
	f := &ordFx{b: b}
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, vnZone)
	b.locked(func() {
		b.s.Now = func() time.Time { return now }
		ctx, chu := context.Background(), chuUser(t, b.s)
		sh := productID(t, b.s, "SH-3X6-12")
		p, err := catalog.GetProductByCode(ctx, b.s.DB, "SH-3X6-12")
		if err != nil {
			t.Fatal(err)
		}
		ws := textnorm.Words(p.Name)
		f.word = strings.ToUpper(ws[len(ws)-1])
		mk := func(at time.Time, price, cash int64, note string) *sales.Order {
			o, err := sales.Create(ctx, b.s.DB, chu, at, sales.OrderInput{Note: note, Cash: cash,
				Lines: []sales.LineInput{{ProductID: sh, Qty: units.MustDecimal("1"), Price: &price}}})
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		f.old = mk(time.Date(2026, 11, 28, 9, 0, 0, 0, vnZone), 300000, 300000, "")
		f.debt = mk(time.Date(2026, 12, 15, 9, 0, 0, 0, vnZone), 500000, 100000, "Giao trước 9 giờ")
		f.paid = mk(time.Date(2026, 12, 21, 9, 0, 0, 0, vnZone), 200000, 200000, "")
		c := mk(time.Date(2026, 12, 22, 8, 0, 0, 0, vnZone), 100000, 0, "")
		if f.canc, err = sales.Cancel(ctx, b.s.DB, chu, now, c.ID, sales.CancelInput{Reason: "khách đổi ý"}); err != nil {
			t.Fatal(err)
		}
		d, err := sales.NewDraft(ctx, b.s.DB, chu, now.Add(-15*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		f.draftID = d.ID
	})
	b.open("/sales")
	b.exec(ordJS)
	return f
}

func (f *ordFx) codes(os ...*sales.Order) string {
	var s []string
	for _, o := range os {
		s = append(s, o.Code)
	}
	return strings.Join(s, " ")
}

// wait chờ bảng nạp xong và đúng các mã want.
func (f *ordFx) wait(what, want string) {
	f.b.t.Helper()
	// Quay lại tải lại cả trang: gắn lại O nếu mất.
	f.b.waitJS(what, fmt.Sprintf(`(function () { if (!window.O) { %s } return O.idle() && O.rows() === %q; })()`, ordJS, want))
}

// 9.3, 9.5, 9.8, 9.9: mặc định; bấm nút lọc là lọc ngay (không tải lại trang), địa chỉ giữ lựa chọn, Quay
// lại về đúng chỗ; dòng tổng; Bỏ lọc.
func TestTrinhDuyet_DonHang_Loc(t *testing.T) {
	f := newOrdFx(t)
	b := f.b
	f.wait("mặc định: hóa đơn chưa hủy tháng này", f.codes(f.paid, f.debt))
	if got := evalJS[string](b, `O.sum()`); !strings.Contains(got, "2 đơn") || !strings.Contains(got, "700.000") || !strings.Contains(got, "400.000") {
		t.Errorf("dòng tổng: %q (2 đơn, cần trả 700.000, còn nợ 400.000)", got)
	}
	if !b.truthy(`document.querySelector('.filters select[name=kind]').value === 'sale' && O.pill('status', 'completed').querySelector('input').checked`) {
		t.Error("mặc định: Loại Hóa đơn, Trạng thái Hoàn thành")
	}
	b.exec(`window.__noReload = 1`)
	b.run(chromedp.Click(chromedp.CSS(`.filters input[name=pay][value=debt]`)))
	f.wait("tick Còn nợ", f.codes(f.debt))
	if !b.truthy(`window.__noReload === 1 && location.search.indexOf('pay=debt') >= 0`) {
		t.Errorf("lọc phải tại chỗ, địa chỉ giữ lựa chọn: %s", evalJS[string](b, `location.search`))
	}
	b.run(chromedp.Click(chromedp.CSS(`.filters input[name=status][value=completed]`)))
	b.run(chromedp.Click(chromedp.CSS(`.filters input[name=pay][value=debt]`)))
	f.wait("bỏ tick Hoàn thành, bỏ Còn nợ: không lọc trạng thái, có đơn hủy", f.codes(f.canc, f.paid, f.debt))
	// Hai bước cùng ra dòng đơn nợ: chờ thanh lọc đúng bước (hỏi lại máy chủ), rồi mới xem bảng.
	checked := `[].map.call(document.querySelectorAll('.filters input[type=checkbox]:checked'), function (i) { return i.value; }).join(' ')`
	b.run(chromedp.NavigateBack())
	b.waitJS("Quay lại lần 1: Còn nợ, đã bỏ Hoàn thành", checked+` === 'debt' && location.search.indexOf('status=') < 0`)
	f.wait("Quay lại lần 1: bảng", f.codes(f.debt))
	b.run(chromedp.NavigateBack())
	b.waitJS("Quay lại lần 2: Còn nợ, Hoàn thành", checked+` === 'debt completed'`)
	f.wait("Quay lại lần 2: bảng", f.codes(f.debt))
	b.exec(`window.__noReload = 1`)
	b.run(chromedp.SetValue(`.filters select[name=kind]`, "draft"))
	b.exec(`document.querySelector('.filters select[name=kind]').dispatchEvent(new Event('change', {bubbles: true}))`)
	f.wait("Loại Nháp: thanh toán có chọn thì không còn nháp", "")
	if !b.truthy(`document.querySelector('#order-rows').textContent.indexOf('Không có đơn khớp') >= 0`) {
		t.Error("không có đơn: phải ghi Không có đơn khớp (9.11)")
	}
	b.run(chromedp.Click(chromedp.CSS(`.filters input[name=pay][value=debt]`)))
	f.wait("Nháp, bỏ Còn nợ", "nháp")
	b.run(chromedp.Click(chromedp.CSS(`.filters [data-clear-all]`)))
	f.wait("Bỏ lọc về mặc định", f.codes(f.paid, f.debt))
	if !b.truthy(`document.querySelector('.filters select[name=kind]').value === 'sale' && O.pill('status', 'completed').querySelector('input').checked && !O.pill('pay', 'debt').querySelector('input').checked`) {
		t.Error("Bỏ lọc: thanh lọc về mặc định")
	}
}

// 9.4, 9.6, 9.7: ô mã đơn bỏ qua Thời gian (dòng gợi ý); mã sai dạng báo; khung ☰: Enter tìm, nhãn ×, nút ☰
// đổi màu, Esc đóng; tô vàng phần khớp.
func TestTrinhDuyet_DonHang_Tim(t *testing.T) {
	f := newOrdFx(t)
	b := f.b
	f.wait("mặc định", f.codes(f.paid, f.debt))
	b.run(chromedp.SendKeys(`input[name=code]`, "bh"+strings.TrimLeft(f.old.Code[2:], "0")))
	f.wait("mã đơn tháng trước", f.codes(f.old))
	if got := evalJS[string](b, `O.hint()`); got != "Đang tìm theo mã đơn: bỏ qua Thời gian, Loại, Trạng thái" {
		t.Errorf("gợi ý mã đơn: %q", got)
	}
	b.exec(`var c = document.querySelector('input[name=code]'); c.value = 'abc'; c.dispatchEvent(new Event('input', {bubbles: true}))`)
	b.waitJS("mã sai dạng", `O.idle() && O.hint() === 'Mã đơn chỉ nhận số, có thể kèm bh/tr ở đầu'`)
	b.exec(`var c = document.querySelector('input[name=code]'); c.value = ''; c.dispatchEvent(new Event('input', {bubbles: true}))`)
	f.wait("xóa mã", f.codes(f.paid, f.debt))
	if evalJS[string](b, `O.hint()`) != "" {
		t.Error("xóa mã: hết dòng gợi ý")
	}

	b.run(chromedp.Click(chromedp.CSS(`[data-adv-toggle]`)))
	b.waitJS("khung ☰ mở", `O.visible(document.querySelector('[data-adv]')) && document.activeElement === document.querySelector('[data-adv] input[name=item]')`)
	b.run(chromedp.SendKeys(`[data-adv] input[name=note]`, "giao truoc"))
	if !b.truthy(`O.rows() === ` + fmt.Sprintf("%q", f.codes(f.paid, f.debt))) {
		t.Error("gõ trong khung ☰ chưa tìm (chỉ Enter, Tìm)")
	}
	b.key(kb.Enter)
	f.wait("Enter tìm theo ghi chú", f.codes(f.debt))
	if !b.truthy(`!O.visible(document.querySelector('[data-adv]')) && O.chips() === 'Ghi chú: giao truoc' && document.querySelector('[data-adv-toggle]').classList.contains('has')`) {
		t.Errorf("sau khi tìm: khung đóng, nhãn %q, nút ☰ đổi màu", evalJS[string](b, `O.chips()`))
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-adv-toggle]`)))
	b.run(chromedp.SendKeys(`[data-adv] input[name=item]`, f.word))
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung", `!O.visible(document.querySelector('[data-adv]'))`)
	b.run(chromedp.Click(chromedp.CSS(`[data-adv-toggle]`)))
	b.run(chromedp.Click(chromedp.CSS(`[data-adv-go]`)))
	f.wait("Tìm: ghi chú và hàng (AND)", f.codes(f.debt))
	if got := evalJS[string](b, `O.chips()`); got != "Hàng: "+f.word+"|Ghi chú: giao truoc" {
		t.Errorf("hai nhãn: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-chips] [data-chip-x=note]`)))
	f.wait("× bỏ ghi chú, còn hàng", f.codes(f.paid, f.debt))
	if !b.truthy(fmt.Sprintf(`O.chips() === 'Hàng: %s' && document.querySelector('[data-adv] input[name=note]').value === '' && document.querySelector('[data-adv] input[name=item]').value === '%s'`, f.word, f.word)) {
		t.Errorf("× bỏ đúng ô ghi chú: %q", evalJS[string](b, `O.chips()`))
	}
	if got := evalJS[string](b, `[].map.call(document.querySelectorAll('#order-rows tr[data-href] mark'), function (m) { return m.textContent; }).join('|')`); got == "" || !strings.EqualFold(textnorm.Fold(strings.Split(got, "|")[0]), strings.ToLower(f.word)) {
		t.Errorf("phần khớp ô Hàng phải tô (mark), đúng chữ %s: %q", f.word, got)
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-chips] [data-chip-x=item]`)))
	b.waitJS("bỏ hết nhãn", `O.idle() && O.chips() === '' && !document.querySelector('[data-adv-toggle]').classList.contains('has')`)
}

// 9.8: Thời gian hai dòng: khung mốc nổi ra ngoài thanh lọc (không bị cắt), chọn mốc thì ô đổi chữ; Tùy chỉnh:
// Hủy không đổi gì, Áp dụng thì lọc, ô ghi khoảng.
func TestTrinhDuyet_DonHang_ThoiGian(t *testing.T) {
	f := newOrdFx(t)
	b := f.b
	f.wait("mặc định", f.codes(f.paid, f.debt))
	if got := evalJS[string](b, `document.querySelector('[data-time-box]').textContent.trim()`); !strings.HasPrefix(got, "Tháng này") {
		t.Errorf("ô mốc: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-time-box]`)))
	b.waitJS("mở khung mốc", `O.visible(document.querySelector('[data-time-pop]'))`)
	// Không bị cắt: điểm gần mép phải của khung (ngoài thanh lọc) vẫn là khung.
	if !b.truthy(`(function () { var p = document.querySelector('[data-time-pop]').getBoundingClientRect(), f = document.querySelector('.filters').getBoundingClientRect(); var el = document.elementFromPoint(p.right - 6, p.top + 12); return p.right > f.right && el && el.closest('[data-time-pop]'); })()`) {
		t.Errorf("khung mốc bị cắt hoặc không tràn ra ngoài thanh lọc: %s", evalJS[string](b, `JSON.stringify(document.querySelector('[data-time-pop]').getBoundingClientRect())`))
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-time-pop] [data-t=lmonth]`)))
	f.wait("Tháng trước", f.codes(f.old))
	if !b.truthy(`!O.visible(document.querySelector('[data-time-pop]')) && document.querySelector('[data-time-box]').textContent.trim().indexOf('Tháng trước') === 0 && location.search.indexOf('time=lmonth') >= 0`) {
		t.Error("chọn mốc: khung đóng, ô ghi Tháng trước, địa chỉ có time=lmonth")
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-range-box]`)))
	b.waitJS("mở khung khoảng ngày", `O.visible(document.querySelector('[data-range-pop]'))`)
	b.exec(`var p = document.querySelector('[data-range-pop]'); p.querySelector('input[name=from]').value = '2026-12-14'; p.querySelector('input[name=to]').value = '2026-12-21';`)
	b.run(chromedp.Click(chromedp.CSS(`[data-range-pop] [data-range-cancel]`)))
	time.Sleep(400 * time.Millisecond)
	f.wait("Hủy: vẫn Tháng trước", f.codes(f.old))
	b.run(chromedp.Click(chromedp.CSS(`[data-range-box]`)))
	b.exec(`var p = document.querySelector('[data-range-pop]'); p.querySelector('input[name=from]').value = '2026-12-14'; p.querySelector('input[name=to]').value = '2026-12-21';`)
	b.run(chromedp.Click(chromedp.CSS(`[data-range-pop] [data-range-ok]`)))
	f.wait("Áp dụng 14–21/12", f.codes(f.paid, f.debt))
	if got := evalJS[string](b, `document.querySelector('[data-range-box]').textContent.trim()`); !strings.HasPrefix(got, "14/12/2026 – 21/12/2026") {
		t.Errorf("ô khoảng ngày: %q", got)
	}
	if !b.truthy(`document.querySelector('input[name=tmode][value=range]').checked`) {
		t.Error("Áp dụng: chấm tròn dưới được chọn")
	}
	b.run(chromedp.Click(chromedp.CSS(`input[name=tmode][value=preset]`)))
	f.wait("chấm tròn trên: về mốc Tháng trước", f.codes(f.old))
}

// 9.10 (sửa 22/12/2026): dòng hóa đơn mở khung chi tiết ngay trên trang Đơn hàng; dòng nháp mở nháp ở màn
// hình bán hàng. /sales/debts vẫn mở được.
func TestTrinhDuyet_DonHang_MoDong(t *testing.T) {
	f := newOrdFx(t)
	b := f.b
	f.wait("mặc định", f.codes(f.paid, f.debt))
	b.run(chromedp.Click(chromedp.CSS(fmt.Sprintf(`#order-rows tr[data-code=%q] td:nth-child(2)`, f.debt.Code))))
	b.waitJS("mở khung chi tiết đơn", fmt.Sprintf(`location.pathname === '/sales' && new URLSearchParams(location.search).get('xem') === 'sale-%d' && !!document.querySelector('[data-detail-box]:not([hidden]) [data-detail="sale-%d"]')`, f.debt.ID, f.debt.ID))
	b.open("/sales?kind=draft&time=today")
	b.exec(ordJS)
	f.wait("nháp", "nháp")
	b.run(chromedp.Click(chromedp.CSS(`#order-rows tr[data-href] td:nth-child(2)`)))
	b.waitJS("tới màn hình bán hàng, địa chỉ gọn", `location.pathname === '/sell' && location.search === ''`)
	b.exec(sellJS)
	b.waitJS("mở đúng nháp", fmt.Sprintf(`document.querySelector('#sell').dataset.ready === '1' && S.doc() === 'draft:%d'`, f.draftID))
	b.exec(`fetch('/sales/debts').then(function (r) { window.__debts = r.status; })`)
	b.waitJS("/sales/debts vẫn mở được", `window.__debts === 200`)
}

// Review T104: dòng nháp đã bị xóa (bán xong, hết hạn) sau khi trang Đơn hàng nạp: màn hình bán hàng báo, mở
// nháp mới, không đứng trống.
func TestTrinhDuyet_DonHang_NhapKhongCon(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.open("/sell?mo=draft-999999")
	b.exec(sellJS)
	b.waitJS("màn hình bán hàng sẵn sàng, có nháp mới", `document.querySelector('#sell').dataset.ready === '1' && /^draft:\d+$/.test(S.doc()) && S.doc() !== 'draft:999999' && location.search === ''`)
	if b.truthy(`JSON.stringify(localStorage).indexOf('999999') >= 0`) {
		t.Error("nháp không còn không được nằm lại trong danh sách tab")
	}
}

// Review T104: lọc bị báo lỗi (thiếu đến ngày) thì không ghi địa chỉ lỗi vào lịch sử.
func TestTrinhDuyet_DonHang_LoiKhongGhiLichSu(t *testing.T) {
	f := newOrdFx(t)
	b := f.b
	f.wait("mặc định", f.codes(f.paid, f.debt))
	n := evalJS[int](b, `history.length`)
	b.exec(`var c = document.querySelector('input[name=code]'); c.value = 'abc'; c.dispatchEvent(new Event('input', {bubbles: true}))`)
	b.waitJS("mã sai dạng", `O.idle() && O.hint().indexOf('Mã đơn chỉ nhận số') === 0`)
	if got := evalJS[int](b, `history.length`); got != n || evalJS[string](b, `location.search`) != "" {
		t.Errorf("lọc lỗi đã ghi lịch sử: %d → %d, địa chỉ %s", n, got, evalJS[string](b, `location.search`))
	}
}
