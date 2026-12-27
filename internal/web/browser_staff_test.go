package web

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

// T015: hồ sơ nhân viên trên trình duyệt (specs/007-tai-khoan-phan-quyen câu chuyện 4) [NS-01]: Giám đốc thêm nhân
// viên Tài xế bằng khung + Nhân viên; người đó có trong ô chọn Tài xế của Chờ giao; Giám đốc sửa số tài khoản ngân
// hàng, nhật ký ghi "đã đổi"; Quản lý mở hồ sơ không có khối Giấy tờ, ngân hàng.
func TestTrinhDuyet_NhanVien_HoSo(t *testing.T) {
	b := newBrowser(t, 1366, 900, false, false)
	b.open("/staff")
	b.run(chromedp.Click(chromedp.CSS(`[data-acc-new]`)))
	b.waitJS("khung thêm mở", `document.getElementById('acc-new').open`)
	b.run(chromedp.SendKeys(chromedp.CSS(`#acc-new input[name=name]`), "Tài xế Mười"))
	b.exec(`var s = document.querySelector('#acc-new select[name=job]'); s.value = [].find.call(s.options, function (o) { return o.textContent === 'Tài xế'; }).value`)
	b.load(chromedp.Click(chromedp.CSS(`#acc-new .dlg-foot .btn.primary`)))
	b.waitJS("hồ sơ mới", `document.querySelector('h1').textContent.indexOf('Tài xế Mười') > 0 && location.pathname.indexOf('/staff/') === 0`)
	var id int64
	b.locked(func() {
		people, err := delivery.Couriers(context.Background(), b.s.DB, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range people {
			if p.Name == "Tài xế Mười" {
				id = p.ID
			}
		}
	})
	if id == 0 {
		t.Fatal("nhân viên mới phải có trong ô chọn Tài xế của Chờ giao")
	}

	b.run(chromedp.SendKeys(chromedp.CSS(`input[name=bank_account]`), "0001112223"))
	b.load(chromedp.Click(chromedp.CSS(`form[action$="/private"] button`)))
	b.waitJS("đã lưu", `document.querySelector('.pn-saved') !== null && document.querySelector('input[name=bank_account]').value === '0001112223'`)
	b.locked(func() {
		var n int
		if err := b.s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1
			AND field = 'bank_account' AND new_value->>'text' = 'đã đổi' AND old_value IS NULL`, id).Scan(&n); err != nil || n != 1 {
			t.Errorf("nhật ký số tài khoản: %d %v", n, err)
		}
		mgr := loginRole(t, b.s, "quanly", auth.RoleManager)
		if _, body := get(mgr, "/staff/"+id64(id), nil); strings.Contains(body, `name="bank_account"`) || strings.Contains(body, "0001112223") {
			t.Error("Quản lý không được có khối Giấy tờ, ngân hàng")
		}
	})
}
