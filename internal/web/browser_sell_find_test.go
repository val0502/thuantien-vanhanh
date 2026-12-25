package web

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/sales"
)

// T088: ô tìm hàng (AC 11.13, 11.14) và khung lọc (AC 11.15) trên màn hình bán hàng.

const findJS = `
window.F = {
  hits: function () { return [].slice.call(document.querySelectorAll('#work [data-hits] [data-hit]')).map(function (h) { return h.dataset.hit; }); },
  open: function () { var h = document.querySelector('#work [data-hits]'); return !!h && !h.hidden; },
  on: function () { var h = document.querySelector('#work [data-hits] [data-hit].on'); return h ? h.dataset.hit : ''; },
  lines: function () { return [].slice.call(document.querySelectorAll('#work [data-line]')).map(function (l) { return l.dataset.product; }); },
  q: function () { var q = document.querySelector('#work [data-find]'); return q ? q.value : null; }
};`

func (b *browser) sellDraftID() int64 {
	b.t.Helper()
	var id int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "draft:"), &id)
	return id
}

// draftLines: mã hàng, mã đơn vị, số lượng các dòng nháp trên máy chủ.
func (b *browser) draftLines(id int64) []string {
	b.t.Helper()
	var out []string
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil {
			b.t.Error(err)
			return
		}
		for _, l := range d.Lines {
			out = append(out, fmt.Sprintf("%d/%d/%s", l.ProductID, l.UnitID, l.Qty.RatString()))
		}
	})
	return out
}

func TestTrinhDuyet_BanHang_OTim(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.exec(findJS)
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	id := b.sellDraftID()

	// 11.13: gõ → danh sách đúng thứ tự cách tìm của danh mục; mỗi dòng mã, tên, thuộc tính, giá lẻ, đơn vị.
	var want []sales.SaleProduct
	b.locked(func() {
		var err error
		if want, err = sales.SearchProducts(context.Background(), b.s.DB, "nano9-a8"); err != nil {
			t.Error(err)
		}
	})
	if len(want) < 3 {
		t.Fatalf("dữ liệu mẫu: \"nano9-a8\" ra %d hàng, cần ≥ 3", len(want))
	}
	var ids []string
	for _, h := range want {
		ids = append(ids, fmt.Sprint(h.ID))
	}
	b.run(chromedp.SendKeys(`#work [data-find]`, "nano9-a8"))
	b.waitJS("danh sách tìm", `F.hits().join(',') === '`+strings.Join(ids, ",")+`'`)
	row := evalJS[string](b, `document.querySelector('#work [data-hits] [data-hit]').textContent`)
	for _, w := range []string{want[0].Code, want[0].Name, "37.000", "mét", "tấm"} {
		if !strings.Contains(row, w) {
			t.Errorf("dòng tìm đầu thiếu %q: %s", w, row)
		}
	}
	if want[0].Attrs != "" && !strings.Contains(row, want[0].Attrs) {
		t.Errorf("dòng tìm thiếu thuộc tính %q: %s", want[0].Attrs, row)
	}

	// ↓ chọn dòng hai, Enter thêm dòng 1 đơn vị cơ bản; ô tìm trống lại, còn con trỏ, danh sách đóng.
	if got := evalJS[string](b, `F.on()`); got != ids[0] {
		t.Errorf("chọn sẵn %q, muốn dòng đầu %s", got, ids[0])
	}
	b.key(kb.ArrowDown)
	b.key(kb.ArrowDown)
	b.key(kb.ArrowUp)
	if got := evalJS[string](b, `F.on()`); got != ids[1] {
		t.Errorf("↓↓↑: đang chọn %q, muốn %s", got, ids[1])
	}
	b.key(kb.Enter)
	b.waitJS("dòng thêm vào nháp", `F.lines().join(',') === '`+ids[1]+`'`)
	if got := b.draftLines(id); len(got) != 1 || got[0] != ids[1]+"/0/1" {
		t.Errorf("máy chủ: %v, muốn [%s/0/1]", got, ids[1])
	}
	if !b.truthy(`F.q() === '' && !F.open() && document.activeElement === document.querySelector('#work [data-find]')`) {
		t.Errorf("sau Enter: ô tìm %q, danh sách mở %v; muốn ô trống, đóng, con trỏ ở ô", evalJS[string](b, `F.q()`), b.truthy(`F.open()`))
	}

	// 11.14: thêm lại hàng đã có (bấm chuột): dòng mới, báo "đã có ở dòng 1".
	b.run(chromedp.SendKeys(`#work [data-find]`, "nano9-a8"))
	b.waitJS("danh sách lần hai", `F.hits().length === `+fmt.Sprint(len(ids)))
	b.exec(`document.querySelector('#work [data-hits] [data-hit="` + ids[1] + `"]').click()`)
	b.waitJS("hai dòng cùng hàng", `F.lines().join(',') === '`+ids[1]+`,`+ids[1]+`'`)
	b.waitJS("báo đã có", `S.toast().indexOf('đã có ở dòng 1') >= 0`)

	// Review: gõ thêm rồi Enter ngay (kết quả chữ cũ còn trên màn hình): thêm hàng của chữ mới, không phải cũ.
	var a806 int64
	b.locked(func() { a806 = productID(t, b.s, "NANO9-A806") })
	b.run(chromedp.SendKeys(`#work [data-find]`, "nano9-a8"))
	b.waitJS("danh sách lần ba", `F.hits().length === `+fmt.Sprint(len(ids)))
	b.run(chromedp.SendKeys(`#work [data-find]`, "06"+kb.Enter))
	b.waitJS("thêm hàng của chữ mới", fmt.Sprintf(`F.lines().length === 3`))
	if got := evalJS[string](b, `F.lines()[2]`); got != fmt.Sprint(a806) {
		t.Errorf("gõ \"06\" rồi Enter ngay: thêm hàng %s, muốn NANO9-A806 (%d)", got, a806)
	}

	// Esc đóng danh sách, giữ chữ; không khớp thì gợi ý.
	b.run(chromedp.SendKeys(`#work [data-find]`, "nano"))
	b.waitJS("danh sách mở", `F.open()`)
	b.key(kb.Escape)
	if !b.truthy(`!F.open() && F.q() === 'nano'`) {
		t.Error("Esc: danh sách còn mở hoặc mất chữ")
	}
	b.run(chromedp.SetValue(`#work [data-find]`, ""), chromedp.SendKeys(`#work [data-find]`, "zzqqxx"))
	b.waitJS("gợi ý khi không khớp", `F.open() && document.querySelector('#work [data-hits]').textContent.indexOf('gõ ít chữ hơn') >= 0 && document.querySelector('#work [data-hits]').textContent.indexOf('Lọc') >= 0`)
	b.exec(`S.posts = 0; S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { if (o && o.method === 'POST') S.posts++; return S.fetch.call(window, u, o); }`)
	b.key(kb.Enter) // không có dòng nào: không gửi gì, không báo lỗi
	time.Sleep(300 * time.Millisecond)
	if n := len(b.draftLines(id)); n != 3 || evalJS[int](b, `S.posts`) != 0 || b.truthy(`document.querySelector('#work .doc-msg.error')`) {
		t.Errorf("Enter khi không khớp: nháp %d dòng, %d lần gửi, báo lỗi %v; muốn 3 dòng, không gửi, không lỗi",
			n, evalJS[int](b, `S.posts`), b.truthy(`document.querySelector('#work .doc-msg.error')`))
	}
}

// Gõ nhanh: kết quả của chữ cũ về sau kết quả chữ mới thì không được đè.
func TestTrinhDuyet_BanHang_OTimVeMuon(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.exec(findJS)
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	var pid int64
	b.locked(func() { pid = productID(t, b.s, "NANO9-394") }) // trang còn đang tải: không dùng chung kết nối
	b.exec(`S.fetch = window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); return /q=sat/.test(u) ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 900); }); }) : p; }`)
	b.run(chromedp.SendKeys(`#work [data-find]`, "sat"))
	time.Sleep(400 * time.Millisecond) // yêu cầu "sat" đã đi
	b.run(chromedp.SetValue(`#work [data-find]`, ""), chromedp.SendKeys(`#work [data-find]`, "nano9-394"))
	b.waitJS("kết quả nano", fmt.Sprintf(`F.hits()[0] === '%d'`, pid))
	time.Sleep(1200 * time.Millisecond) // kết quả "sat" về muộn
	if got := evalJS[string](b, `F.hits()[0] || ''`); got != fmt.Sprint(pid) {
		t.Errorf("kết quả chữ cũ đè: dòng đầu %q, muốn NANO9-394 (%d)", got, pid)
	}
}

const browseJS = `
window.B = {
  box: function () { return document.querySelector('#work .doc-left [data-browse-box]'); },
  cells: function () { return [].slice.call(document.querySelectorAll('#work [data-browse-box] [data-add]')).map(function (c) { return c.dataset.add; }); },
  added: function (id) { var c = document.querySelector('#work [data-browse-box] [data-add="' + id + '"] [data-added]'); return c && !c.hidden ? c.textContent.trim() : ''; },
  tick: function (sel) { var i = document.querySelector('#work [data-browse-box] ' + sel); i.click(); }
};`

func TestTrinhDuyet_BanHang_KhungLoc(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.exec(findJS + browseJS)
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	id := b.sellDraftID()
	var nano, pid int64
	b.locked(func() {
		nano = catID(t, b.s, "TẤM ỐP - TRẦN - VÁCH", "TẤM ỐP NANO")
		pid = productID(t, b.s, "NANO9-394")
	})

	// ☰ Lọc: khung phủ vùng dòng hàng, lưới trang đầu.
	b.exec(`document.querySelector('#work [data-browse]').click()`)
	b.waitJS("khung lọc mở", `B.box() && B.cells().length === `+fmt.Sprint(sellBrowsePage))
	if !b.truthy(`(function () { var l = document.querySelector('#work .doc-left').getBoundingClientRect(), x = B.box().getBoundingClientRect(); return Math.abs(l.top - x.top) < 2 && Math.abs(l.left - x.left) < 2 && Math.abs(l.width - x.width) < 2 && Math.abs(l.height - x.height) < 2; })()`) {
		t.Error("khung lọc không phủ đúng vùng dòng hàng")
	}

	// Tick nhóm: lưới chỉ hàng nhóm đó (đủ, so máy chủ); bày thuộc tính.
	var want map[string]bool
	b.locked(func() { want = subtreeProducts(t, b.s, nano) })
	b.tickBrowse(fmt.Sprintf(`input[name=groups][value="%d"]`, nano))
	b.waitJS("lưới nhóm NANO", fmt.Sprintf(`B.cells().length === %d && document.querySelector('#work [data-browse-box] input[name=attr]')`, len(want)))
	sameSet(t, "lưới nhóm NANO", evalJS[[]string](b, `B.cells()`), want)

	// Ô lọc chữ trong nhóm.
	b.run(chromedp.SendKeys(`#work [data-browse-box] input[name=q]`, "394"))
	b.waitJS("lọc chữ 394", fmt.Sprintf(`B.cells().join(',') === '%d'`, pid))

	// Bấm ô: thêm dòng, góc ô ghi số; bấm lần nữa: hai dòng, góc "2"; khung vẫn mở khi nháp tải lại.
	b.exec(fmt.Sprintf(`document.querySelector('#work [data-browse-box] [data-add="%d"]').click()`, pid))
	b.waitJS("góc ô 1", fmt.Sprintf(`B.added(%d) === '1'`, pid))
	b.exec(fmt.Sprintf(`document.querySelector('#work [data-browse-box] [data-add="%d"]').click()`, pid))
	b.waitJS("hai dòng trên nháp", fmt.Sprintf(`F.lines().join(',') === '%d,%d' && B.added(%d) === '2' && B.box()`, pid, pid, pid))
	if got := b.draftLines(id); len(got) != 2 || got[0] != fmt.Sprintf("%d/0/1", pid) || got[1] != got[0] {
		t.Errorf("máy chủ: %v, muốn hai dòng %d/0/1", got, pid)
	}
	if v := evalJS[string](b, `B.box().querySelector('input[name=q]').value`); v != "394" {
		t.Errorf("khung tải lại mất chữ lọc: %q", v)
	}

	// Trang sau.
	b.run(chromedp.SetValue(`#work [data-browse-box] input[name=q]`, ""))
	b.tickBrowse(fmt.Sprintf(`input[name=groups][value="%d"]`, nano)) // bỏ tick: cả danh mục
	b.waitJS("cả danh mục", `B.cells().length === `+fmt.Sprint(sellBrowsePage)+` && document.querySelector('#work [data-browse-box] [data-page-next]')`)
	first := evalJS[[]string](b, `B.cells()`)
	b.exec(`document.querySelector('#work [data-browse-box] [data-page-next]').click()`)
	b.waitJS("trang 2", `document.querySelector('#work [data-browse-box] .browse-pager').textContent.indexOf('Trang 2/') >= 0`)
	if second := evalJS[[]string](b, `B.cells()`); len(second) == 0 || second[0] == first[0] {
		t.Errorf("trang 2 giống trang 1: %v", second)
	}

	// Đang ở trang 2 mà tick nhóm: về trang 1 của lựa chọn mới.
	b.tickBrowse(fmt.Sprintf(`input[name=groups][value="%d"]`, nano))
	b.waitJS("tick ở trang 2 về trang 1", fmt.Sprintf(`B.cells().length === %d`, len(want)))
	sameSet(t, "tick ở trang 2", evalJS[[]string](b, `B.cells()`), want)

	// Esc đóng; mở lại rồi bấm Xong cũng đóng.
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung", `!B.box()`)
	b.exec(`document.querySelector('#work [data-browse]').click()`)
	b.waitJS("mở lại", `B.box()`)
	b.exec(`B.box().querySelector('[data-browse-done]').click()`)
	b.waitJS("Xong đóng khung", `!B.box()`)
	_ = url.Values{}
}

func (b *browser) tickBrowse(sel string) {
	b.t.Helper()
	b.exec(`B.tick('` + sel + `')`)
}

// Thao tác nhanh hơn máy chủ: bấm liền ba lần một ô (lưu chậm) thì đủ ba dòng, góc ô ghi số ngay; gõ chữ lọc rồi
// bấm trang sau ngay thì ở trang 2 của chữ mới; gõ tiếp lúc khung đang tải thì chữ không mất.
func TestTrinhDuyet_BanHang_KhungLocNhanh(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.exec(findJS + browseJS)
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	id := b.sellDraftID()
	var pid int64
	b.locked(func() { pid = productID(t, b.s, "NANO9-394") })
	b.exec(`document.querySelector('#work [data-browse]').click()`)
	b.waitJS("khung lọc mở", `B.cells().length === `+fmt.Sprint(sellBrowsePage))
	b.run(chromedp.SendKeys(`#work [data-browse-box] input[name=q]`, "nano9-394"))
	b.waitJS("lọc chữ", fmt.Sprintf(`B.cells().join(',') === '%d'`, pid))

	b.slowPOST(800)
	cell := fmt.Sprintf(`document.querySelector('#work [data-browse-box] [data-add="%d"]').click()`, pid)
	b.exec(cell + ";" + cell + ";" + cell)
	if got := evalJS[string](b, fmt.Sprintf(`B.added(%d)`, pid)); got != "3" {
		t.Errorf("ngay sau ba lần bấm (chưa lưu xong): góc ô %q, muốn \"3\"", got)
	}
	if !strings.Contains(evalJS[string](b, `S.toast()`), "đã có") {
		t.Errorf("bấm lần hai khi lần đầu chưa lưu xong: không báo \"đã có\" (%q)", evalJS[string](b, `S.toast()`))
	}
	b.waitJS("ba dòng", fmt.Sprintf(`F.lines().join(',') === '%d,%d,%d'`, pid, pid, pid))
	if got := b.draftLines(id); len(got) != 3 {
		t.Errorf("máy chủ: %v, muốn ba dòng", got)
	}
	b.exec(`window.fetch = S.fetch`)

	// Gõ chữ lọc rồi bấm trang sau ngay (trước khi lần chờ gõ chạy).
	b.run(chromedp.SetValue(`#work [data-browse-box] input[name=q]`, ""))
	b.exec(`B.box().querySelector('[data-browse-form]').dispatchEvent(new Event('submit', {cancelable: true, bubbles: true}))`)
	b.waitJS("cả danh mục", `B.cells().length === `+fmt.Sprint(sellBrowsePage)+` && document.querySelector('#work [data-browse-box] [data-page-next]')`)
	b.run(chromedp.SendKeys(`#work [data-browse-box] input[name=q]`, "t"))
	b.exec(`document.querySelector('#work [data-browse-box] [data-page-next]').click()`)
	// Chờ trang 2 về (máy chậm có thể quá 0,9 giây; anh Dũng duyệt đổi chờ cứng 21/12/2026), rồi quá lần chờ
	// gõ (200ms): lần đó không được đè về trang 1.
	b.waitJS("trang 2", `((document.querySelector('#work [data-browse-box] .browse-pager') || {}).textContent || '').indexOf('Trang 2/') >= 0`)
	time.Sleep(400 * time.Millisecond)
	if got := evalJS[string](b, `(document.querySelector('#work [data-browse-box] .browse-pager') || {}).textContent || ''`); !strings.Contains(got, "Trang 2/") {
		t.Errorf("gõ rồi bấm trang sau: %q, muốn trang 2", strings.TrimSpace(got))
	}

	// Gõ tiếp lúc khung đang tải (kết quả về chậm): chữ không mất, lọc theo chữ đủ.
	b.run(chromedp.SetValue(`#work [data-browse-box] input[name=q]`, ""))
	b.exec(`B.box().querySelector('[data-browse-form]').dispatchEvent(new Event('submit', {cancelable: true, bubbles: true}))`)
	b.waitJS("cả danh mục lần hai", `B.cells().length === `+fmt.Sprint(sellBrowsePage))
	b.exec(`S.fetch = window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); return /\/sell\/browse/.test(u) ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 800); }); }) : p; }`)
	b.run(chromedp.SendKeys(`#work [data-browse-box] input[name=q]`, "nano9-39"))
	time.Sleep(600 * time.Millisecond) // lần tải "nano9-39" đang đi
	b.run(chromedp.SendKeys(`#work [data-browse-box] input[name=q]`, "4"))
	b.waitJS("lọc theo chữ đủ", fmt.Sprintf(`B.cells().join(',') === '%d' && B.box().querySelector('input[name=q]').value === 'nano9-394'`, pid))
	if !b.truthy(`document.activeElement === B.box().querySelector('input[name=q]')`) {
		t.Error("khung tải lại: con trỏ rời ô lọc chữ")
	}
}

// Review: lần thêm dòng đã tới máy chủ nhưng mất kết quả (mạng rớt lúc trả về): thử lại không được thêm trùng.
func TestTrinhDuyet_BanHang_ThemDongMatKetQua(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.sellOpen()
	b.exec(findJS)
	b.waitJS("có nháp", `S.doc().indexOf('draft:') === 0`)
	id := b.sellDraftID()
	var pid int64
	b.locked(func() { pid = productID(t, b.s, "NANO9-394") })
	b.exec(`S.fetch = window.fetch; S.lost = 1; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); if (o && o.method === 'POST' && /\/lines$/.test(u) && S.lost > 0) { S.lost--; return p.then(function () { throw new TypeError('Failed to fetch'); }); } return p; }`)
	b.run(chromedp.SendKeys(`#work [data-find]`, "nano9-394"))
	b.waitJS("danh sách tìm", fmt.Sprintf(`F.hits()[0] === '%d'`, pid))
	b.key(kb.Enter)
	b.waitJS("báo chưa lưu", `document.querySelector('[data-steps] .save-err')`)
	b.waitJS("lưu lại xong", `!document.querySelector('[data-steps] .save-err') && F.lines().length >= 1`)
	time.Sleep(500 * time.Millisecond)
	if got := b.draftLines(id); len(got) != 1 {
		t.Errorf("sau khi mất kết quả rồi thử lại: máy chủ %v, muốn đúng một dòng", got)
	}
	if n := evalJS[int](b, `F.lines().length`); n != 1 {
		t.Errorf("màn hình %d dòng, muốn 1", n)
	}
}
