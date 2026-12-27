package web

import (
	"context"
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/catalog"
	"thuantien/internal/purchasing"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// T015: kiểm kho trên trình duyệt (specs/006-nhap-hang câu chuyện 5) [KH-04]: bắt đầu kiểm nhóm, gõ số đếm lệch
// (dòng chờ lý do, Gửi mờ), chọn lý do (Gửi sáng), thêm hàng lẻ bằng tìm, gửi, chủ duyệt.
func TestTrinhDuyet_KiemKho(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sup := b.pnSupplier("Thép Miền Tây")
	var cat int64
	b.locked(func() {
		ctx := context.Background()
		p, err := catalog.GetProductByCode(ctx, b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := purchasing.CreatePurchase(ctx, b.s.DB, chuUser(t, b.s), b.s.Now(), purchasing.Input{SupplierID: sup.ID, ReceivedOn: b.s.Now(),
			FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{{ProductID: p.ID, Qty: units.MustDecimal("35"), Amount: 3500000}}}); err != nil {
			t.Fatal(err)
		}
		if err := b.s.DB.QueryRow(ctx, `SELECT category_id FROM products WHERE id = $1`, p.ID).Scan(&cat); err != nil {
			t.Fatal(err)
		}
	})
	b.open("/counts")
	b.exec(fmt.Sprintf(`document.querySelector('.kk-new select[name=category]').value = '%d'`, cat))
	b.load(chromedp.Click(chromedp.CSS(`.kk-new button`)))
	b.waitJS("phiếu mới", `document.querySelector('h1') && document.querySelector('h1').textContent.indexOf('KK000001') === 0`)

	row := `document.evaluate("//tr[@data-kk-line][.//code[text()='SH-2X4-12']]", document, null, 9, null).singleNodeValue`
	b.waitJS("dòng SH-2X4-12", row+` !== null`)
	b.exec(`var r = ` + row + `; var q = r.querySelector('input[name=qty]'); q.value = '30'; q.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("chờ lý do, Gửi mờ", `(function () { var r = `+row+`; return r.dataset.pending === '1' && r.querySelector('input[name=qty]').value === '30' &&
		document.querySelector('[data-kk-send]').disabled && document.querySelector('[data-kk-hint]').textContent.indexOf('phải có lý do') >= 0; })()`)
	b.exec(`var r = ` + row + `; var s = r.querySelector('select[name=reason]'); s.value = 'Mất'; s.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("đã lưu, Gửi sáng", `(function () { var r = `+row+`; return r.dataset.pending === '' && r.textContent.indexOf('lấy lúc nhập số đếm') >= 0 &&
		!document.querySelector('[data-kk-send]').disabled && document.querySelector('[data-kk-diffs]').textContent === '1' &&
		document.querySelector('[data-kk-total]').textContent === '-500.000'; })()`)

	b.run(chromedp.SendKeys(chromedp.CSS(`[data-kk-find]`), "GACH-1580-POR"))
	b.waitJS("kết quả tìm", `document.querySelector('[data-kk-hit]') !== null`)
	b.load(chromedp.Click(chromedp.CSS(`[data-kk-hit]`)))
	b.waitJS("thêm hàng lẻ", `document.evaluate("//tr[@data-kk-line][.//code[text()='GACH-1580-POR']]", document, null, 9, null).singleNodeValue !== null`)

	b.exec(`window.confirm = function () { return true; }`)
	b.load(chromedp.Click(chromedp.CSS(`[data-kk-send]`)))
	b.waitJS("chờ chủ duyệt", `document.querySelector('.pn-head .tag').textContent === 'chờ chủ duyệt' && !document.querySelector('input[name=qty]')`)
	b.load(chromedp.Click(chromedp.CSS(`form[action$="/approve"] button`)))
	b.waitJS("đã duyệt", `document.querySelector('.pn-head .tag').textContent === 'đã duyệt'`)
}

// T017: khung Nguyên liệu (specs/006-nhap-hang câu chuyện 6 tiêu chí 2): gõ hệ số thì dòng "Nghĩa là" đổi theo; thêm
// dòng thì hệ số điền sẵn 1; chọn nguyên liệu thì dòng mới có giải thích.
func TestTrinhDuyet_HeSoNguyenLieu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var pid int64
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT product_id FROM product_recipes ORDER BY product_id LIMIT 1`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
	})
	b.open(fmt.Sprintf("/products/%d/edit", pid))
	mean := `document.querySelector('#mat-rows tr .mat-mean').textContent`
	b.waitJS("có giải thích", mean+`.indexOf('hàng này cần') > 0`)
	b.exec(`var q = document.querySelector('#mat-rows input[name=material_qty]'); q.value = '1.25'; q.dispatchEvent(new Event('input', { bubbles: true }))`)
	b.waitJS("giải thích theo hệ số mới", mean+`.indexOf('cần 1.25 ') > 0`)
	b.run(chromedp.Click(chromedp.CSS(`[data-add-row="mat-rows"]`)))
	b.waitJS("dòng mới hệ số 1", `(function () { var r = document.querySelectorAll('#mat-rows tr'); var l = r[r.length - 1];
		return r.length === 2 && l.querySelector('input[name=material_qty]').value === '1' && l.querySelector('.mat-mean').textContent === ''; })()`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#mat-rows tr:last-child input[name=material]`), "GACH-1580"))
	b.waitJS("gợi ý", `document.querySelector('#mat-rows tr:last-child [data-pick]') !== null`)
	b.run(chromedp.Click(chromedp.CSS(`#mat-rows tr:last-child [data-pick]`)))
	b.waitJS("giải thích dòng mới", `document.querySelector('#mat-rows tr:last-child .mat-mean').textContent.indexOf('cần 1 m2 ') > 0`)
}

// Sửa theo review: gõ số rồi bấm Gửi ngay khi dòng còn đang lưu: nút Gửi mờ tới khi lưu xong; còn dòng chờ lý do thì
// không thêm hàng lẻ (thêm hàng tải lại trang, mất số đang chờ).
func TestTrinhDuyet_KiemKho_GuiKhiDangLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var cid int64
	b.locked(func() {
		ctx := context.Background()
		p, err := catalog.GetProductByCode(ctx, b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		c, err := stockcount.Start(ctx, b.s.DB, chuUser(t, b.s), b.s.Now(), stockcount.StartInput{ProductIDs: []int64{p.ID}})
		if err != nil {
			t.Fatal(err)
		}
		cid = c.ID
	})
	b.open(fmt.Sprintf("/counts/%d", cid))
	// Lưu dòng về sau 600 ms.
	b.exec(`window.__f = window.fetch; window.fetch = function (u, o) { var p = window.__f(u, o);
		return String(u).indexOf('/lines/') >= 0 ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 600); }); }) : p; };`)
	if !b.truthy(`(function () { var q = document.querySelector('tr[data-kk-line] input[name=qty]'); q.value = '0'; q.dispatchEvent(new Event('change', { bubbles: true }));
		return document.querySelector('[data-kk-send]').disabled; })()`) {
		t.Error("đang lưu dòng: Gửi chủ duyệt phải mờ")
	}
	b.waitJS("lưu xong (khớp tồn): Gửi sáng", `!document.querySelector('[data-kk-send]').disabled && document.querySelector('tr[data-kk-line]').textContent.indexOf('lấy lúc nhập số đếm') >= 0`)
	b.exec(`var q = document.querySelector('tr[data-kk-line] input[name=qty]'); q.value = '5'; q.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("chờ lý do", `document.querySelector('tr[data-kk-line]').dataset.pending === '1'`)
	b.exec(`window.alert = function (m) { window.__alert = m; }`)
	b.run(chromedp.SendKeys(chromedp.CSS(`[data-kk-find]`), "GACH-1580-POR"))
	b.waitJS("kết quả tìm", `document.querySelector('[data-kk-hit]') !== null`)
	b.run(chromedp.Click(chromedp.CSS(`[data-kk-hit]`)))
	b.waitJS("không thêm, báo chọn lý do", `(window.__alert || '').indexOf('lý do') >= 0 && document.querySelectorAll('tr[data-kk-line]').length === 1 &&
		document.querySelector('tr[data-kk-line] input[name=qty]').value === '5'`)
}
