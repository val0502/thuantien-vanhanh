package web

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
	"thuantien/internal/purchasing"
	"thuantien/internal/units"
)

// T009: trang Phiếu nhập mới trên trình duyệt (specs/006-nhap-hang câu chuyện 1).

const pnJS = `
window.P = {
  line: function (i) { return document.querySelector('#pn tr.pn-line[data-line="' + i + '"]'); },
  lines: function () { return document.querySelectorAll('#pn tr.pn-line').length; },
  val: function (id) { var e = document.getElementById(id); return e ? e.value : null; },
  text: function (i) { var l = P.line(i); return l ? l.textContent.replace(/\s+/g, ' ') : ''; },
  set: function (id, v) { var e = document.getElementById(id); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); },
  hits: function () { var h = document.querySelector('#pn [data-pn-hits]'); return h && !h.hidden ? h.querySelectorAll('[data-pn-hit]').length : 0; },
  err: function () { var e = document.querySelector('#pn .save-err'); return e ? e.textContent : ''; }
};`

func (b *browser) pnSupplier(name string) *purchasing.Supplier {
	b.t.Helper()
	var sup *purchasing.Supplier
	b.locked(func() {
		var err error
		if sup, err = purchasing.CreateSupplier(context.Background(), b.s.DB, chuUser(b.t, b.s), b.s.Now(), purchasing.SupplierInput{Name: name}); err != nil {
			b.t.Fatal(err)
		}
	})
	return sup
}

// Gõ dòng (tìm, Enter, số lượng, Tab), đổi đơn vị, đổi Theo kg / Tổng tiền, Lưu lỗi hiện tại chỗ, Lưu được thì sang
// trang báo đã lưu và tồn cộng.
func TestTrinhDuyet_PhieuNhap_GoDongVaLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sup := b.pnSupplier("Thép Miền Tây")
	b.open("/purchases/new")
	b.exec(pnJS)

	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), "SH-2X4-12"))
	b.waitJS("danh sách hàng", `P.hits() > 0`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), kb.Enter))
	b.waitJS("thêm dòng, con trỏ ở ô số lượng", `P.lines() === 1 && document.activeElement && document.activeElement.id === 'pn-qty-0'`)
	if got := evalJS[string](b, `P.val('pn-kg-0')`); got != "5,94" {
		t.Errorf("1 cây: kg theo barem %q, muốn 5,94", got)
	}

	// 1.1: số lượng 200 → kg theo barem; Tab sang ô kế.
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-qty-0`), "\b\b\b200"+kb.Tab))
	b.waitJS("kg 1188", `P.val('pn-kg-0') === '1188' && P.text(0).indexOf('theo barem') >= 0`)

	// 1.3: đổi đơn vị mét: ghi số quy đổi; đổi lại cây.
	b.exec(`var s = document.getElementById('pn-unit-0'); s.value = [].filter.call(s.options, function (o) { return o.text === 'mét'; })[0].value; s.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("quy đổi mét", `P.text(0).indexOf('= 33,333 cây') >= 0`)
	b.exec(`P.set('pn-unit-0', '0')`)
	b.waitJS("về cây", `P.text(0).indexOf('= ') < 0 && P.val('pn-kg-0') === '1188'`)

	// 1.2: thành tiền, tiền xe theo kg.
	b.exec(`P.set('pn-amount-0', '23.576.000')`)
	b.waitJS("vốn không tiền xe", `P.text(0).indexOf('117.880') >= 0`)
	b.exec(`P.set('pn-perkg', '150')`)
	b.waitJS("tiền xe theo kg", `P.text(0).indexOf('178.200') >= 0 && P.text(0).indexOf('118.771') >= 0`) // 1.188 × 150; (23.576.000 + 178.200) ÷ 200

	// Đổi sang Tổng tiền: ô Tổng tiền xe, Một kg.
	b.run(chromedp.Click(chromedp.CSS(`#pn input[name=freight_mode][value=total]`)))
	b.waitJS("ô tổng tiền xe", `document.getElementById('pn-ftotal') && !document.getElementById('pn-perkg')`)
	b.exec(`P.set('pn-ftotal', '300.000')`)
	b.waitJS("tiền xe tổng", `P.text(0).indexOf('300.000') >= 0`)

	// 1.4: sửa kg → ô tô đã sửa, nhẹ hơn barem.
	b.exec(`P.set('pn-kg-0', '1100')`)
	b.waitJS("kg sửa", `document.getElementById('pn-kg-0').classList.contains('pn-kg-edited') && P.text(0).indexOf('nhẹ hơn barem 7,4%') >= 0`)

	// Lưu khi chưa chọn NCC: báo ngay trên phiếu, không rời trang, giữ số đã gõ.
	b.run(chromedp.Click(chromedp.CSS(`#pn [data-pn-save]`)))
	b.waitJS("báo lỗi NCC", `P.err().indexOf('Chọn nhà cung cấp') >= 0`)
	if evalJS[string](b, `location.pathname`) != "/purchases/new" || evalJS[string](b, `P.val('pn-amount-0')`) != "23.576.000" {
		t.Error("lỗi lưu phải giữ trang và số đã gõ")
	}

	b.exec(fmt.Sprintf(`P.set('pn-supplier', '%d')`, sup.ID))
	b.waitJS("đã chọn NCC", fmt.Sprintf(`P.val('pn-supplier') === '%d'`, sup.ID))
	b.load(chromedp.Click(chromedp.CSS(`#pn [data-pn-save]`)))
	b.waitJS("trang đã lưu", `location.search.indexOf('saved=') >= 0 && document.body.textContent.indexOf('Đã lưu PN000001') >= 0`)
	b.locked(func() {
		p, err := catalog.GetProductByCode(context.Background(), b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		lv, err := inventory.Stock(context.Background(), b.s.DB, []int64{p.ID})
		if err != nil || lv[p.ID].Qty == nil || lv[p.ID].Qty.Cmp(units.MustDecimal("200")) != 0 {
			t.Errorf("tồn sau khi lưu %v %v", lv[p.ID].Qty, err)
		}
	})
}

// 1.11: dòng cuối ô chọn NCC mở khung thêm; lưu xong ô chọn chọn luôn NCC mới. Bỏ thì ô chọn giữ NCC cũ.
func TestTrinhDuyet_PhieuNhap_NCCMoi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	old := b.pnSupplier("Thép Miền Tây")
	b.open("/purchases/new")
	b.exec(pnJS)
	b.exec(fmt.Sprintf(`P.set('pn-supplier', '%d')`, old.ID))
	b.exec(`P.set('pn-supplier', 'new')`)
	b.waitJS("khung mở", `document.getElementById('pn-sup').open`)
	if got := evalJS[string](b, `P.val('pn-supplier')`); got != fmt.Sprint(old.ID) {
		t.Errorf("đang mở khung, ô chọn phải giữ NCC cũ: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`#pn-sup [data-pn-sup-close]`)))
	b.waitJS("khung đóng", `!document.getElementById('pn-sup').open`)

	b.exec(`P.set('pn-supplier', 'new')`)
	b.waitJS("khung mở lại", `document.getElementById('pn-sup').open`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-sup input[name=name]`), "Gạch Đồng Tâm"),
		chromedp.Click(chromedp.CSS(`#pn-sup button.primary`)))
	b.waitJS("chọn NCC mới", `!document.getElementById('pn-sup').open && document.getElementById('pn-supplier').selectedOptions[0].text === 'NCC000002 · Gạch Đồng Tâm'`)
	// Ô chọn còn chọn NCC mới sau khi máy chủ vẽ lại phiếu.
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), "SH-2X4-12"))
	b.waitJS("danh sách hàng", `P.hits() > 0`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), kb.Enter))
	b.waitJS("thêm dòng", `P.lines() === 1`)
	if got := evalJS[string](b, `document.getElementById('pn-supplier').selectedOptions[0].text`); !strings.HasPrefix(got, "NCC000002") {
		t.Errorf("vẽ lại phiếu mất NCC mới: %q", got)
	}
}

// T011: trang Nhà cung cấp: bấm dòng mở chi tiết, Trả hết, lập phiếu chi; thêm NCC từ danh sách.
func TestTrinhDuyet_NCC_LapPhieuChi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sup := b.pnSupplier("Thép Miền Tây")
	b.locked(func() {
		p, err := catalog.GetProductByCode(context.Background(), b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := purchasing.CreatePurchase(context.Background(), b.s.DB, chuUser(t, b.s), b.s.Now(), purchasing.Input{SupplierID: sup.ID,
			ReceivedOn: b.s.Now(), FreightMode: purchasing.FreightTotal,
			Lines: []purchasing.LineInput{{ProductID: p.ID, Qty: units.MustDecimal("10"), Amount: 1200000}}}); err != nil {
			t.Fatal(err)
		}
	})
	b.open("/suppliers")
	b.load(chromedp.Click(chromedp.CSS(fmt.Sprintf(`tr[data-sup="%d"] td:nth-child(2)`, sup.ID))))
	b.waitJS("trang chi tiết", fmt.Sprintf(`location.pathname === '/suppliers/%d'`, sup.ID))
	b.exec(`document.getElementById('sup-amount').value = ''`)
	b.run(chromedp.Click(chromedp.CSS(`[data-sup-full]`)))
	if got := evalJS[string](b, `document.getElementById('sup-amount').value`); got != "1.200.000" {
		t.Errorf("Trả hết điền %q", got)
	}
	b.exec(`document.querySelector('.sup-pay select[name=method]').value = 'transfer'`)
	b.load(chromedp.Click(chromedp.CSS(`.sup-pay button.primary`)))
	b.waitJS("đã lập", `document.body.textContent.indexOf('Đã lập PC000001') >= 0 && document.body.textContent.indexOf('Không còn nợ nhà cung cấp này') >= 0`)
	if !b.truthy(`document.querySelector('tr[data-pc="PC000001"]').textContent.indexOf('Chuyển khoản') >= 0`) {
		t.Error("phiếu chi phải ghi Chuyển khoản")
	}

	b.open("/suppliers")
	b.run(chromedp.Click(chromedp.CSS(`[data-sup-new]`)))
	b.waitJS("khung thêm", `document.getElementById('sup-new').open`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#sup-new input[name=name]`), "Gạch Đồng Tâm"))
	b.load(chromedp.Click(chromedp.CSS(`#sup-new button.primary`)))
	b.waitJS("trang NCC mới", `document.querySelector('h1') && document.querySelector('h1').textContent === 'NCC000002 · Gạch Đồng Tâm'`)
}

// T013: danh sách phiếu nhập lọc bằng ô tìm, ô chọn (htmx thay bảng); mở phiếu, hủy có lý do.
func TestTrinhDuyet_PhieuNhap_LocVaHuy(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sup := b.pnSupplier("Thép Miền Tây")
	var codes []string
	b.locked(func() {
		p, err := catalog.GetProductByCode(context.Background(), b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		for i, inv := range []string{"HD 111", "HD 222"} {
			pu, err := purchasing.CreatePurchase(context.Background(), b.s.DB, chuUser(t, b.s), b.s.Now(), purchasing.Input{SupplierID: sup.ID,
				ReceivedOn: b.s.Now(), FreightMode: purchasing.FreightTotal, SupplierInvoice: inv, PayNow: int64(i) * 1000000, PayMethod: purchasing.MethodCash,
				Lines: []purchasing.LineInput{{ProductID: p.ID, Qty: units.MustDecimal("10"), Amount: 1000000}}})
			if err != nil {
				t.Fatal(err)
			}
			codes = append(codes, pu.Code)
		}
	})
	b.open("/purchases")
	rows := `document.querySelectorAll('#pnl-rows tr[data-pn]').length`
	b.waitJS("hai phiếu", rows+` === 2`)
	b.run(chromedp.SendKeys(chromedp.CSS(`.pnl-filter input[name=q]`), "222"))
	b.waitJS("lọc theo số hóa đơn", rows+` === 1 && document.querySelector('#pnl-rows tr[data-pn]').dataset.pn === '`+codes[1]+`'`)
	b.exec(`var q = document.querySelector('.pnl-filter input[name=q]'); q.value = ''; q.dispatchEvent(new Event('input', { bubbles: true }))`)
	b.waitJS("bỏ tìm", rows+` === 2`)
	b.exec(`var s = document.querySelector('.pnl-filter select[name=status]'); s.value = 'owe'; s.dispatchEvent(new Event('change', { bubbles: true }))`)
	b.waitJS("lọc còn nợ", rows+` === 1 && document.querySelector('#pnl-rows tr[data-pn]').dataset.pn === '`+codes[0]+`'`)

	b.load(chromedp.Click(chromedp.CSS(`#pnl-rows tr[data-pn] td:nth-child(5)`)))
	b.waitJS("trang phiếu", `document.querySelector('h1') && document.querySelector('h1').textContent === '`+codes[0]+`'`)
	b.run(chromedp.SendKeys(chromedp.CSS(`.pnv-cancel input[name=reason]`), "nhập nhầm"))
	b.load(chromedp.Click(chromedp.CSS(`.pnv-cancel button`)))
	b.waitJS("đã hủy", `document.querySelector('.pn-head .tag-off') && document.body.textContent.indexOf('nhập nhầm') >= 0 && !document.querySelector('.pnv-cancel')`)
}

// Sửa theo review: máy chủ trả lời chậm, người nhập Tab sang ô kế rồi gõ ngay; khi phần tính lại về, số đang gõ không
// mất, con trỏ vẫn ở ô đó, và phiếu được tính lại theo số mới.
func TestTrinhDuyet_PhieuNhap_GoKhiChoTinhLai(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.open("/purchases/new")
	b.exec(pnJS)
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), "SH-2X4-12"))
	b.waitJS("danh sách hàng", `P.hits() > 0`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#pn-find`), kb.Enter))
	b.waitJS("thêm dòng", `P.lines() === 1`)
	// Phần tính lại về sau 600 ms.
	b.exec(`window.__f = window.fetch; window.fetch = function (u, o) { var p = window.__f(u, o);
		return String(u).indexOf('/purchases/preview') >= 0 ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 600); }); }) : p; };`)
	b.exec(`P.set('pn-qty-0', '200'); var a = document.getElementById('pn-amount-0'); a.focus(); a.value = '23.576.000';`)
	b.waitJS("số đang gõ còn, con trỏ ở ô thành tiền, tính lại theo số mới",
		`P.val('pn-kg-0') === '1188' && P.val('pn-amount-0') === '23.576.000' && document.activeElement && document.activeElement.id === 'pn-amount-0' &&
		P.text(0).indexOf('117.880') >= 0`)
}
