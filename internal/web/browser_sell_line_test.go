package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T090 phần dòng hàng: dòng (11.16), −/+ và gõ số lượng (11.17), đổi đơn vị (11.18), khung giá (11.19),
// ghi chú (11.25). Mỗi thao tác kiểm cả màn hình và máy chủ.

const lineJS = `
window.L = {
  row: function () { return document.querySelector('#work [data-line]'); },
  q: function (sel) { return L.row().querySelector(sel); },
  pop: function () { return document.querySelector('[data-price-pop]'); },
  pv: function (name) { return L.pop().querySelector('[name=' + name + ']'); }
};`

// line đọc dòng đầu của nháp trên máy chủ.
func (b *browser) line(id int64) sales.DraftLine {
	b.t.Helper()
	var l sales.DraftLine
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil || len(d.Lines) == 0 {
			b.t.Fatalf("nháp %d: %+v %v", id, d, err)
		}
		l = d.Lines[0]
	})
	return l
}

// clear xóa chữ trong ô mà không phát sự kiện (chromedp.SetValue phát input, change: trang tưởng người dùng
// sửa xong và gửi lên).
func (b *browser) clear(sel string) {
	b.t.Helper()
	b.exec(`document.querySelector('` + sel + `').value = ''`)
}

func qtyStr(r interface{ RatString() string }) string { return r.RatString() }

func TestTrinhDuyet_BanHang_DongHang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b) // 2 mét NANO9-394, giá lẻ 37.000
	b.exec(lineJS + findJS)
	var attrs, tamSentence string
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT COALESCE((SELECT string_agg(pa.value, '|' ORDER BY pa.position, pa.attribute_id)
			FROM product_attributes pa WHERE pa.product_id = p.id), '') FROM products p WHERE p.code = 'NANO9-394'`).Scan(&attrs); err != nil {
			t.Error(err)
		}
	})

	// 11.16: số thứ tự, tên, mã, mỗi thuộc tính một nhãn, hàng nút, đơn vị có câu quy đổi, −/+, giá, tiền.
	if got := evalJS[string](b, `L.q('.ln-n').textContent.trim()`); got != "1" {
		t.Errorf("số thứ tự %q", got)
	}
	if got := evalJS[string](b, `[].map.call(L.row().querySelectorAll('.attr'), function (a) { return a.textContent.trim(); }).join('|')`); got != attrs {
		t.Errorf("nhãn thuộc tính %q, muốn %q", got, attrs)
	}
	if got := evalJS[string](b, `L.q('.ln-acts').textContent.replace(/\s+/g, ' ').trim()`); got != "📐 Quy cách · ⓘ Chi tiết · ✎ Ghi chú" {
		t.Errorf("hàng nút %q", got)
	}
	tamSentence = evalJS[string](b, `(function () { var o = [].filter.call(L.q('select[name=unit]').options, function (o) { return o.textContent === 'tấm'; })[0]; return o ? o.title : 'KHÔNG CÓ'; })()`)
	if !strings.Contains(tamSentence, "3") || !strings.Contains(tamSentence, "mét") {
		t.Errorf("rê chuột đơn vị tấm: %q, muốn câu quy đổi (1 tấm = 3 mét)", tamSentence)
	}
	if got := evalJS[string](b, `L.q('.ln-price .pbtn').textContent.trim() + ' ' + L.q('.ln-amt').textContent.trim()`); got != "37.000 74.000" {
		t.Errorf("giá, thành tiền %q", got)
	}

	// 11.17: − từ 2 về 1; − ở 1 không xuống 0, báo; gõ tay 1,5 rồi − thành 0,5; + thành 1,5.
	minus, plus := `L.q('[data-minus]').click()`, `L.q('[data-plus]').click()`
	b.exec(minus)
	b.waitJS("− về 1", `L.q('input[name=qty]').value === '1' && document.querySelector('#work .doc').dataset.due === '37000'`)
	b.exec(minus)
	b.waitJS("báo thùng rác", `S.toast().indexOf('thùng rác') >= 0`)
	if q := qtyStr(b.line(id).Qty); q != "1" {
		t.Errorf("− ở 1: máy chủ %s, muốn 1", q)
	}
	b.clear(`#work [data-line] input[name=qty]`)
	b.run(chromedp.SendKeys(`#work [data-line] input[name=qty]`, "1,5"+kb.Tab))
	b.waitJS("gõ 1,5", `document.querySelector('#work .doc').dataset.due === '55500'`)
	b.exec(minus)
	b.waitJS("1,5 − thành 0,5", `L.q('input[name=qty]').value === '0,5' && document.querySelector('#work .doc').dataset.due === '18500'`)
	if q := qtyStr(b.line(id).Qty); q != "1/2" {
		t.Errorf("máy chủ %s, muốn 0,5", q)
	}
	b.exec(plus)
	b.waitJS("+ thành 1,5", `L.q('input[name=qty]').value === '1,5' && document.querySelector('#work .doc').dataset.due === '55500'`)
	b.clear(`#work [data-line] input[name=qty]`)
	b.run(chromedp.SendKeys(`#work [data-line] input[name=qty]`, "1,2345"+kb.Tab))
	b.waitJS("báo quá 3 chữ số lẻ", `document.querySelector('#work .doc-msg.error') && document.querySelector('#work .doc-msg.error').textContent.indexOf('3 chữ số lẻ') >= 0`)
	if q := qtyStr(b.line(id).Qty); q != "3/2" {
		t.Errorf("số lượng sai vẫn lưu: %s", q)
	}

	// 11.19: khung giá. Sửa giá bán thấp hơn: ô giảm tự điền (VND); Enter đóng, lưu đúng giá gõ.
	b.exec(`L.q('[data-price]').click()`)
	b.waitJS("khung giá mở", `L.pop() && !L.pop().hidden`)
	if !b.truthy(`(function () { var p = L.pop().getBoundingClientRect(), x = L.q('[data-price]').getBoundingClientRect(); return p.top >= x.bottom - 1 && p.top - x.bottom < 12; })()`) {
		t.Error("khung giá không nằm ngay dưới ô giá bán")
	}
	if got := evalJS[string](b, `L.pop().querySelector('[data-list-text]').textContent.trim() + '|' + L.pv('sale').value + '|' + L.pv('disc').value`); got != "37.000|37.000|" {
		t.Errorf("khung giá lúc mở %q, muốn \"37.000|37.000|\"", got)
	}
	b.run(chromedp.SetValue(`[data-price-pop] [name=sale]`, ""), chromedp.SendKeys(`[data-price-pop] [name=sale]`, "35000"))
	if got := evalJS[string](b, `L.pv('disc').value`); got != "2.000" {
		t.Errorf("giá bán 35000: ô giảm %q, muốn 2.000", got)
	}
	b.key(kb.Enter)
	b.waitJS("lưu giá 35.000", `!L.pop() && L.q('.ln-price .pbtn').textContent.trim() === '35.000'`)
	if l := b.line(id); l.UnitPrice != 35000 {
		t.Errorf("máy chủ giá bán %d, muốn 35000", l.UnitPrice)
	}
	if got := evalJS[string](b, `L.q('.ln-price small').textContent.trim()`); got != "giảm 2.000 · lẻ 37.000" {
		t.Errorf("chữ dưới ô giá %q", got)
	}

	// Đổi sang %: ô giảm thành phần trăm hai chữ số lẻ; gõ giảm 10% thì giá bán tính lại; bấm ra ngoài lưu.
	b.exec(`L.q('[data-price]').click()`)
	b.waitJS("khung giá mở lần hai", `L.pop()`)
	b.exec(`L.pop().querySelector('[data-mode="pct"]').click()`)
	if got := evalJS[string](b, `L.pv('disc').value`); got != "5,41" {
		t.Errorf("đổi sang %%: ô giảm %q, muốn 5,41", got)
	}
	b.run(chromedp.SetValue(`[data-price-pop] [name=disc]`, ""), chromedp.SendKeys(`[data-price-pop] [name=disc]`, "10"))
	if got := evalJS[string](b, `L.pv('sale').value`); got != "33.300" {
		t.Errorf("giảm 10%%: giá bán %q, muốn 33.300", got)
	}
	b.exec(`document.querySelector('#work .doc-right').dispatchEvent(new MouseEvent('mousedown', {bubbles: true}))`)
	b.waitJS("lưu giảm 10%", `!L.pop() && L.q('.ln-price .pbtn').textContent.trim() === '33.300'`)
	if l := b.line(id); l.DiscPct == nil || l.DiscPct.RatString() != "10" || l.UnitPrice != 33300 {
		t.Errorf("máy chủ: giảm %% %v, giá %d; muốn 10%%, 33300", l.DiscPct, l.UnitPrice)
	}
	if got := evalJS[string](b, `L.q('.ln-price small').textContent.trim()`); got != "giảm 10% · lẻ 37.000" {
		t.Errorf("chữ dưới ô giá %q", got)
	}

	// Cao hơn giá lẻ: ô giảm trống; Esc đóng, lưu.
	b.exec(`L.q('[data-price]').click()`)
	b.waitJS("khung giá mở lần ba", `L.pop()`)
	b.run(chromedp.SetValue(`[data-price-pop] [name=sale]`, ""), chromedp.SendKeys(`[data-price-pop] [name=sale]`, "40000"))
	if got := evalJS[string](b, `L.pv('disc').value`); got != "" {
		t.Errorf("giá cao hơn lẻ: ô giảm %q, muốn trống", got)
	}
	b.key(kb.Escape)
	b.waitJS("lưu giá 40.000", `!L.pop() && L.q('.ln-price .pbtn').textContent.trim() === '40.000'`)
	if got := evalJS[string](b, `L.q('.ln-price small').textContent.trim()`); got != "cao hơn lẻ 37.000" {
		t.Errorf("chữ dưới ô giá %q", got)
	}
	if l := b.line(id); l.Price == nil || *l.Price != 40000 || l.Disc != nil || l.DiscPct != nil {
		t.Errorf("máy chủ: %+v, muốn giá bán 40000, không giảm", l)
	}

	// Mở rồi đóng không sửa gì: không gửi.
	b.exec(`S.posts = 0; S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') S.posts++; return S.fetch.call(window, u, o); }`)
	b.exec(`L.q('[data-price]').click()`)
	b.waitJS("khung giá mở lần bốn", `L.pop()`)
	b.key(kb.Enter)
	b.waitJS("đóng", `!L.pop()`)
	if n := evalJS[int](b, `S.posts`); n != 0 {
		t.Errorf("mở đóng khung giá không sửa: %d lần gửi", n)
	}
	b.exec(`window.fetch = S.fetch`)

	// 11.18: đổi đơn vị sang tấm: giá theo đơn vị mới, bỏ giá đã sửa.
	b.run(chromedp.SetValue(`#work [data-line] select[name=unit]`, evalJS[string](b, `[].filter.call(L.q('select[name=unit]').options, function (o) { return o.textContent === 'tấm'; })[0].value`)))
	// chromedp.SetValue tự phát sự kiện change như khi chọn bằng chuột.
	b.waitJS("đổi sang tấm", `L.q('select[name=unit]').selectedOptions[0].textContent === 'tấm' && L.q('.ln-price .pbtn').textContent.trim() !== '40.000'`)
	if l := b.line(id); l.UnitID == 0 || l.Price != nil || l.Disc != nil || l.DiscPct != nil || l.ListPrice == nil || l.UnitPrice != *l.ListPrice {
		t.Errorf("đổi đơn vị: máy chủ %+v, muốn đơn vị tấm, giá lẻ tấm, không giảm", l)
	}

	// 11.25: ghi chú: ✎ hiện ô dưới tên, gõ Enter lưu; ghi chú hiện chữ nghiêng; xóa trống thì mở lại không còn ô.
	b.exec(`L.q('[data-note]').click()`)
	b.waitJS("ô ghi chú", `document.activeElement && document.activeElement.matches('#work [data-line] [data-note-in]')`)
	b.run(chromedp.SendKeys(`#work [data-line] [data-note-in]`, "cắt đôi"+kb.Enter))
	b.waitJS("ghi chú lưu", `L.q('.ln-note') && L.q('.ln-note').textContent.trim() === 'cắt đôi'`)
	if l := b.line(id); l.Note != "cắt đôi" {
		t.Errorf("máy chủ ghi chú %q", l.Note)
	}
	b.exec(`L.q('[data-note]').click()`)
	b.waitJS("ô ghi chú lần hai", `L.q('[data-note-in]') && L.q('[data-note-in]').value === 'cắt đôi'`)
	b.run(chromedp.SetValue(`#work [data-line] [data-note-in]`, ""), chromedp.SendKeys(`#work [data-line] [data-note-in]`, kb.Enter))
	b.waitJS("ghi chú trống", `!L.q('.ln-note') && !L.q('[data-note-in]')`)
	if l := b.line(id); l.Note != "" {
		t.Errorf("máy chủ ghi chú %q, muốn trống", l.Note)
	}
}

// 11.18: dòng có quy cách mét đổi sang đơn vị khác kiểu thì bỏ quy cách, giữ số lượng, báo.
// 11.19: hàng chưa có giá lẻ: khung giá ghi "chưa có giá lẻ", ô giảm khóa; gõ giá bán được.
func TestTrinhDuyet_BanHang_DongHangBien(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(lineJS)
	l := b.line(id)
	b.locked(func() {
		if err := sales.SetDraftPieces(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, l.ID,
			[]units.Piece{{Kind: units.PieceLen, Length: units.MustDecimal("3.3"), Count: units.MustDecimal("8")}}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng theo quy cách", `L.q('.qty-qc') && L.q('.qty-qc').textContent.indexOf('26,4') >= 0`)
	tam := evalJS[string](b, `[].filter.call(L.q('select[name=unit]').options, function (o) { return o.textContent === 'tấm'; })[0].value`)
	b.run(chromedp.SetValue(`#work [data-line] select[name=unit]`, tam))
	// chromedp.SetValue tự phát sự kiện change như khi chọn bằng chuột.
	b.waitJS("báo bỏ quy cách", `document.querySelector('#work .doc-msg.notice') && document.querySelector('#work .doc-msg.notice').textContent.indexOf('bỏ quy cách') >= 0`)
	if got := b.line(id); len(got.Pieces) != 0 || got.Qty.RatString() != "132/5" {
		t.Errorf("đổi sang tấm: %d đoạn, số lượng %s; muốn không đoạn, giữ 26,4", len(got.Pieces), got.Qty.RatString())
	}

	// Hàng chưa có giá lẻ.
	var pid int64
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT p.id FROM products p WHERE p.status = 'active' AND p.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM price_list_items i JOIN price_lists pl ON pl.id = i.price_list_id
				WHERE pl.code = 'retail' AND i.product_id = p.id AND i.product_unit_id IS NULL AND i.price IS NOT NULL)
			ORDER BY p.code LIMIT 1`).Scan(&pid); err != nil {
			t.Fatalf("dữ liệu mẫu: không có hàng chưa giá lẻ: %v", err)
		}
		if err := b.s.DB.QueryRow(context.Background(), `DELETE FROM sale_draft_lines WHERE draft_id = $1 RETURNING 1`, id).Scan(new(int)); err != nil {
			t.Error(err)
		}
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: pid, Qty: units.MustDecimal("1")}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng chưa giá lẻ", fmt.Sprintf(`L.row() && L.row().dataset.product === '%d'`, pid))
	b.exec(`L.q('[data-price]').click()`)
	b.waitJS("khung giá", `L.pop()`)
	if !b.truthy(`L.pop().textContent.indexOf('chưa có giá lẻ') >= 0 && L.pv('disc').disabled && document.activeElement === L.pv('sale')`) {
		t.Error("hàng chưa giá lẻ: khung giá phải ghi \"chưa có giá lẻ\", khóa ô giảm, con trỏ ở ô giá bán")
	}
	b.run(chromedp.SendKeys(`[data-price-pop] [name=sale]`, "12000"+kb.Enter))
	b.waitJS("lưu giá tay", `!L.pop() && L.q('.ln-price .pbtn').textContent.trim() === '12.000'`)
	if got := b.line(id); got.Price == nil || *got.Price != 12000 {
		t.Errorf("máy chủ giá bán %v, muốn 12000", got.Price)
	}
}

const qcJS = `
window.Q = {
  box: function () { return document.querySelector('[data-qc-box]'); },
  rows: function () { return [].slice.call(Q.box().querySelectorAll('[data-qc-row]')); },
  vals: function () { return Q.rows().map(function (r) { return [].map.call(r.querySelectorAll('input'), function (i) { return i.value; }).join('x'); }).join(' '); },
  sum: function () { return Q.box().querySelector('[data-qc-sum]').textContent.replace(/\s+/g, ' ').trim(); }
};`

// 11.20, 11.21: khung quy cách của dòng bán theo mét: gõ nhanh (đoạn sai giữ lại, báo), bảng đoạn, ✕,
// "+ Thêm đoạn", dòng tổng, Xong / Hủy / Esc / Bỏ quy cách; dòng theo QC khóa số lượng, bấm mở lại.
func TestTrinhDuyet_BanHang_QuyCach(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b) // 2 mét
	b.exec(lineJS + qcJS)
	quick := `[data-qc-box] [data-qc-quick]`

	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("khung quy cách", `Q.box() && document.activeElement === Q.box().querySelector('[data-qc-quick]')`)
	if got := evalJS[string](b, `[].map.call(Q.box().querySelectorAll('thead th'), function (h) { return h.textContent.trim(); }).join('|')`); got != "|Dài m|Số tấm|= mét" {
		t.Errorf("cột khung quy cách mét %q", got)
	}
	// Chưa có quy cách: một đoạn trống để gõ; tổng 0.
	if got := evalJS[string](b, `Q.vals() + '|' + Q.sum()`); got != "x|Số lượng điền vào dòng: 0 mét" {
		t.Errorf("khung mới mở %q", got)
	}
	b.run(chromedp.SendKeys(quick, "3.3x8 1,5x4 abc 0x5 2x 1x2x3"+kb.Enter))
	b.waitJS("thêm hai đoạn", `Q.rows().length === 2`)
	if got := evalJS[string](b, `Q.vals() + '|' + Q.box().querySelector('[data-qc-quick]').value + '|' + Q.sum()`); got != "3,3x8 1,5x4|abc 0x5 2x 1x2x3|Số lượng điền vào dòng: 32,4 mét (12 tấm, 2 đoạn)" {
		t.Errorf("sau gõ nhanh %q", got)
	}
	if got := evalJS[string](b, `Q.rows().map(function (r) { return r.querySelector('[data-qc-sub]').textContent.trim(); }).join(' ')`); got != "26,4 6" {
		t.Errorf("mét từng đoạn %q", got)
	}
	if !b.truthy(`S.toast().indexOf('abc') >= 0 && S.toast().indexOf('0x5') >= 0 && S.toast().indexOf('2x') >= 0 && S.toast().indexOf('1x2x3') >= 0`) {
		t.Errorf("báo đoạn sai: %q", evalJS[string](b, `S.toast()`))
	}
	// ✕ bỏ đoạn hai; + Thêm đoạn, gõ tay 1,5 và 4 (Tab qua ô).
	b.exec(`Q.rows()[1].querySelector('[data-qc-del]').click()`)
	b.waitJS("bỏ đoạn", `Q.rows().length === 1 && Q.sum() === 'Số lượng điền vào dòng: 26,4 mét (8 tấm, 1 đoạn)'`)
	b.exec(`Q.box().querySelector('[data-qc-add]').click()`)
	b.waitJS("thêm đoạn trống", `Q.rows().length === 2 && document.activeElement === Q.rows()[1].querySelector('input')`)
	// Đoạn gõ dở (chưa có số tấm) mà bấm Xong: báo, khung còn mở.
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-row]:nth-of-type(2) input[name=len]`, "1,5"))
	b.exec(`Q.box().querySelector('[data-qc-ok]').click()`)
	b.waitJS("báo đoạn dở", `S.toast().indexOf('Đoạn 2') >= 0`)
	if !b.truthy(`!!Q.box()`) {
		t.Fatal("đoạn gõ dở mà khung vẫn đóng")
	}
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-row]:nth-of-type(2) input[name=count]`, "4"))
	b.waitJS("tổng gõ tay", `Q.sum() === 'Số lượng điền vào dòng: 32,4 mét (12 tấm, 2 đoạn)'`)

	// Hủy (và Esc): không gửi, dòng không đổi.
	b.exec(`S.posts = 0; S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') S.posts++; return S.fetch.call(window, u, o); }`)
	b.exec(`Q.box().querySelector('[data-qc-cancel]').click()`)
	b.waitJS("hủy đóng", `!Q.box()`)
	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("mở lại", `Q.box()`)
	b.run(chromedp.SendKeys(quick, "4x4"))
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!Q.box()`)
	// Dòng chưa có quy cách, mở khung rồi Enter ngay (chưa gõ gì): đóng, không gửi.
	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("mở khung trống", `Q.box()`)
	b.key(kb.Enter)
	b.waitJS("Enter khung trống đóng", `!Q.box()`)
	if n := evalJS[int](b, `S.posts`); n != 0 {
		t.Errorf("Hủy, Esc, Enter khung trống: %d lần gửi", n)
	}
	if l := b.line(id); len(l.Pieces) != 0 || l.Qty.RatString() != "2" {
		t.Errorf("Hủy mà máy chủ đổi: %+v", l)
	}
	b.exec(`window.fetch = S.fetch`)

	// Gõ nhanh rồi Enter khi ô gõ nhanh trống = Xong.
	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("mở lần ba", `Q.box()`)
	b.run(chromedp.SendKeys(quick, "3.3x8 1.5x4"+kb.Enter))
	b.waitJS("hai đoạn", `Q.rows().length === 2`)
	b.key(kb.Enter)
	b.waitJS("xong", `!Q.box() && L.q('.qty-qc') && L.q('.qty-qc').textContent.replace(/\s+/g, ' ').trim() === '32,4 📐 theo QC'`)
	l := b.line(id)
	if len(l.Pieces) != 2 || l.Qty.RatString() != "162/5" || l.Pieces[0].Length.RatString() != "33/10" || l.Pieces[1].Count.RatString() != "4" {
		t.Errorf("máy chủ sau Xong: %d đoạn, số lượng %s", len(l.Pieces), l.Qty.RatString())
	}
	if got := evalJS[string](b, `[].map.call(L.row().querySelectorAll('[data-qc-text] span'), function (s) { return s.textContent.trim(); }).join(' ')`); got != "● 3,3m × 8 ● 1,5m × 4" {
		t.Errorf("quy cách dưới tên %q", got)
	}
	if b.truthy(`!!L.q('input[name=qty]:not([type=hidden])')`) {
		t.Error("dòng theo QC còn ô số lượng gõ được")
	}

	// Bấm "32,4 📐 theo QC" mở lại với các đoạn đã lưu.
	b.exec(`L.q('.qty-qc').click()`)
	b.waitJS("mở từ ô số lượng", `Q.box()`)
	if got := evalJS[string](b, `Q.vals()`); got != "3,3x8 1,5x4" {
		t.Errorf("mở lại thấy %q, muốn 3,3x8 1,5x4", got)
	}

	// Bỏ quy cách: không còn đoạn, giữ 32,4, sửa tay được.
	b.exec(`Q.box().querySelector('[data-qc-clear]').click()`)
	b.waitJS("bỏ quy cách", `!Q.box() && L.q('input[name=qty]:not([type=hidden])') && L.q('input[name=qty]').value === '32,4'`)
	if l := b.line(id); len(l.Pieces) != 0 || l.Qty.RatString() != "162/5" {
		t.Errorf("máy chủ sau Bỏ quy cách: %d đoạn, số lượng %s", len(l.Pieces), l.Qty.RatString())
	}
	if b.truthy(`!!L.row().querySelector('[data-qc-text]')`) {
		t.Error("bỏ quy cách mà dưới tên còn quy cách")
	}
}

// Biên quy cách: quá 30 đoạn thì máy chủ từ chối, báo, giữ quy cách cũ; hàng đơn vị khác (bao): cột
// "Quy cách" chữ × "Số lượng", không có gõ nhanh.
func TestTrinhDuyet_BanHang_QuyCachBien(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(lineJS + qcJS)
	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("khung", `Q.box()`)
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-quick]`, strings.Repeat("1x1 ", 31)+kb.Enter))
	b.waitJS("31 đoạn", `Q.rows().length === 31`)
	b.key(kb.Enter)
	b.waitJS("báo quá 30", `document.querySelector('#work .doc-msg.error') && document.querySelector('#work .doc-msg.error').textContent.indexOf('tối đa 30') >= 0`)
	if l := b.line(id); len(l.Pieces) != 0 || l.Qty.RatString() != "2" {
		t.Errorf("31 đoạn mà máy chủ lưu: %d đoạn, %s", len(l.Pieces), l.Qty.RatString())
	}

	var pid int64
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT p.id FROM products p JOIN units u ON u.id = p.base_unit_id
			WHERE p.status = 'active' AND p.deleted_at IS NULL AND u.name = 'bao' ORDER BY p.code LIMIT 1`).Scan(&pid); err != nil {
			t.Fatalf("dữ liệu mẫu: không có hàng bán theo bao: %v", err)
		}
		if _, err := b.s.DB.Exec(context.Background(), `DELETE FROM sale_draft_lines WHERE draft_id = $1`, id); err != nil {
			t.Error(err)
		}
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: pid, Qty: units.MustDecimal("1")}); err != nil {
			t.Error(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng bao", fmt.Sprintf(`L.row() && L.row().dataset.product === '%d'`, pid))
	b.exec(`L.q('.ln-acts [data-qc]').click()`)
	b.waitJS("khung bao", `Q.box()`)
	if got := evalJS[string](b, `[].map.call(Q.box().querySelectorAll('thead th'), function (h) { return h.textContent.trim(); }).join('|') + '|' + !!Q.box().querySelector('[data-qc-quick]')`); got != "|Quy cách|Số lượng|= bao|false" {
		t.Errorf("khung quy cách bao %q", got)
	}
	// Có số lượng mà chưa có chữ: báo, khung còn mở, không gửi.
	b.exec(`S.posts = 0; S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') S.posts++; return S.fetch.call(window, u, o); }`)
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-row] input[name=count]`, "3"+kb.Enter))
	b.waitJS("báo thiếu chữ", `S.toast().indexOf('Đoạn 1') >= 0`)
	if !b.truthy(`!!Q.box() && S.posts === 0`) {
		t.Error("quy cách thiếu chữ: khung phải còn mở, không gửi")
	}
	b.exec(`window.fetch = S.fetch`)
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-row] input[name=label]`, "cắt đôi"+kb.Enter))
	b.waitJS("xong bao", `!Q.box() && L.q('.qty-qc')`)
	if l := b.line(id); len(l.Pieces) != 1 || l.Pieces[0].Label != "cắt đôi" || l.Qty.RatString() != "3" {
		t.Errorf("máy chủ bao: %+v", l)
	}
}

const detJS = `
window.D = {
  box: function () { return document.querySelector('[data-detail-box]'); },
  row: function (label) { return [].filter.call(D.box().querySelectorAll('[data-dt-row]'), function (r) { return r.querySelector('.dt-k').textContent.trim() === label; })[0]; },
  val: function (label) { var r = D.row(label); return r ? r.querySelector('.dt-v').textContent.replace(/\s+/g, ' ').trim() : 'KHÔNG CÓ'; },
  opts: function (label) { return [].map.call(D.row(label).querySelectorAll('[data-variant]'), function (b) { return b.textContent.trim() + (b.classList.contains('on') ? '*' : '') + (b.classList.contains('near') ? '~' : ''); }).join(' '); },
  pick: function (label, v) { [].filter.call(D.row(label).querySelectorAll('[data-variant]'), function (b) { return b.textContent.trim() === v; })[0].click(); }
};`

// 11.23, 11.24: khung chi tiết: mở bằng ⓘ hoặc bấm thuộc tính; nội dung; đổi mẫu trong họ (giữ số lượng,
// ghi chú; giá theo mẫu mới, giảm về 0); nút viền đứt khi không có mẫu khớp đủ; đóng bằng ✕, Esc, bấm ngoài.
func TestTrinhDuyet_BanHang_ChiTiet(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:"), &id)
	var lineID int64
	price := map[string]int64{}
	b.locked(func() {
		ctx := context.Background()
		// Họ cát vàng: mô đun 1.4 / 1.6 × loại 1 / 2. Cho CAT-VANG-16-L2 ngừng bán để có ô không khớp đủ.
		if _, err := b.s.DB.Exec(ctx, `UPDATE products SET status = 'discontinued' WHERE code = 'CAT-VANG-16-L2'`); err != nil {
			t.Fatal(err)
		}
		dl, err := sales.AddDraftLine(ctx, b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: productID(t, b.s, "CAT-VANG-14-L1"), Qty: units.MustDecimal("3")})
		if err != nil {
			t.Fatal(err)
		}
		lineID = dl
		for _, c := range []string{"CAT-VANG-14-L1", "CAT-VANG-16-L1"} {
			var v int64
			if err := b.s.DB.QueryRow(ctx, `SELECT i.price FROM price_list_items i JOIN price_lists pl ON pl.id = i.price_list_id
				JOIN products p ON p.id = i.product_id WHERE pl.code = 'retail' AND p.code = $1 AND i.product_unit_id IS NULL`, c).Scan(&v); err != nil {
				t.Fatalf("giá lẻ %s: %v", c, err)
			}
			price[c] = v
		}
	})
	_ = lineID
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng cát", `document.querySelectorAll('#work [data-line]').length === 1`)
	b.exec(lineJS + detJS)
	// Giảm giá và ghi chú trước khi đổi mẫu.
	l := b.line(id)
	b.locked(func() {
		disc := int64(1000)
		if err := sales.UpdateDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, l.ID, sales.DraftLineEdit{Qty: l.Qty, Disc: &disc, Note: "đổ sân sau"}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("dòng có ghi chú", `L.q('.ln-note') && L.q('.ln-note').textContent.trim() === 'đổ sân sau'`)

	// Mở bằng ⓘ: khung bên phải, nửa màn hình, nền tối.
	b.exec(`L.q('.ln-acts [data-detail]').click()`)
	b.waitJS("khung chi tiết", `D.box() && D.box().querySelector('h3')`)
	b.waitJS("khung trượt xong", `D.box().querySelector('.detail').getAnimations().length === 0`)
	if got := evalJS[string](b, `(function () { var a = D.box().querySelector('.detail').getBoundingClientRect(); return [Math.round(a.right), Math.round(a.width), document.documentElement.clientWidth, getComputedStyle(D.box()).backgroundColor].join('|'); })()`); !b.truthy(`(function () { var a = D.box().querySelector('.detail').getBoundingClientRect(), w = document.documentElement.clientWidth; return Math.abs(a.right - w) < 2 && Math.abs(a.width - w / 2) < 2 && getComputedStyle(D.box()).backgroundColor !== 'rgba(0, 0, 0, 0)'; })()`) {
		t.Errorf("khung chi tiết phải ở nửa phải màn hình, phía sau tối: phải|rộng|màn hình|nền = %s", got)
	}
	var catName, catPath string
	b.locked(func() {
		_ = b.s.DB.QueryRow(context.Background(), `SELECT p.name, c.name FROM products p JOIN categories c ON c.id = p.category_id WHERE p.code = 'CAT-VANG-14-L1'`).Scan(&catName, &catPath)
	})
	if got := evalJS[string](b, `D.box().querySelector('h3').textContent.trim()`); got != catName {
		t.Errorf("tên %q, muốn %q", got, catName)
	}
	if got := evalJS[string](b, `D.val('Mã')`); got != "CAT-VANG-14-L1" {
		t.Errorf("mã %q", got)
	}
	if got := evalJS[string](b, `D.val('Nhóm')`); !strings.Contains(got, catPath) {
		t.Errorf("nhóm %q, muốn có %q", got, catPath)
	}
	if got := evalJS[string](b, `D.val('Số lượng')`); !strings.HasPrefix(got, "− 3 +") {
		t.Errorf("số lượng %q", got)
	}
	if got, want := evalJS[string](b, `D.val('Giá bán')`), money.Format(price["CAT-VANG-14-L1"]-1000); !strings.HasPrefix(got, want) {
		t.Errorf("giá bán %q, muốn %s", got, want)
	}
	if !b.truthy(`!!D.box().querySelector('.img') && D.val('Đơn vị') !== 'KHÔNG CÓ'`) {
		t.Error("thiếu chỗ ảnh hoặc dòng đơn vị")
	}
	if got := evalJS[string](b, `D.opts('MÔ ĐUN ĐỘ LỚN') + ' | ' + D.opts('LOẠI')`); got != "1.4* 1.6 | Loại 1* Loại 2" {
		t.Errorf("nút giá trị %q", got)
	}
	// + trong khung = + của dòng.
	b.exec(`D.row('Số lượng').querySelector('[data-dt-plus]').click()`)
	b.waitJS("+ trong khung", `D.val('Số lượng').indexOf('− 4 +') === 0 && L.q('input[name=qty]').value === '4'`)

	// Đổi sang 1.6: dòng thành CAT-VANG-16-L1, giữ 4 và ghi chú, giá lẻ mới, hết giảm; khung theo mẫu mới.
	b.exec(`D.pick('MÔ ĐUN ĐỘ LỚN', '1.6')`)
	b.waitJS("đổi mẫu 1.6", `D.box() && D.val('Mã') === 'CAT-VANG-16-L1'`)
	got := b.line(id)
	if got.ProductCode != "CAT-VANG-16-L1" || got.Qty.RatString() != "4" || got.Note != "đổ sân sau" || got.Disc != nil || got.UnitPrice != price["CAT-VANG-16-L1"] {
		t.Errorf("máy chủ sau đổi mẫu: %s, %s, %q, giảm %v, giá %d (muốn giá %d)", got.ProductCode, got.Qty.RatString(), got.Note, got.Disc, got.UnitPrice, price["CAT-VANG-16-L1"])
	}
	// Loại 2 với 1.6 đã ngừng bán: viền đứt, rê thấy "sẽ đổi sang mẫu gần nhất".
	if got := evalJS[string](b, `D.opts('LOẠI')`); got != "Loại 1* Loại 2~" {
		t.Errorf("sau đổi 1.6: %q, muốn \"Loại 1* Loại 2~\"", got)
	}
	if got := evalJS[string](b, `[].filter.call(D.row('LOẠI').querySelectorAll('[data-variant]'), function (b) { return b.classList.contains('near'); })[0].title`); !strings.Contains(got, "sẽ đổi sang mẫu gần nhất") {
		t.Errorf("chữ rê nút viền đứt %q", got)
	}
	b.exec(`D.pick('LOẠI', 'Loại 2')`)
	b.waitJS("đổi mẫu gần nhất", `D.box() && D.val('Mã') === 'CAT-VANG-14-L2'`)
	// CAT-VANG-14-L2 chưa có giá lẻ (dữ liệu mẫu): dòng ghi "chưa có giá lẻ".
	if got := b.line(id); got.ProductCode != "CAT-VANG-14-L2" || got.ListPrice != nil {
		t.Errorf("máy chủ %s, giá lẻ %v; muốn CAT-VANG-14-L2, chưa có giá lẻ", got.ProductCode, got.ListPrice)
	}
	if !b.truthy(`L.q('.ln-price small').textContent.indexOf('chưa có giá lẻ') >= 0`) {
		t.Error("đổi sang mẫu chưa có giá lẻ mà dòng không ghi \"chưa có giá lẻ\"")
	}
	if got := evalJS[string](b, `L.row().querySelector('.nm').textContent.trim() + '|' + L.q('code').textContent.trim()`); !strings.HasSuffix(got, "|CAT-VANG-14-L2") {
		t.Errorf("dòng trên màn hình %q", got)
	}

	// Đóng: ✕; mở bằng nhãn thuộc tính, đóng Esc; mở lại, bấm ngoài khung đóng.
	b.exec(`D.box().querySelector('[data-detail-close]').click()`)
	b.waitJS("✕ đóng", `!D.box()`)
	b.exec(`L.q('.attr').click()`)
	b.waitJS("mở bằng nhãn", `D.box()`)
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!D.box()`)
	b.exec(`L.q('.attr').click()`)
	b.waitJS("mở lần ba", `D.box()`)
	b.run(chromedp.MouseClickXY(40, 450))
	b.waitJS("bấm ngoài đóng", `!D.box()`)
}

// Lỗi tìm ra khi soát T090: khung giá đang mở mà bấm F9, bấm ô giá dòng khác, gõ giảm sai, F2 khi đang mở
// khung quy cách, lưu dòng khác khi đang gõ ghi chú. Mỗi đoạn tái hiện một lỗi.
func TestTrinhDuyet_BanHang_DongHangSoat(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b) // dòng 1: 2 mét NANO9-394
	b.locked(func() {
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-A803"), Qty: units.MustDecimal("1")}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("hai dòng", `document.querySelectorAll('#work [data-line]').length === 2`)
	b.exec(lineJS + qcJS + `
L.rows = function (i) { return document.querySelectorAll('#work [data-line]')[i]; };
L.press = function (el) { el.dispatchEvent(new MouseEvent('mousedown', {bubbles: true})); el.click(); };
S.posts = 0; S.fetch = window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') S.posts++; return S.fetch.call(window, u, o); };`)
	lines := func() []sales.DraftLine {
		var ls []sales.DraftLine
		b.locked(func() {
			d, err := sales.GetDraft(context.Background(), b.s.DB, id)
			if err != nil {
				t.Fatal(err)
			}
			ls = d.Lines
		})
		return ls
	}
	sale := `[data-price-pop] [name=sale]`
	disc := `[data-price-pop] [name=disc]`

	// Gõ giá dòng 1 (chưa Enter) rồi bấm ô giá dòng 2: giá dòng 1 phải được lưu, khung chuyển sang dòng 2.
	b.exec(`L.press(L.rows(0).querySelector('[data-price]'))`)
	b.waitJS("khung dòng 1", `L.pop()`)
	b.run(chromedp.SetValue(sale, ""), chromedp.SendKeys(sale, "35000"))
	b.exec(`L.press(L.rows(1).querySelector('[data-price]'))`)
	b.waitJS("dòng 1 lưu 35.000", `L.rows(0).querySelector('.pbtn').textContent.trim() === '35.000' && L.pop()`)
	if ls := lines(); ls[0].UnitPrice != 35000 {
		t.Errorf("bấm ô giá dòng khác: dòng 1 máy chủ %d, muốn 35000 (mất giá vừa gõ)", ls[0].UnitPrice)
	}

	// Giảm gõ sai ("abc", "-5", quá giá lẻ): Enter không gửi, khung còn mở, báo.
	for _, bad := range []string{"abc", "-5", "40000"} {
		b.exec(`S.posts = 0; document.querySelector('[data-toast]').hidden = true`)
		if !b.truthy(`!!L.pop()`) {
			b.exec(`L.press(L.rows(1).querySelector('[data-price]'))`)
			b.waitJS("mở lại khung", `L.pop()`)
		}
		b.run(chromedp.SetValue(disc, ""), chromedp.SendKeys(disc, bad+kb.Enter))
		b.waitJS("báo giảm sai "+bad, `S.toast().indexOf('không hợp lệ') >= 0 || S.toast().indexOf('lớn hơn') >= 0`)
		if !b.truthy(`!!L.pop() && S.posts === 0`) {
			t.Errorf("giảm %q: khung phải còn mở, không gửi (%d lần gửi)", bad, evalJS[int](b, `S.posts`))
		}
	}
	// Xóa trống ô giá bán rồi Enter: không gửi (không lặng lẽ về giá lẻ).
	b.run(chromedp.SetValue(disc, ""), chromedp.SetValue(sale, ""), chromedp.SendKeys(sale, kb.Enter))
	b.waitJS("đóng", `!L.pop()`)
	if n := evalJS[int](b, `S.posts`); n != 0 {
		t.Errorf("ô giá bán trống: %d lần gửi", n)
	}

	// Đang gõ ghi chú dòng 2 thì dòng 1 lưu xong (bấm +): ô ghi chú và chữ đang gõ còn nguyên.
	b.exec(`L.rows(1).querySelector('[data-note]').click()`)
	b.waitJS("ô ghi chú", `!!L.rows(1).querySelector('[data-note-in]')`)
	b.run(chromedp.SendKeys(`#work [data-note-in]`, "giao sau"))
	b.exec(`L.old = L.rows(0); L.rows(0).querySelector('[data-plus]').click()`)
	b.waitJS("dòng 1 lưu", `L.rows(0) !== L.old && L.rows(0).querySelector('input[name=qty]').value === '3'`)
	if got := evalJS[string](b, `(L.rows(1).querySelector('[data-note-in]') || {}).value + '|' + (document.activeElement && document.activeElement.matches('[data-note-in]'))`); got != "giao sau|true" {
		t.Errorf("sau khi dòng khác lưu, ô ghi chú %q, muốn \"giao sau|true\"", got)
	}
	b.key(kb.Enter)
	b.waitJS("ghi chú lưu", `L.rows(1).querySelector('.ln-note') && L.rows(1).querySelector('.ln-note').textContent.trim() === 'giao sau'`)

	// F2 khi khung quy cách đang mở: không tạo nháp mới, khung còn, báo.
	tabs := evalJS[int](b, `document.querySelectorAll('[data-tab]').length`)
	b.exec(`L.rows(0).querySelector('.ln-acts [data-qc]').click()`)
	b.waitJS("khung quy cách", `Q.box()`)
	b.run(chromedp.SendKeys(`[data-qc-box] [data-qc-quick]`, "3x1"))
	b.exec(`document.querySelector('[data-toast]').hidden = true`)
	b.key(kb.F2)
	b.waitJS("báo đang mở quy cách", `S.toast().indexOf('quy cách') >= 0`)
	if got := evalJS[int](b, `document.querySelectorAll('[data-tab]').length`); got != tabs || !b.truthy(`!!Q.box()`) {
		t.Errorf("F2 khi mở quy cách: %d tab (trước %d), khung còn: %v", got, tabs, b.truthy(`!!Q.box()`))
	}
	b.exec(`Q.box().querySelector('[data-qc-cancel]').click()`)

	// Gõ giá dòng 1 (chưa Enter) rồi F9: hóa đơn tính theo giá vừa gõ.
	b.exec(`L.press(L.rows(0).querySelector('[data-price]'))`)
	b.waitJS("khung dòng 1 lần hai", `L.pop()`)
	b.run(chromedp.SetValue(sale, ""), chromedp.SendKeys(sale, "36000"))
	draftCustomer(t, b, id) // bán nợ phải có khách (003 tiêu chí 3.6)
	b.key(kb.F9)
	b.complete() // 003: F9 mở khung xem trước, F9 lần nữa Hoàn thành (thay 11.32)
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
	var sid int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:"), &sid)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, sid)
		if err != nil || len(o.Lines) != 2 || o.Lines[0].UnitPrice != 36000 {
			t.Errorf("F9 khi khung giá mở: %+v %v; muốn dòng 1 giá 36000", o, err)
		}
	})
}
