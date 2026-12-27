package web

import (
	"context"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/bankacct"
)

// specs/009-so-quy câu chuyện 1.1, 1.4, FR-902 [TC-01]: ô chọn ngân hàng tìm không dấu theo tên, mã; ↓ Enter chọn;
// ngân hàng không tạo được QR thì ô báo; lưu thì có dòng mới.
func TestTrinhDuyet_SoQuy_ChonNganHang(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	b.open("/settings/banks")
	q := `.bank-new [data-bank-q]`
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.waitJS("danh sách ngân hàng", `document.querySelectorAll('.bank-new .bank-drop .o').length >= 40`)
	b.run(chromedp.SendKeys(chromedp.CSS(q), "nong nghiep"))
	b.waitJS("lọc không dấu theo tên đầy đủ", `(function () { var o = document.querySelector('.bank-new .bank-drop .o'); return o && o.dataset.code === 'VBA'; })()`)
	b.key(kb.Enter)
	b.waitJS("đã chọn Agribank", `document.querySelector('.bank-new input[name=bank]').value === 'VBA' &&
		document.querySelector('.bank-new [data-bank-q]').value === 'Agribank · 970405' && document.querySelector('.bank-new .bank-drop').hidden`)
	// Đổi sang HSBC bằng mã: ô báo không tạo được QR.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.run(chromedp.SendKeys(chromedp.CSS(q), "hsbc"))
	b.waitJS("có HSBC", `(function () { var o = document.querySelector('.bank-new .bank-drop .o'); return o && o.dataset.code === 'HSBC'; })()`)
	b.key(kb.ArrowDown)
	b.key(kb.Enter)
	b.waitJS("báo không QR", `document.querySelector('.bank-new input[name=bank]').value === 'HSBC' &&
		document.querySelector('.bank-new .bank-note').textContent === 'Ngân hàng này không tạo được mã QR'`)
	// Esc trả về ngân hàng đã chọn.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.run(chromedp.SendKeys(chromedp.CSS(q), "vcb"))
	b.key(kb.Escape)
	b.waitJS("Esc giữ HSBC", `document.querySelector('.bank-new input[name=bank]').value === 'HSBC' && document.querySelector('.bank-new [data-bank-q]').value === 'HSBC · 458761'`)
	// Gõ đúng mã rồi rời ô: tự lấy.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.run(chromedp.SendKeys(chromedp.CSS(q), "vcb"))
	b.run(chromedp.Click(chromedp.CSS(`.bank-new input[name=account_no]`)))
	b.waitJS("rời ô tự lấy VCB", `document.querySelector('.bank-new input[name=bank]').value === 'VCB'`)
	b.run(chromedp.SendKeys(chromedp.CSS(`.bank-new input[name=account_no]`), "0000 1111 2222"),
		chromedp.SendKeys(chromedp.CSS(`.bank-new input[name=holder]`), "cửa hàng"))
	b.load(chromedp.Click(chromedp.CSS(`.bank-new button[type=submit]`)))
	b.locked(func() {
		list, err := bankacct.Active(context.Background(), b.s.DB)
		if err != nil || len(list) != 1 || list[0].BankCode != "VCB" || list[0].AccountNo != "000011112222" || list[0].Holder != "CUA HANG" {
			t.Errorf("tài khoản đã lưu: %+v %v", list, err)
		}
	})
	// Dòng sửa: ô chọn hiện sẵn ngân hàng của tài khoản.
	b.run(chromedp.Click(chromedp.CSS(`[data-bank-edit]`)))
	b.waitJS("dòng sửa mở, có Vietcombank", `(function () { var r = document.querySelector('[data-bank-editrow]'); return !r.hidden &&
		r.querySelector('[data-bank-q]').value === 'Vietcombank · 970436'; })()`)
}
