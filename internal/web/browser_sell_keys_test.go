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

// T094: khung In, bảng phím tắt, F-phím, Esc; đơn 3 dòng chỉ bằng bàn phím (spec.md tiêu chí 11.29–11.31,
// SC-006) [BH-01].

// openSpy ghi lại các lần trang mở cửa sổ mới (hộp in) thay vì mở thật.
const openSpy = `window.OPENED = []; window.open = function (u) { window.OPENED.push(String(u)); return null; };`

// 11.29: công tắc "Thanh toán xong tự mở hộp in hóa đơn": mặc định tắt, nhớ theo máy (tải lại trang vẫn
// bật); bật thì thanh toán xong mở trang in hóa đơn; tắt thì không.
func TestTrinhDuyet_BanHang_KhungIn(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(payJS + openSpy)
	b.exec(`document.querySelector('[data-print-menu]').click()`)
	if got := evalJS[string](b, `(function () { var p = document.querySelector('[data-print-pop]'); return (p.hidden ? 'ẩn' : 'hiện') + ' ' + document.querySelector('[data-autoprint]').checked + ' ' + /Số liên: \d/.test(p.textContent) + ' ' + /Khổ giấy: \S/.test(p.textContent); })()`); got != "hiện false true true" {
		t.Errorf("khung In = %q, muốn hiện, công tắc tắt, có số liên và khổ giấy", got)
	}
	b.key(kb.Escape)
	if !b.truthy(`document.querySelector('[data-print-pop]').hidden`) {
		t.Error("Esc không đóng khung In")
	}

	// Tắt: thanh toán không mở hộp in.
	b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, "74000")
	b.key(kb.F9)
	b.complete()
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
	time.Sleep(300 * time.Millisecond)
	if got := evalJS[string](b, `OPENED.join(',')`); got != "" {
		t.Errorf("công tắc tắt mà vẫn mở %q", got)
	}

	// Bật, tải lại trang: vẫn bật; thanh toán nháp mới thì mở trang in đúng hóa đơn.
	b.exec(`document.querySelector('[data-print-menu]').click(); var c = document.querySelector('[data-autoprint]'); c.click()`)
	b.sellOpen() // mở lại /sell
	b.exec(payJS + openSpy)
	if !b.truthy(`document.querySelector('[data-autoprint]').checked`) {
		t.Fatal("tải lại trang: công tắc không còn bật")
	}
	b.key(kb.F2)
	b.waitJS("nháp mới", `S.tabs().split('|').length >= 2 && P.d().querySelectorAll('[data-line]').length === 0`)
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:"), &id)
	b.locked(func() {
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab="draft:` + fmt.Sprint(id) + `"]').click()`)
	b.waitJS("dòng hiện", `P.d().querySelectorAll('[data-line]').length === 1`)
	b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, "100000")
	b.key(kb.F9)
	b.complete()
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0 && S.doc() !== 'draft:`+fmt.Sprint(id)+`'`)
	saleID := strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:")
	b.waitJS("mở trang in", `OPENED.length === 1`)
	if got := evalJS[string](b, `OPENED[0]`); got != "/sales/"+saleID+"/print" {
		t.Errorf("mở %q, muốn /sales/%s/print", got, saleID)
	}
}

// 11.30: bảng phím tắt mở bằng ? (không đang gõ trong ô) hoặc nút ⌨, Esc đóng; gõ ? trong ô tìm thì không
// mở; F8 in tạm tính nháp đang mở; F7 mở khung chọn hóa đơn, Esc đóng.
func TestTrinhDuyet_BanHang_PhimTat(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(payJS + pickJS + openSpy)
	keys := `document.querySelector('[data-keys-box]')`

	b.run(chromedp.SendKeys(`#work [data-find]`, "?"))
	if b.truthy(`!` + keys + `.hidden`) {
		t.Error("gõ ? trong ô tìm mà mở bảng phím tắt")
	}
	b.exec(`document.querySelector('#work [data-find]').value = ''; document.activeElement.blur()`)
	b.key("?")
	b.waitJS("bảng phím tắt", `!`+keys+`.hidden`)
	text := evalJS[string](b, keys+`.textContent.replace(/\s+/g, ' ')`)
	for _, k := range []string{"F2", "F3", "F4", "F6", "F7", "F8", "F9", "Alt+1…9", "Esc", "↑↓", "?"} {
		if !strings.Contains(text, k) {
			t.Errorf("bảng phím tắt thiếu %q: %s", k, text)
		}
	}
	if !strings.Contains(text, "Tới ô Khách") {
		t.Errorf("F4 phải ghi \"Tới ô Khách\" (KH-01): %s", text)
	}
	b.key(kb.Escape)
	b.waitJS("Esc đóng bảng", keys+`.hidden`)
	b.exec(`document.querySelector('[data-keys]').click()`)
	b.waitJS("nút ⌨ mở bảng", `!`+keys+`.hidden`)
	b.key(kb.Escape)

	b.key(kb.F8)
	b.waitJS("F8 in tạm tính", `OPENED.length === 1`)
	if got := evalJS[string](b, `OPENED[0]`); got != fmt.Sprintf("/drafts/%d/print", id) {
		t.Errorf("F8 mở %q", got)
	}
	b.key(kb.F7)
	b.waitJS("F7 mở khung chọn hóa đơn", `!K.box().hidden`)
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung chọn hóa đơn", `K.box().hidden`)
}

// 11.31, SC-006: đơn 3 dòng chỉ bằng bàn phím: F2, gõ tìm, Enter, Tab tới số lượng, gõ số, F3 tìm tiếp…, F9 (con
// trỏ tới ô tiền khách đưa), gõ tiền, Enter. Thêm một hàng bằng ô tìm hiện trên dòng dưới 0,5 giây.
func TestTrinhDuyet_BanHang_ChiBanPhim(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var third string
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT p.code FROM products p
			JOIN price_list_items i ON i.product_id = p.id AND i.product_unit_id IS NULL AND i.price > 0
			JOIN price_lists l ON l.id = i.price_list_id AND l.code = 'retail'
			WHERE p.code NOT IN ('NANO9-394', 'SH-3X6-12') AND p.status = 'active' ORDER BY p.code LIMIT 1`).Scan(&third); err != nil {
			t.Fatal(err)
		}
	})
	b.sellOpen()
	b.exec(payJS)
	b.key(kb.F2)
	b.waitJS("nháp mới, con trỏ ở ô tìm", `S.tabs().split('|').length === 2 && S.focus() === 'find'`)
	add := func(code, qty string, n int) {
		t.Helper()
		b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-find]`, code))
		b.waitJS("có kết quả "+code, `!!P.d().querySelector('[data-hits] [data-hit]')`)
		b.exec(`window.T0 = performance.now(); window.T1 = 0; new MutationObserver(function (m, o) { if (document.querySelectorAll('#work .doc:not([hidden]) [data-line]').length >= ` + fmt.Sprint(n) + `) { window.T1 = performance.now(); o.disconnect(); } }).observe(document.querySelector('#work'), {childList: true, subtree: true})`)
		b.key(kb.Enter)
		b.waitJS(fmt.Sprintf("dòng %d hiện", n), `window.T1 > 0`)
		if ms := evalJS[float64](b, `T1 - T0`); ms > 500 {
			t.Errorf("thêm %s: dòng hiện sau %.0f ms, muốn dưới 500 ms", code, ms)
		}
		b.key(kb.Tab)
		b.waitJS("Tab tới số lượng dòng "+code, `document.activeElement.name === 'qty' && document.activeElement.closest('[data-line]') === [].slice.call(P.d().querySelectorAll('[data-line]')).pop()`)
		b.run(chromedp.KeyEvent(qty))
		b.key(kb.F3)
		b.waitJS("F3 về ô tìm", `S.focus() === 'find'`)
	}
	add("NANO9-394", "3", 1)
	add("SH-3X6-12", "2", 2)
	add(third, "4", 3)
	b.waitJS("máy chủ lưu xong số lượng", `[].map.call(P.d().querySelectorAll('[data-line] input[name=qty]'), function (i) { return i.defaultValue; }).join(',') === '3,2,4'`) // mảnh từ máy chủ: đã lưu
	due := evalJS[string](b, `P.d().dataset.due`)
	// 003 câu chuyện 3 (thay 11.32): F9 mở khung xem trước; khách lẻ chưa trả thì không Hoàn thành; Esc về ô tiền.
	b.key(kb.F9)
	b.waitJS("F9: khung xem trước, không Hoàn thành", `!!document.querySelector('[data-preview]') && !document.querySelector('[data-preview] [data-complete]')`)
	b.key(kb.Escape)
	b.waitJS("Esc: con trỏ ở ô tiền khách đưa", `!document.querySelector('[data-preview]') && document.activeElement.name === 'cash'`)
	b.run(chromedp.KeyEvent(due + kb.Enter))
	b.complete()
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:"), &id)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, id)
		if err != nil || len(o.Lines) != 3 || o.Debt != 0 || fmt.Sprint(o.AmountDue) != due {
			t.Fatalf("hóa đơn: %+v (%v); muốn 3 dòng, cần trả %s, hết nợ", o, err, due)
		}
		var q []string
		for _, l := range o.Lines {
			q = append(q, l.Qty.RatString())
		}
		if strings.Join(q, ",") != "3,2,4" {
			t.Errorf("số lượng = %v, muốn 3,2,4", q)
		}
	})
}

// 003 tiêu chí 3.9 (thay 11.32), 3.6, 3.5: F9 khi ô tiền trống, con trỏ ở chỗ khác, vẫn mở khung xem trước;
// khách lẻ trả 0 thì khung không có Hoàn thành, F9 lần nữa không bán nợ; Esc đóng khung, con trỏ về ô tiền
// đang hiện (tab Chuyển khoản: ô chuyển khoản). Anh Dũng duyệt đổi test 24/12/2026.
func TestTrinhDuyet_BanHang_F9OTrong(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(payJS)
	b.exec(`P.d().querySelector('[data-paytab=transfer]').click()`)
	b.run(chromedp.Focus(`#work .doc:not([hidden]) [data-find]`))
	b.key(kb.F9)
	b.waitJS("F9: khung xem trước", `!!document.querySelector('[data-preview]')`)
	if got := evalJS[string](b, `document.querySelector('[data-preview]').textContent`); !strings.Contains(got, sales.MsgRetailDebt) ||
		b.truthy(`!!document.querySelector('[data-preview] [data-complete]')`) {
		t.Errorf("khung xem trước khách lẻ trả 0: phải báo %q, không có Hoàn thành: %q", sales.MsgRetailDebt, got)
	}
	b.key(kb.F9)
	time.Sleep(400 * time.Millisecond)
	if got := evalJS[string](b, `S.doc()`); !strings.HasPrefix(got, "draft:") {
		t.Fatalf("khách lẻ trả 0 mà F9 lần 2 đã bán nợ: %s", got)
	}
	b.key(kb.Escape)
	b.waitJS("Esc: đóng khung, con trỏ ở ô chuyển khoản", `!document.querySelector('[data-preview]') && document.activeElement.name === 'transfer'`)
}

// 11.33, FR-011, FR-013: ô ghi chú dòng không cho gõ quá 250 ký tự, ô ghi chú đơn quá 500; ghi chú đơn rời ô
// là lưu vào nháp.
func TestTrinhDuyet_BanHang_GhiChu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(payJS)
	b.exec(`P.d().querySelector('[data-line] [data-note]').click()`)
	b.waitJS("ô ghi chú dòng", `!!P.d().querySelector('[data-note-in]')`)
	b.run(chromedp.SendKeys(`#work [data-note-in]`, strings.Repeat("ạ", 260)))
	if n := evalJS[int](b, `[...P.d().querySelector('[data-note-in]').value].length`); n != 250 {
		t.Errorf("ghi chú dòng gõ được %d ký tự, muốn tối đa 250", n)
	}
	note := `#work .doc:not([hidden]) input[name=note]`
	b.run(chromedp.SendKeys(note, strings.Repeat("b", 510)))
	if n := evalJS[int](b, `P.d().querySelector('input[name=note]').value.length`); n != 500 {
		t.Errorf("ghi chú đơn gõ được %d ký tự, muốn tối đa 500", n)
	}
	b.typeIn(note, "giao chiều, gọi trước")
	b.key(kb.Tab)
	time.Sleep(800 * time.Millisecond)
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil || d.Note != "giao chiều, gọi trước" {
			t.Errorf("ghi chú đơn đã lưu = %q (%v)", d.Note, err)
		}
	})
}
