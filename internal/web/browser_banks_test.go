package web

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/bankacct"
	"thuantien/internal/staff"
)

// specs/009-so-quy câu chuyện 1.1, 1.4, FR-902 [TC-01]: ô chọn ngân hàng tìm không dấu theo tên, mã; ↓ Enter chọn;
// ngân hàng không tạo được QR thì ô báo; lưu thì có dòng mới.
func TestTrinhDuyet_SoQuy_ChonNganHang(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	b.open("/settings/banks")
	q := `.bank-new [data-bank-q]`
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.waitJS("danh sách ngân hàng", `document.querySelectorAll('.bank-new .bank-drop .o').length >= 40`)
	b.key("nong nghiep")
	b.waitJS("lọc không dấu theo tên đầy đủ", `(function () { var o = document.querySelector('.bank-new .bank-drop .o'); return o && o.dataset.code === 'VBA'; })()`)
	b.key(kb.Enter)
	b.waitJS("đã chọn Agribank", `document.querySelector('.bank-new input[name=bank]').value === 'VBA' &&
		document.querySelector('.bank-new [data-bank-q]').value === 'Agribank · 970405' && document.querySelector('.bank-new .bank-drop').hidden`)
	// Đổi sang HSBC bằng mã: ô báo không tạo được QR.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.key("hsbc")
	b.waitJS("có HSBC", `(function () { var o = document.querySelector('.bank-new .bank-drop .o'); return o && o.dataset.code === 'HSBC'; })()`)
	b.key(kb.ArrowDown)
	b.key(kb.Enter)
	b.waitJS("báo không QR", `document.querySelector('.bank-new input[name=bank]').value === 'HSBC' &&
		document.querySelector('.bank-new .bank-note').textContent === 'Ngân hàng này không tạo được mã QR'`)
	// Esc trả về ngân hàng đã chọn.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.key("vcb")
	b.key(kb.Escape)
	b.waitJS("Esc giữ HSBC", `document.querySelector('.bank-new input[name=bank]').value === 'HSBC' && document.querySelector('.bank-new [data-bank-q]').value === 'HSBC · 458761'`)
	// Gõ đúng mã rồi rời ô: tự lấy.
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.key("vcb")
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

// specs/009-so-quy câu chuyện 7.1, 7.2 [TC-01]: hồ sơ nhân viên: tên ngân hàng cũ không khớp hiện kèm "chọn lại ngân
// hàng"; gõ "agri", Enter thì chọn Agribank, lưu ra mã VBA.
func TestTrinhDuyet_SoQuy_NganHangNhanVien(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	var id int64
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		jobs, err := staff.Jobs(ctx, b.s.DB)
		if err != nil || len(jobs) == 0 {
			t.Fatalf("chức vụ: %v", err)
		}
		e, err := staff.Create(ctx, b.s.DB, u, staff.Input{Name: "Phụ xe Tám", JobID: jobs[0].ID})
		if err != nil {
			t.Fatal(err)
		}
		id = e.ID
		if err := staff.SetPrivate(ctx, b.s.DB, u, id, staff.PrivateInfo{BankName: "Ngân hàng làng"}); err != nil {
			t.Fatal(err)
		}
	})
	b.open(fmt.Sprintf("/staff/%d", id))
	q := `.staff-private [data-bank-q]`
	b.waitJS("tên cũ, chọn lại", `document.querySelector('.staff-private [data-bank-q]').value === 'Ngân hàng làng' &&
		document.querySelector('.staff-private .bank-note').textContent === 'chọn lại ngân hàng'`)
	b.run(chromedp.Click(chromedp.CSS(q)))
	b.exec(`document.querySelector('.staff-private [data-bank-q]').value = ''`)
	b.key("agri")
	b.key(kb.Enter)
	b.waitJS("chọn Agribank", `document.querySelector('.staff-private input[name=bank_name]').value === 'VBA'`)
	b.load(chromedp.Click(chromedp.CSS(`.staff-private button.primary`)))
	b.locked(func() {
		var v string
		if err := b.s.DB.QueryRow(context.Background(), `SELECT bank_name FROM employee_private WHERE employee_id = $1`, id).Scan(&v); err != nil || v != "VBA" {
			t.Errorf("đã lưu: %q %v", v, err)
		}
	})
}


// specs/009-so-quy câu chuyện 1.4 [TC-01]: Enter ở ô ngân hàng chỉ chọn ngân hàng đang sáng, không gửi biểu mẫu
// (trang không tải lại, chưa thêm tài khoản).
func TestTrinhDuyet_SoQuy_EnterChonNganHangKhongGui(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	b.open("/settings/banks")
	b.run(chromedp.Click(chromedp.CSS(`.bank-new [data-bank-q]`)))
	b.key("agri")
	b.waitJS("có Agribank", `(function () { var o = document.querySelector('.bank-new .bank-drop .o'); return o && o.dataset.code === 'VBA'; })()`)
	b.exec(`window.__conTrang = 1`)
	b.key(kb.Enter)
	time.Sleep(800 * time.Millisecond)
	if got := evalJS[string](b, `(window.__conTrang === 1 ? 'giữ trang' : 'tải lại') + ' ' + document.querySelector('.bank-new input[name=bank]').value`); got != "giữ trang VBA" {
		t.Errorf("Enter chọn ngân hàng: %q, muốn %q", got, "giữ trang VBA")
	}
}
