package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// specs/010-bao-cao câu chuyện 3, FR-1004, FR-1005, T8 [QT-03]: trang Bán hàng theo…: nút xem theo, số đo, ô tìm (gõ chờ
// 300 ms), mỗi dòng bấm để chọn (đường dẫn thêm sel), dòng chọn sáng có màu, bấm lại bỏ; biểu đồ: chưa chọn → thanh
// ngang, có chọn → đường theo kỳ; theo thời gian → cột, không tìm; không khớp → báo; chọn quá 8 → báo.
func TestQT10_Web_BanHangTheo(t *testing.T) {
	f := newReportFx(t)
	code, body := get(f.owner, "/reports/by", url.Values{"theo": {"product"}})
	if code != http.StatusOK {
		t.Fatalf("/reports/by: %d", code)
	}
	sel := fmt.Sprintf("sel=%d%%3A0", f.pa)
	mustHave(t, "theo món", body, `id="rp-q"`, `form="rp-filter"`, "delay:300ms", "Tìm món hàng", "Số lượng", "SH-2X4-12", "1.000.000",
		`<input type="hidden" name="theo" value="product"`, sel, `"kind":"hbars"`, "Thời gian", "Khách", "Thầu", "Nhóm hàng", "Người bán",
		"Doanh thu", "Lãi gộp", "Số đơn", `class="on" aria-current="page">Bán hàng theo…`)

	_, body = get(f.owner, "/reports/by", url.Values{"theo": {"product"}, "sel": {fmt.Sprintf("%d:0", f.pa)}})
	mustHave(t, "chọn món", body, `class="pick on"`, `class="sw sw-0"`, `"kind":"lines"`, `<input type="hidden" name="sel" value="`+fmt.Sprintf("%d:0", f.pa))
	row := regexp.MustCompile(fmt.Sprintf(`data-key="%d" hx-get="([^"]*)"`, f.pa)).FindStringSubmatch(body)
	if row == nil || strings.Contains(row[1], "sel=") {
		t.Errorf("dòng đang chọn: bấm lại phải bỏ chọn (đường dẫn không còn sel của nó): %v", row)
	}
	// Đổi xem theo: bỏ chọn, bỏ tìm (3.7).
	dim := regexp.MustCompile(`href="(/reports/by\?[^"]*theo=customer[^"]*)"`).FindStringSubmatch(body)
	if dim == nil || strings.Contains(dim[1], "sel=") {
		t.Errorf("nút xem theo Khách phải bỏ sel: %v", dim)
	}

	_, body = get(f.owner, "/reports/by", url.Values{"theo": {"customer"}, "q": {"zzz"}})
	mustHave(t, "không khớp", body, "Không có khách nào khớp", "Khách lẻ") // dòng Cộng vẫn có; "Khách lẻ" có trong ô lọc

	_, body = get(f.owner, "/reports/by", nil)
	mustHave(t, "theo thời gian", body, `"kind":"cols"`, "Tháng 12/2026")
	if strings.Contains(body, `id="rp-q"`) || strings.Contains(body, `class="pick`) {
		t.Error("theo thời gian: không có ô tìm, không chọn dòng")
	}

	nine := url.Values{"theo": {"product"}}
	for i := 0; i < 9; i++ {
		nine.Add("sel", fmt.Sprintf("%d:%d", 1000+i, i))
	}
	if code, body := get(f.owner, "/reports/by", nine); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Chọn tối đa 8") {
		t.Errorf("chọn 9: %d", code)
	}
	if code, _ := get(f.cashier, "/reports/by", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân: %d, muốn 403", code)
	}
}
