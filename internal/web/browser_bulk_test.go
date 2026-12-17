package web

import (
	"testing"
)

// Tiêu chí 8, 9 phần giao diện (T095): chủ chọn hàng thì thanh "Đã chọn" có Ngừng kinh doanh, Xóa (nút xóa
// viền đỏ); bấm Xóa thì popup hỏi lại, đồng ý thì các hàng biến mất khỏi bảng, có lời báo, hết chọn.
// Nhân viên chọn được để xuất nhưng không thấy Ngừng, Xóa.
func TestTrinhDuyet_XoaNhieu(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(selJS)
	if !b.truthy(`P.bar().querySelector('[data-bulk="delete"]') && P.bar().querySelector('[data-bulk="discontinue"]')`) {
		t.Fatal("chủ: thanh đã chọn phải có Ngừng kinh doanh, Xóa")
	}
	b.exec(`window.__codes = P.boxes().slice(0, 2).map(function (x) { return x.closest('tr').querySelector('.code').textContent; });
		P.boxes()[0].click(); P.boxes()[1].click()`)
	b.waitJS("Đã chọn 2", `P.text() === 'Đã chọn 2 hàng'`)
	b.exec(`P.bar().querySelector('[data-bulk="delete"]').click()`)
	b.waitJS("popup hỏi lại", `document.getElementById('popup').open && document.querySelector('#popup-body').textContent.indexOf('Xóa 2 hàng?') >= 0`)
	b.exec(`document.querySelector('#popup-body button[type=submit]').click()`)
	b.waitJS("xóa xong", `!document.getElementById('popup').open && P.idle() && !P.shown()`)
	if !b.truthy(`!document.getElementById('toast').hidden && document.getElementById('toast').textContent.indexOf('Đã xóa 2 hàng') >= 0`) {
		t.Error("phải có lời báo Đã xóa 2 hàng")
	}
	if b.truthy(`[].slice.call(document.querySelectorAll('#rows .code')).some(function (c) { return __codes.indexOf(c.textContent) >= 0; })`) {
		t.Error("hàng đã xóa vẫn còn trong bảng")
	}
}

func TestTrinhDuyet_NhanVienKhongThayNgungXoa(t *testing.T) {
	b := newStaffBrowser(t)
	b.open("/products")
	b.exec(selJS)
	b.exec(`P.boxes()[0].click()`)
	b.waitJS("Đã chọn 1", `P.text() === 'Đã chọn 1 hàng'`)
	if b.truthy(`P.bar().querySelector('[data-bulk]')`) {
		t.Error("nhân viên không được thấy Ngừng kinh doanh, Xóa")
	}
	if !b.truthy(`P.bar().querySelector('a[data-export]')`) {
		t.Error("nhân viên vẫn xuất được hàng đã chọn")
	}
}
