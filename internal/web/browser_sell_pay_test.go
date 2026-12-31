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
	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/textnorm"
	"thuantien/internal/units"
)

// T092: cột phải của nháp (spec.md tiêu chí 11.26–11.28) [BH-01].

// Đoạn JS đọc cột phải của tab đang mở.
const payJS = `
window.P = {
  d: function () { return document.querySelector('#work .doc:not([hidden])'); },
  vis: function (el) { return !!el && !el.closest('[hidden]') && el.getClientRects().length > 0; },
  rows: function () { return [].slice.call(P.d().querySelectorAll('.doc-right .row, .doc-right [data-add-charge]')).filter(P.vis).map(function (r) {
    if (r.matches('[data-add-charge]')) return r.textContent.trim();
    var ins = [].slice.call(r.querySelectorAll('input, select')).map(function (i) { return '[' + i.value + ']'; }).join('');
    var txt = [].slice.call(r.children).filter(function (c) { return c.tagName !== 'INPUT' && c.tagName !== 'SELECT'; }).map(function (c) { return c.textContent.replace(/\s+/g, ' ').trim(); }).join(' ');
    return (txt + ' ' + ins).trim(); }); },
  text: function (sel) { var e = P.d().querySelector(sel); return P.vis(e) ? e.textContent.replace(/\s+/g, ' ').trim() : ''; },
  tab: function () { var b = P.d().querySelector('[data-paytab].on'); return b ? b.dataset.paytab : ''; }
};`

func (b *browser) payOpen(t *testing.T) int64 {
	t.Helper()
	id := sellDraftWithLine(t, b)
	b.exec(payJS)
	return id
}

// complete: F9 đã mở khung hóa đơn xem trước; F9 lần nữa là Hoàn thành (specs/003-khach-hang tiêu chí 3.4,
// thay luật 11.32 của 002: anh Dũng duyệt đổi test 24/12/2026).
func (b *browser) complete() {
	b.t.Helper()
	b.waitJS("khung xem trước có Hoàn thành", `!!document.querySelector('[data-preview] [data-complete]')`)
	b.key(kb.F9)
}

// draftCustomer tạo một khách và đặt cho nháp id ở máy chủ: từ 003, nháp còn nợ phải có khách (tiêu chí 3.6).
func draftCustomer(t *testing.T, b *browser, id int64) {
	t.Helper()
	b.locked(func() {
		ctx := context.Background()
		c, err := customers.Create(ctx, b.s.DB, chuUser(t, b.s), time.Now(), customers.Input{Name: "Khách nợ", Phone: "0900 000 088"})
		if err == nil {
			err = sales.SetDraftCustomer(ctx, b.s.DB, chuUser(t, b.s), time.Now(), id, c.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
}

func (b *browser) typeIn(sel, text string) {
	b.t.Helper()
	b.clear(sel)
	b.run(chromedp.SendKeys(sel, text))
}

// 11.27, 11.28: thứ tự phần tiền, Thu khác "Phụ xe", Tiền thối / Còn nợ, link trả đủ, nút cuối.
func TestTrinhDuyet_BanHang_CotPhai(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.payOpen(t)
	cash, transfer := `#work .doc:not([hidden]) input[name=cash]`, `#work .doc:not([hidden]) input[name=transfer]`

	// Thứ tự lúc đầu: tổng tiền hàng, giảm đơn, link thu khác, khách cần trả, ô ghi chú đơn (11.33, trống), ô tiền mặt.
	got := strings.Join(evalJS[[]string](b, `P.rows()`), " | ")
	want := "Tổng tiền hàng 74.000 | Giảm đơn đ % [][] | + Thu khác (phụ xe…) | Khách cần trả 74.000 | [] | Tiền mặt khách đưa []"
	if ph := evalJS[string](b, `P.d().querySelector('.doc-right .order-note input[name=note]').placeholder`); ph != "Ghi chú đơn (in trên hóa đơn)" {
		t.Errorf("ô sau Khách cần trả phải là ghi chú đơn: placeholder %q", ph)
	}
	if got != want {
		t.Errorf("cột phải lúc đầu:\n %s\nmuốn\n %s", got, want)
	}
	if got := evalJS[string](b, `P.tab()`); got != "cash" {
		t.Errorf("tab trả tiền mặc định = %q, muốn cash", got)
	}
	if got := evalJS[string](b, `P.text('[data-full]')`); got != "Khách trả đủ 74.000 · để trống là bán nợ" {
		t.Errorf("link trả đủ = %q", got)
	}

	// Thu khác: dòng mới tên "Phụ xe"; nhập tiền thì khách cần trả và nút Thanh toán theo.
	b.exec(`P.d().querySelector('[data-add-charge]').click()`)
	if got := evalJS[string](b, `document.activeElement.name + ' ' + P.d().querySelector('[data-new-charge] input[name=charge_name]').value`); got != "charge_amount Phụ xe" {
		t.Errorf("thu khác mới: %q, muốn con trỏ ở ô tiền, tên Phụ xe", got)
	}
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-new-charge] input[name=charge_amount]`, "20000"+kb.Tab))
	b.waitJS("cần trả 94.000", `P.d().dataset.due === '94000'`)
	b.exec(payJS)
	if got := evalJS[string](b, `P.text('[data-due-text]') + ' / ' + P.text('[data-pay-btn]')`); got != "94.000 / Thanh toán 94.000 F9" {
		t.Errorf("sau thu khác: %q", got)
	}
	if got := evalJS[string](b, `P.text('[data-full]')`); !strings.HasPrefix(got, "Khách trả đủ 94.000") {
		t.Errorf("link trả đủ không theo số mới: %q", got)
	}

	// Đưa dư: Tiền thối; đưa thiếu: Còn nợ; lúc có tiền thì không hiện link trả đủ.
	cases := []struct{ in, row string }{
		{"100000", "Tiền thối 6.000"},
		{"50000", "Còn nợ 44.000"},
		{"94000", ""},
	}
	for _, c := range cases {
		b.typeIn(cash, c.in)
		b.waitJS("dòng thối / nợ theo "+c.in, fmt.Sprintf(`P.text('[data-change]') === %q`, c.row))
		if got := evalJS[string](b, `P.text('[data-full]')`); got != "" {
			t.Errorf("đã nhập %s mà còn link trả đủ: %q", c.in, got)
		}
	}
	b.run(chromedp.Focus(cash))
	b.key("a", chromedp.ModifierCtrl)
	b.key(kb.Backspace) // xóa bằng bàn phím như người dùng
	b.waitJS("xóa tiền: link trả đủ lại hiện, hết dòng thối / nợ", `P.text('[data-full]') !== '' && P.text('[data-change]') === ''`)

	// Tab Chuyển khoản: chỉ ô chuyển khoản; link ghi "Chuyển đủ"; bấm thì điền đủ.
	b.exec(`P.d().querySelector('[data-paytab=transfer]').click()`)
	if b.truthy(`P.vis(P.d().querySelector('input[name=cash]')) || !P.vis(P.d().querySelector('input[name=transfer]'))`) {
		t.Error("tab Chuyển khoản phải chỉ hiện ô chuyển khoản")
	}
	if got := evalJS[string](b, `P.text('[data-full]')`); got != "Chuyển đủ 94.000 · để trống là bán nợ" {
		t.Errorf("link tab Chuyển khoản = %q", got)
	}
	b.exec(`P.d().querySelector('[data-pay-full]').click()`)
	if got := evalJS[string](b, `P.d().querySelector('input[name=transfer]').value.replace(/\./g, '')`); got != "94000" {
		t.Errorf("Chuyển đủ điền %q", got)
	}

	// Lưu nháp (sửa giảm đơn) vẽ lại cột phải: vẫn ở tab Chuyển khoản, số đã gõ còn, dòng thối tính theo số mới.
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) input[name=order_disc]`, "1000"+kb.Tab))
	b.waitJS("cần trả 93.000", `P.d().dataset.due === '93000'`)
	b.exec(payJS)
	if got := evalJS[string](b, `P.tab() + ' ' + P.d().querySelector('input[name=transfer]').value + ' ' + P.text('[data-change]')`); got != "transfer 94000 Tiền thối 1.000" {
		t.Errorf("sau khi lưu vẽ lại: %q, muốn \"transfer 94000 Tiền thối 1.000\"", got)
	}

	// 11.28: nút cuối (005 tiêu chí 1.1 thay quyết định 32 của 004: nháp Lấy ngay không còn nút Lưu đơn đặt mờ).
	if got := evalJS[string](b, `[].map.call(P.d().querySelectorAll('.btns > *'), function (x) { return x.textContent.replace(/\s+/g, ' ').trim() + (x.disabled ? '(mờ)' : '') + (x.classList.contains('btn-danger-line') ? '(đỏ)' : ''); }).join(' | ')`); got != "Xóa nháp(đỏ) | In tạm tính F8" {
		t.Errorf("nút cuối = %q", got)
	}

	// Nháp không có dòng: Thanh toán mờ.
	b.key(kb.F2)
	b.waitJS("nháp mới", `S.tabs().split('|').length === 2 && P.d().querySelectorAll('[data-line]').length === 0`)
	if !b.truthy(`P.d().querySelector('[data-pay-btn]').disabled`) {
		t.Error("nháp trống mà Thanh toán không mờ")
	}
	_ = transfer
}

// 11.27, trường hợp biên: gõ tiền mặt rồi đổi sang tab Chuyển khoản (ô tiền mặt ẩn) thì tiền mặt không còn
// được tính: hóa đơn ghi đúng số trên ô đang thấy. Đổi sang "Cả hai" thì cả hai ô đều tính.
func TestTrinhDuyet_BanHang_TabTraTien(t *testing.T) {
	cases := []struct {
		name           string
		tab            string
		cashIn, trIn   string
		cash, transfer int64
	}{
		{"chuyển khoản, tiền mặt ẩn bỏ qua", "transfer", "30000", "50000", 0, 50000},
		{"tiền mặt, chuyển khoản ẩn bỏ qua", "cash", "74000", "30000", 74000, 0},
		{"cả hai", "both", "30000", "44000", 30000, 44000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := newBrowser(t, 1366, 900, true, false)
			draftCustomer(t, b, b.payOpen(t)) // ca chuyển khoản còn nợ 24.000 (003)
			// Gõ cả hai ô ở tab Cả hai, rồi chọn tab cần thử.
			b.exec(`P.d().querySelector('[data-paytab=both]').click()`)
			b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, c.cashIn)
			b.typeIn(`#work .doc:not([hidden]) input[name=transfer]`, c.trIn)
			b.exec(`P.d().querySelector('[data-paytab=` + c.tab + `]').click()`)
			b.key(kb.F9)
			b.complete()
			b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0`)
			var id int64
			fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:"), &id)
			b.locked(func() {
				o, err := sales.Get(context.Background(), b.s.DB, id)
				if err != nil || o.PaidCash != c.cash || o.PaidTransfer != c.transfer {
					t.Errorf("hóa đơn: tiền mặt %d, chuyển khoản %d (%v); muốn %d, %d", o.PaidCash, o.PaidTransfer, err, c.cash, c.transfer)
				}
			})
		})
	}
}

// saleFx: hai hóa đơn SH-3X6-12: nợ (500.000, đưa 100.000) và trả đủ có một phiếu đổi trả.
type saleFx struct{ debt, withRet *sales.Order }

func newSaleFx(t *testing.T, b *browser) saleFx {
	t.Helper()
	var f saleFx
	b.locked(func() {
		ctx, chu := context.Background(), chuUser(t, b.s)
		sh := productID(t, b.s, "SH-3X6-12")
		mk := func(price, cash int64) *sales.Order {
			o, err := sales.Create(ctx, b.s.DB, chu, time.Now(), sales.OrderInput{Cash: cash,
				Lines: []sales.LineInput{{ProductID: sh, Qty: units.MustDecimal("2"), Price: &price}}})
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		f.debt = mk(250000, 100000)
		f.withRet = mk(100000, 200000)
		if _, err := sales.CreateReturn(ctx, b.s.DB, chu, time.Now(), f.withRet.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: f.withRet.Lines[0].ID, Qty: units.MustDecimal("1")}}, RefundCash: 100000}); err != nil {
			t.Fatal(err)
		}
	})
	return f
}

func (b *browser) openSale(code string) {
	b.t.Helper()
	b.key(kb.F6)
	b.run(chromedp.SendKeys(`[data-open-doc] input`, code+kb.Enter))
	b.waitJS("mở "+code, `P.d() && P.d().dataset.doc === 'sale' && P.d().dataset.code === '`+code+`'`)
}

const saleBtnsJS = `[].map.call(P.d().querySelectorAll('.doc-right .btns > *'), function (x) {
  var el = x.matches('button, a') ? x : x.querySelector('button, a');
  return el.textContent.replace(/\s+/g, ' ').trim() + (el.disabled ? '(mờ: ' + (x.title || el.title) + ')' : ''); }).join(' | ')`

// 11.10: tab hóa đơn chỉ xem: Thu nợ khi còn nợ (lập phiếu thu ngay trên tab), Hủy đơn (lý do, cách hoàn
// tiền), Hủy mờ khi đã có phiếu đổi trả, rê chuột thấy lý do.
func TestTrinhDuyet_BanHang_HoaDonXem(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	f := newSaleFx(t, b)
	b.sellOpen()
	b.exec(payJS)
	b.openSale(f.debt.Code)
	if got := evalJS[string](b, saleBtnsJS); got != "In hóa đơn | Thu nợ | Đổi trả | Hủy đơn" {
		t.Errorf("nút hóa đơn nợ = %q", got)
	}
	if !b.truthy(`P.d().querySelector('[data-find]') === null || P.d().querySelector('.find-q').disabled`) {
		t.Error("ô tìm của hóa đơn phải mờ")
	}

	// Thu nợ: số mặc định là còn nợ; thu quá nợ thì báo, không ghi; thu 150.000 thì còn 250.000.
	b.exec(`P.d().querySelector('[data-sale-act=debt]').click()`)
	b.waitJS("khung thu nợ", `P.vis(P.d().querySelector('[data-sale-form=debt]'))`)
	if got := evalJS[string](b, `document.activeElement.name + ' ' + document.activeElement.value`); got != "amount 400.000" {
		t.Errorf("khung thu nợ mở: %q, muốn con trỏ ở ô số tiền = 400.000", got)
	}
	b.typeIn(`#work .doc:not([hidden]) [data-sale-form=debt] input[name=amount]`, "500000"+kb.Enter)
	b.waitJS("báo thu quá nợ", `!!P.d().querySelector('.doc-msg.error') && P.d().dataset.doc === 'sale'`)
	if got := evalJS[string](b, `P.vis(P.d().querySelector('[data-sale-form=debt]')) + ' ' + P.d().querySelector('[data-sale-form=debt] input[name=amount]').value`); got != "true 500000" {
		t.Errorf("sau lỗi: khung thu nợ %q, muốn còn mở, giữ số đã gõ", got)
	}
	b.typeIn(`#work .doc:not([hidden]) [data-sale-form=debt] input[name=amount]`, "150000"+kb.Enter)
	b.waitJS("đã lập phiếu thu", `/Còn nợ 250\.000/.test(P.rows().join('|'))`)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, f.debt.ID)
		if err != nil || o.Debt != 250000 || len(o.Receipts) != 1 {
			t.Errorf("sau thu nợ: nợ %d, %d phiếu thu (%v); muốn 250000, 1", o.Debt, len(o.Receipts), err)
		}
	})

	// Hủy đơn: thiếu lý do thì báo; đủ lý do + cách hoàn tiền thì đơn đã hủy, hết nút Thu nợ, Đổi trả, Hủy.
	b.exec(`P.d().querySelector('[data-sale-act=cancel]').click()`)
	b.waitJS("khung hủy", `P.vis(P.d().querySelector('[data-sale-form=cancel]'))`)
	b.exec(`P.d().querySelector('[data-sale-form=cancel] select[name=refund_method]').value = 'cash'; P.d().querySelector('[data-sale-form=cancel] [type=submit]').click()`)
	b.waitJS("báo thiếu lý do", `!!P.d().querySelector('.doc-msg.error') || P.d().querySelector('[data-sale-form=cancel] input[name=reason]').matches(':invalid')`)
	b.typeIn(`#work .doc:not([hidden]) [data-sale-form=cancel] input[name=reason]`, "khách đổi ý")
	b.exec(`P.d().querySelector('[data-sale-form=cancel] select[name=refund_method]').value = 'cash'; P.d().querySelector('[data-sale-form=cancel] [type=submit]').click()`)
	b.waitJS("đơn đã hủy", `/ĐÃ HỦY/.test(P.text('.sec'))`)
	if got := evalJS[string](b, saleBtnsJS); got != "In hóa đơn" {
		t.Errorf("nút hóa đơn đã hủy = %q", got)
	}

	// Đơn có phiếu đổi trả: Hủy mờ, kèm lý do.
	b.openSale(f.withRet.Code)
	if got := evalJS[string](b, saleBtnsJS); got != "In hóa đơn | Đổi trả | Hủy đơn(mờ: Đơn đã có phiếu đổi trả: không hủy được)" {
		t.Errorf("nút hóa đơn có phiếu đổi trả = %q", got)
	}
}

// 11.10: nhân viên (không có quyền hủy đơn) không thấy nút Hủy đơn; vẫn thu nợ được.
func TestTrinhDuyet_BanHang_HoaDonXemNhanVien(t *testing.T) {
	b := newStaffBrowser(t)
	f := newSaleFx(t, b)
	b.sellOpen()
	b.exec(payJS)
	b.openSale(f.debt.Code)
	if got := evalJS[string](b, saleBtnsJS); got != "In hóa đơn | Thu nợ | Đổi trả" {
		t.Errorf("nút của nhân viên = %q", got)
	}
}

// openReturn mở hóa đơn code rồi bấm Đổi trả: tab phiếu đổi trả mới của đơn đó.
func (b *browser) openReturn(code string) {
	b.t.Helper()
	b.openSale(code)
	b.exec(`P.d().querySelector('[data-return]').click()`)
	b.waitJS("tab đổi trả", `P.d() && P.d().dataset.doc === 'return-new' && P.d().dataset.code === '`+code+`'`)
}

// retWait chờ mảnh tab đổi trả tính xong (không còn lần tính đang chờ) và trả các dòng tiền cột phải.
func (b *browser) retRows(what, cond string) string {
	b.t.Helper()
	b.waitJS(what, cond)
	return strings.Join(evalJS[[]string](b, `P.rows()`), " | ")
}

// 11.11: tab đổi trả: −/+ trong khoảng 0 … còn trả được, tiền tính lại (trừ nợ trước), thêm hàng mới bằng ô
// tìm, lưu thì tab thành phiếu đổi trả đã lưu; số đã lưu khớp số xem trước.
func TestTrinhDuyet_BanHang_DoiTra(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	f := newSaleFx(t, b) // f.debt: 2 × 250.000, đưa 100.000, nợ 400.000
	b.sellOpen()
	b.exec(payJS)
	b.openReturn(f.debt.Code)
	if b.truthy(`!P.d().querySelector('[data-ret-save]').disabled`) {
		t.Error("chưa chọn gì mà nút Lưu phiếu đổi trả không mờ")
	}
	plus := `P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`
	b.exec(plus)
	b.exec(plus)
	b.exec(plus) // quá số còn trả được
	if got := evalJS[string](b, `P.d().querySelector('[data-ret-line] input[name=qty]').value + ' / ' + S.toast()`); got != "2 / Chỉ còn trả được 2" {
		t.Errorf("bấm + quá: %q", got)
	}
	got := b.retRows("tính trả 2", `P.text('[data-ret-refund]') === '500.000'`)
	// Hai dòng còn thiếu: đặc tả 003 tiêu chí 10.1 (anh Dũng 24/12/2026).
	if want := "Tiền hàng trả 500.000 | Tiền hàng mới 0 | Chênh -500.000 | Trừ nợ đơn gốc 400.000 | Hoàn khách 100.000 | Hoàn bằng [cash] | Khách còn thiếu cửa hàng 0 | Cửa hàng còn thiếu khách 100.000 | Còn nợ đơn gốc sau phiếu 0 | Lý do []"; got != want {
		t.Errorf("trả 2:\n %s\nmuốn\n %s", got, want)
	}
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="-1"]').click()`)
	got = b.retRows("tính trả 1", `P.text('[data-ret-refund]') === '250.000'`)
	if want := "Tiền hàng trả 250.000 | Tiền hàng mới 0 | Chênh -250.000 | Trừ nợ đơn gốc 250.000 | Hoàn khách 0 | Khách còn thiếu cửa hàng 0 | Cửa hàng còn thiếu khách 0 | Còn nợ đơn gốc sau phiếu 150.000 | Lý do []"; got != want {
		t.Errorf("trả 1:\n %s\nmuốn\n %s", got, want)
	}

	// Enter trong ô số trả: chỉ tính lại, không lưu phiếu.
	b.run(chromedp.Focus(`#work .doc:not([hidden]) [data-ret-line] input[name=qty]`))
	b.key(kb.Enter)
	time.Sleep(500 * time.Millisecond)
	b.locked(func() {
		if o, err := sales.Get(context.Background(), b.s.DB, f.debt.ID); err != nil || len(o.Returns) != 0 {
			t.Errorf("Enter ở ô số trả đã lưu phiếu (%d phiếu, %v)", len(o.Returns), err)
		}
	})
	if got := evalJS[string](b, `P.d().dataset.doc`); got != "return-new" {
		t.Errorf("sau Enter: tab %q, muốn còn return-new", got)
	}

	// Hàng mới bằng ô tìm; − ở số lượng 1 không bỏ dòng.
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-find]`, "NANO9-394"))
	b.waitJS("có kết quả tìm", `!!P.d().querySelector('[data-hits] [data-hit]')`)
	b.key(kb.Enter)
	b.waitJS("có hàng mới", `P.d().querySelectorAll('[data-new-line] .nm').length === 1 && P.text('[data-new-line] .ln-amt') !== ''`)
	b.exec(`P.d().querySelector('[data-new-line] [data-ret-step="-1"]').click()`)
	if got := evalJS[string](b, `P.d().querySelector('[data-new-line] input[name=new_qty]').value + ' / ' + S.toast()`); got != "1 / Muốn bỏ dòng thì bấm thùng rác" {
		t.Errorf("− ở hàng mới số lượng 1: %q", got)
	}
	newAmt := evalJS[string](b, `P.text('[data-new-line] .ln-amt')`)
	if got := evalJS[string](b, `P.rows()[1]`); got != "Tiền hàng mới "+newAmt {
		t.Errorf("tiền hàng mới = %q, muốn theo dòng %s", got, newAmt)
	}
	after := evalJS[string](b, `P.text('[data-ret-after]')`)

	// Lưu: tab thành phiếu đổi trả đã lưu; nợ đơn gốc như xem trước.
	b.exec(`P.d().querySelector('[data-ret-save]').click()`)
	b.waitJS("đã lưu", `P.d().dataset.doc === 'return' && /^TR/.test(P.d().dataset.code)`)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, f.debt.ID)
		if err != nil || len(o.Returns) != 1 || strings.ReplaceAll(after, ".", "") != fmt.Sprint(o.Debt) {
			t.Errorf("sau lưu: %d phiếu, nợ %d (%v); xem trước báo nợ sau %s", len(o.Returns), o.Debt, err, after)
		}
		r, err := sales.GetReturn(context.Background(), b.s.DB, o.Returns[0].ID)
		if err != nil || len(r.Lines) != 1 || r.Lines[0].Qty.RatString() != "1" || len(r.NewLines) != 1 || r.NewLines[0].ProductCode != "NANO9-394" {
			t.Errorf("phiếu đã lưu: %+v (%v)", r, err)
		}
	})
}

// 11.11: hoàn bằng chuyển khoản; khách trả thêm (link "Khách trả đủ"), lưu đúng số.
func TestTrinhDuyet_BanHang_DoiTraTien(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	f := newSaleFx(t, b) // f.withRet: 2 × 100.000 trả đủ, đã trả 1 cây (còn trả được 1)
	b.sellOpen()
	b.exec(payJS)

	b.openReturn(f.withRet.Code)
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`)
	b.waitJS("hoàn 100.000", `P.text('[data-ret-back]') === '100.000'`)
	b.exec(`var s = P.d().querySelector('select[name=refund_by]'); s.value = 'transfer'; s.dispatchEvent(new Event('change', {bubbles: true}))`)
	b.waitJS("vẫn chọn chuyển khoản sau khi tính lại", `P.d().querySelector('select[name=refund_by]').value === 'transfer' && P.text('[data-ret-back]') === '100.000'`)
	b.exec(`P.d().querySelector('[data-ret-save]').click()`)
	b.waitJS("đã lưu", `P.d().dataset.doc === 'return'`)
	var retID int64
	fmt.Sscan(evalJS[string](b, `P.d().dataset.id`), &retID)
	b.locked(func() {
		r, err := sales.GetReturn(context.Background(), b.s.DB, retID)
		if err != nil || r.RefundTransfer != 100000 || r.RefundCash != 0 {
			t.Errorf("hoàn: tiền mặt %d, chuyển khoản %d (%v); muốn 0, 100000", r.RefundCash, r.RefundTransfer, err)
		}
	})

	// Khách trả thêm: trả 1 cây của đơn nợ, lấy 10 cây SH-3X6-12 giá lẻ (chênh dương).
	b.openReturn(f.debt.Code)
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`)
	b.waitJS("tính trả 1", `P.text('[data-ret-refund]') === '250.000'`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-find]`, "SH-3X6-12"))
	b.waitJS("có kết quả tìm", `!!P.d().querySelector('[data-hits] [data-hit]')`)
	b.key(kb.Enter)
	b.waitJS("có hàng mới", `P.d().querySelectorAll('[data-new-line] .nm').length === 1`)
	b.typeIn(`#work .doc:not([hidden]) [data-new-line] input[name=new_qty]`, "10")
	b.waitJS("khách trả thêm", `P.text('[data-ret-extra]') !== ''`)
	extra := evalJS[string](b, `P.text('[data-ret-extra]')`)
	b.exec(`P.d().querySelector('[data-ret-full]').click()`)
	b.waitJS("điền đủ tiền mặt", `P.d().querySelector('input[name=cash]') && P.d().querySelector('input[name=cash]').value.replace(/\./g, '') === '`+strings.ReplaceAll(extra, ".", "")+`'`)
	// Khách lẻ: nút Lưu mờ tới khi tính lại thấy trả đủ (đặc tả 003 tiêu chí 10.2, anh Dũng 24/12/2026).
	b.waitJS("nút Lưu sáng", `!P.d().querySelector('[data-ret-save]').disabled`)
	b.exec(`P.d().querySelector('[data-ret-save]').click()`)
	b.waitJS("đã lưu", `P.d().dataset.doc === 'return'`)
	fmt.Sscan(evalJS[string](b, `P.d().dataset.id`), &retID)
	b.locked(func() {
		r, err := sales.GetReturn(context.Background(), b.s.DB, retID)
		if err != nil || fmt.Sprint(r.ExtraDue) != strings.ReplaceAll(extra, ".", "") || r.PaidCash != r.ExtraDue {
			t.Errorf("trả thêm: phải trả %d, tiền mặt %d (%v); xem trước %s", r.ExtraDue, r.PaidCash, err, extra)
		}
	})
}

const pickJS = `window.K = {
  box: function () { return document.querySelector('[data-pick-box]'); },
  rows: function () { return [].map.call(K.box().querySelectorAll('.pick-row'), function (r) {
    return r.dataset.code + (r.disabled ? '(hủy)' : '') + (r.querySelector('.late') ? '(quá)' : '') + (r.classList.contains('on') ? '*' : ''); }).join(' '); }
};`

// 11.12: F7 mở khung chọn hóa đơn: mặc định 7 ngày, mới trước; đơn đã hủy mờ, không chọn được; quá số ngày
// được trả ghi "chỉ chủ"; tìm theo hàng (phần khớp tô) hoặc mã (bỏ qua mốc ngày); ↑↓ Enter mở tab đổi trả.
func TestTrinhDuyet_BanHang_ChonHoaDon(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var today, d3, d20, canc *sales.Order
	var nanoWord string // một chữ trong tên NANO9-394, không có trong tên SH-3X6-12
	b.locked(func() {
		ctx, chu := context.Background(), chuUser(t, b.s)
		nano, err1 := catalog.GetProductByCode(ctx, b.s.DB, "NANO9-394")
		sh, err2 := catalog.GetProductByCode(ctx, b.s.DB, "SH-3X6-12")
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		shWords := map[string]bool{}
		for _, w := range textnorm.Words(sh.Name) {
			shWords[w] = true
		}
		for _, w := range textnorm.Words(nano.Name) {
			if !shWords[w] && len([]rune(w)) >= 3 {
				nanoWord = w
			}
		}
		if nanoWord == "" {
			t.Fatalf("không tìm được chữ riêng của %q", nano.Name)
		}
		now := time.Now()
		mk := func(at time.Time, code string) *sales.Order {
			p := int64(100000)
			o, err := sales.Create(ctx, b.s.DB, chu, at, sales.OrderInput{Cash: 100000,
				Lines: []sales.LineInput{{ProductID: productID(t, b.s, code), Qty: units.MustDecimal("1"), Price: &p}}})
			if err != nil {
				t.Fatal(err)
			}
			return o
		}
		d20 = mk(now.AddDate(0, 0, -20), "SH-3X6-12")
		d3 = mk(now.AddDate(0, 0, -3), "NANO9-394")
		canc = mk(now.Add(-2*time.Hour), "SH-3X6-12")
		today = mk(now.Add(-time.Hour), "SH-3X6-12")
		if _, err := sales.Cancel(ctx, b.s.DB, chu, now, canc.ID, sales.CancelInput{Reason: "thử", RefundMethod: "cash"}); err != nil {
			t.Fatal(err)
		}
	})
	b.sellOpen()
	b.exec(payJS + pickJS)
	b.key(kb.F7)
	b.waitJS("khung mở, có danh sách", `!K.box().hidden && K.box().querySelectorAll('.pick-row').length > 0`)
	if !b.truthy(`document.activeElement === K.box().querySelector('[data-pick-q]')`) {
		t.Error("mở khung: con trỏ phải ở ô tìm")
	}
	if got, want := evalJS[string](b, `K.rows()`), today.Code+"* "+canc.Code+"(hủy) "+d3.Code; got != want {
		t.Errorf("7 ngày: %q, muốn %q", got, want)
	}
	b.exec(`K.box().querySelector('[data-range="30d"]').click()`)
	b.waitJS("30 ngày", `K.rows().indexOf('`+d20.Code+`') >= 0`)
	if got, want := evalJS[string](b, `K.rows()`), today.Code+"* "+canc.Code+"(hủy) "+d3.Code+" "+d20.Code+"(quá)"; got != want {
		t.Errorf("30 ngày: %q, muốn %q", got, want)
	}
	if got := evalJS[string](b, `K.box().querySelector('.late').textContent`); got != "quá 7 ngày: chỉ chủ" {
		t.Errorf("ghi quá hạn = %q", got)
	}
	// ↑↓ bỏ qua đơn đã hủy.
	b.key(kb.ArrowDown)
	if got := evalJS[string](b, `K.rows()`); !strings.Contains(got, d3.Code+"*") {
		t.Errorf("↓ từ dòng đầu phải sang %s (bỏ đơn đã hủy): %q", d3.Code, got)
	}
	// Tìm theo mã hàng, rồi theo chữ trong tên (gõ thường): phần khớp trong tên được tô.
	b.exec(`K.box().querySelector('[data-range="7d"]').click()`)
	b.run(chromedp.SendKeys(`[data-pick-q]`, "nano9-394"))
	b.waitJS("tìm theo mã hàng", `K.rows() === '`+d3.Code+`*'`)
	b.exec(`K.box().querySelector('[data-pick-q]').value = ''`)
	b.run(chromedp.SendKeys(`[data-pick-q]`, strings.ToLower(nanoWord)))
	b.waitJS("tìm theo tên hàng: có phần tô", `K.rows() === '`+d3.Code+`*' && !!K.box().querySelector('.pick-row mark')`)
	if got := evalJS[string](b, `[].map.call(K.box().querySelectorAll('.pick-row mark'), function (m) { return m.textContent; }).join(',')`); !strings.EqualFold(textnorm.Fold(got), textnorm.Fold(nanoWord)) {
		t.Errorf("phần tô = %q, muốn %q", got, nanoWord)
	}
	// Tìm theo mã: bỏ qua mốc 7 ngày.
	b.exec(`K.box().querySelector('[data-pick-q]').value = ''`)
	b.run(chromedp.SendKeys(`[data-pick-q]`, strings.ToLower(d20.Code)))
	b.waitJS("tìm theo mã", `K.rows() === '`+d20.Code+`(quá)*'`)
	// Esc đóng; F7 mở lại; Enter mở tab đổi trả của dòng đang chọn.
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `K.box().hidden`)
	b.key(kb.F7)
	b.waitJS("mở lại", `!K.box().hidden && K.rows().indexOf('`+today.Code+`*') === 0`)
	b.key(kb.Enter)
	b.waitJS("tab đổi trả", `K.box().hidden && P.d() && P.d().dataset.doc === 'return-new' && P.d().dataset.code === '`+today.Code+`'`)
}

// Review 23/12/2026, tab đổi trả (11.11), trường hợp biên:
// - đơn có dòng đã trả hết: vẫn trả được dòng còn lại (ô số của dòng hết không làm lệch biểu mẫu);
// - đơn quá hạn: báo phải ghi lý do; gõ lý do thì tính lại, Lưu được;
// - lần tính còn đang đi mà gõ lý do: chữ đã gõ không mất khi kết quả về;
// - đơn bị hủy trong lúc mở tab: lần tính sau báo đơn đã hủy, không còn nút Lưu.
func TestTrinhDuyet_BanHang_DoiTraBien(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var two, late *sales.Order
	b.locked(func() {
		ctx, chu := context.Background(), chuUser(t, b.s)
		p := int64(100000)
		var err error
		two, err = sales.Create(ctx, b.s.DB, chu, time.Now(), sales.OrderInput{Cash: 200000, Lines: []sales.LineInput{
			{ProductID: productID(t, b.s, "SH-3X6-12"), Qty: units.MustDecimal("1"), Price: &p},
			{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1"), Price: &p}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sales.CreateReturn(ctx, b.s.DB, chu, time.Now(), two.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: two.Lines[0].ID, Qty: units.MustDecimal("1")}}}); err != nil {
			t.Fatal(err)
		}
		late, err = sales.Create(ctx, b.s.DB, chu, time.Now().AddDate(0, 0, -20), sales.OrderInput{Cash: 100000,
			Lines: []sales.LineInput{{ProductID: productID(t, b.s, "SH-3X6-12"), Qty: units.MustDecimal("1"), Price: &p}}})
		if err != nil {
			t.Fatal(err)
		}
	})
	b.sellOpen()
	b.exec(payJS)

	// Dòng đầu đã trả hết; trả dòng thứ hai.
	b.openReturn(two.Code)
	b.exec(`P.d().querySelectorAll('[data-ret-line]')[1].querySelector('[data-ret-step="1"]').click()`)
	b.waitJS("tính được khi có dòng đã trả hết", `P.text('[data-ret-refund]') === '100.000' || !!P.d().querySelector('.doc-msg.error')`)
	if got := evalJS[string](b, `P.text('.doc-msg.error')`); got != "" {
		t.Errorf("đơn có dòng đã trả hết: báo %q", got)
	}

	// Đơn quá hạn: phải ghi lý do; gõ lý do thì Lưu được.
	b.openReturn(late.Code)
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`)
	b.waitJS("báo phải ghi lý do", `/lý do/.test(P.text('.doc-msg.error'))`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) input[name=reason]`, "khách đổi ý"))
	b.waitJS("gõ lý do: tính lại, Lưu được", `!P.d().querySelector('[data-ret-save]').disabled && P.text('[data-ret-refund]') === '100.000'`)
	if got := evalJS[string](b, `P.d().querySelector('input[name=reason]').value`); got != "khách đổi ý" {
		t.Errorf("lý do sau khi tính lại = %q", got)
	}

	// Lần tính về chậm 800 ms: gõ thêm vào lý do trong lúc đó, chữ không mất.
	b.exec(`S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); return /\/sell\/return\?/.test(u) ? p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 800); }); }) : p; }`)
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="-1"]').click()`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) input[name=reason]`, " lần 2"))
	time.Sleep(1500 * time.Millisecond)
	if got := evalJS[string](b, `P.d().querySelector('input[name=reason]').value`); got != "khách đổi ý lần 2" {
		t.Errorf("gõ lý do lúc đang tính: còn %q", got)
	}
	b.exec(`window.fetch = S.fetch`)

	// Đơn bị hủy lúc đang mở tab: lần tính sau báo đã hủy, hết nút Lưu.
	b.locked(func() {
		if _, err := sales.Cancel(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), late.ID, sales.CancelInput{Reason: "thử", RefundMethod: "cash"}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`P.d().querySelector('[data-ret-line] [data-ret-step="1"]').click()`)
	b.waitJS("báo đơn đã hủy", `/đã hủy/.test(document.querySelector('#work').textContent) && !document.querySelector('#work [data-ret-save]')`)
}
