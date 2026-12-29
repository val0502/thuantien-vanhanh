package web

import (
	"context"
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/bankacct"
)

// specs/009-so-quy câu chuyện 1.6, 1.8 [TC-01]: ô trả tiền: chọn Chuyển khoản thì hiện ô "Vào tài khoản" (chọn sẵn
// mặc định) và QR ngay; đổi tài khoản, số tiền thì QR đổi; Tiền mặt thì ẩn. Biểu mẫu khác: ô tài khoản hiện theo cách trả.
func TestTrinhDuyet_SoQuy_QRNgay(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var a, c *bankacct.Account
	b.locked(func() {
		var err error
		u := chuUser(t, b.s)
		if a, err = bankacct.Add(context.Background(), b.s.DB, u, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"}); err != nil {
			t.Fatal(err)
		}
		if c, err = bankacct.Add(context.Background(), b.s.DB, u, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG", Label: "Agribank"}); err != nil {
			t.Fatal(err)
		}
	})
	sellDraftWithLine(t, b)
	payload := `(function () { var p = document.querySelector('#work [data-pay-qr] [data-payload]'); return p ? p.getAttribute('data-payload') : ''; })()`
	b.waitJS("tiền mặt: ẩn ô tài khoản, QR", `document.querySelector('#work [data-pay-acct]').hidden && document.querySelector('#work [data-pay-qr]').hidden`)
	b.exec(`document.querySelector('#work [data-paytab=transfer]').click()`)
	b.waitJS("chuyển khoản: ô chọn sẵn mặc định, QR cả số", fmt.Sprintf(`!document.querySelector('#work [data-pay-acct]').hidden &&
		document.querySelector('#work [data-pay-acct] select').value === '%d' && %s.indexOf('000011112222') > 0 && %s.indexOf('540574000') > 0`, a.ID, payload, payload))
	b.exec(fmt.Sprintf(`(function () { var s = document.querySelector('#work [data-pay-acct] select'); s.value = '%d'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`, c.ID))
	b.waitJS("đổi tài khoản: QR theo Agribank", payload+`.indexOf('000033334444') > 0 && !document.querySelector('#work [data-pay-qr]').hidden`)
	b.exec(`document.querySelector('#work [data-paytab=cash]').click()`)
	b.waitJS("tiền mặt: ẩn lại", `document.querySelector('#work [data-pay-acct]').hidden && document.querySelector('#work [data-pay-qr]').hidden`)
	b.exec(`document.querySelector('#work [data-paytab=both]').click()`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#work input[name=transfer]`), "30000"))
	b.waitJS("cả hai: QR theo số chuyển, giữ tài khoản đã chọn", fmt.Sprintf(`document.querySelector('#work [data-pay-acct] select').value === '%d' &&
		%s.indexOf('000033334444') > 0 && %s.indexOf('540530000') > 0`, c.ID, payload, payload))

	// Phiếu nhập: ô "Từ tài khoản" hiện khi Cách trả là chuyển khoản.
	b.open("/purchases/new")
	b.waitJS("tiền mặt: ẩn", `document.querySelector('[data-acct-for=pay_method]').hidden`)
	b.exec(`(function () { var s = document.querySelector('select[name=pay_method]'); s.value = 'transfer'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`)
	b.waitJS("chuyển khoản: hiện", `!document.querySelector('[data-acct-for=pay_method]').hidden`)
}

// specs/009-so-quy câu chuyện 3.1 [TC-01]: khung phiếu chi: chỉ hiện ô xe khi loại cần xe, ô nhân viên khi loại cần
// nhân viên, ô thầu khi Hoa hồng; loại không cần gì thì ẩn cả ba.
func TestTrinhDuyet_SoQuy_PhieuChiTheoLoai(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.open("/cash/slips/new?kind=out")
	shown := `(function () { return Array.from(document.querySelectorAll('[data-need]')).filter(function (e) { return !e.hidden; })
		.map(function (e) { return e.getAttribute('data-need'); }).join(','); })()`
	b.waitJS("chưa chọn loại: ẩn cả ba", shown+` === ''`)
	pick := func(name string) {
		b.exec(fmt.Sprintf(`(function () { var s = document.querySelector('[data-slip-cat]');
			s.value = Array.from(s.options).find(function (o) { return o.text === '%s'; }).value;
			s.dispatchEvent(new Event('change', { bubbles: true })); })()`, name))
	}
	for _, c := range []struct{ cat, want string }{{"Xăng", "vehicle"}, {"Lương", "employee"}, {"Hoa hồng", "contractor"}, {"Điện nước", ""}} {
		pick(c.cat)
		b.waitJS("loại "+c.cat, fmt.Sprintf(`%s === '%s'`, shown, c.want))
	}
}

// 5.1: khung chốt quỹ: gõ số đếm được thì hiện lệch ngay (thừa +, thiếu −).
func TestTrinhDuyet_SoQuy_ChotLech(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.open("/cash/close")
	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=counted]`), "50.000"))
	b.waitJS("thừa", `document.querySelector('[data-close-diff]').textContent.trim() === '+50.000'`)
	b.exec(`(function () { var i = document.querySelector('input[name=counted]'); i.value = ''; i.dispatchEvent(new Event('input', { bubbles: true })); })()`)
	b.waitJS("trống", `document.querySelector('[data-close-diff]').textContent.trim() === ''`)
}
