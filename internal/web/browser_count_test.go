package web

import (
	"context"
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/catalog"
	"thuantien/internal/purchasing"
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
