package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// specs/010-bao-cao câu chuyện 4.1–4.3 [QT-03]: trang Chi phí: bảng theo loại (số phiếu, tiền, tỷ lệ), chi phí so doanh
// thu, thanh ngang; bấm loại mở sổ quỹ lọc loại đó trong khoảng ngày; ô lọc khách không áp (có ghi).
func TestQT10_Web_ChiPhi(t *testing.T) {
	f := newReportFx(t)
	code, body := get(f.owner, "/reports/expenses", nil)
	if code != http.StatusOK {
		t.Fatalf("/reports/expenses: %d", code)
	}
	mustHave(t, "chi phí", body, "Xăng", "150.000", "100,0%", "Chi phí so doanh thu", "15,0%", `"kind":"hbars"`,
		`href="/cash?from=2026-12-01&amp;kind=cat%3A`, `class="on" aria-current="page">Chi phí`)
	_, body = get(f.owner, "/reports/expenses", url.Values{"kh": {"le"}})
	mustHave(t, "lọc khách", body, "không áp cho chi phí")
	if code, _ := get(f.cashier, "/reports/expenses", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân: %d", code)
	}
}

// specs/010-bao-cao câu chuyện 5 [QT-03]: báo cáo Sổ quỹ (chọn quỹ, thu chi mỗi ngày, tồn cuối ngày, bấm ngày mở sổ quỹ
// ngày đó) và Công nợ theo tuổi (theo khách, thầu, nhà cung cấp; nhãn quá 90 ngày).
func TestQT10_Web_SoQuyCongNo(t *testing.T) {
	f := newReportFx(t)
	code, body := get(f.owner, "/reports/cash", url.Values{"from": {"2026-12-10"}, "to": {"2026-12-11"}})
	if code != http.StatusOK {
		t.Fatalf("/reports/cash: %d", code)
	}
	mustHave(t, "sổ quỹ", body, "Tất cả các quỹ", "1.000.000", "150.000", "850.000", `"kind":"cols"`, `"kind":"lines"`,
		`href="/cash?from=2026-12-10&amp;fund=cash&amp;to=2026-12-10"`, `name="quy"`)
	if code, body := get(f.owner, "/reports/cash", url.Values{"from": {"2026-01-01"}, "to": {"2026-12-11"}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "tối đa 93 ngày") {
		t.Errorf("quá 93 ngày: %d", code)
	}
	code, body = get(f.owner, "/reports/debts", nil)
	if code != http.StatusOK {
		t.Fatalf("/reports/debts: %d", code)
	}
	mustHave(t, "công nợ", body, "0–30 ngày", "31–60 ngày", "61–90 ngày", "Trên 90 ngày", "Khách", "Thầu", "Nhà cung cấp")
	if code, _ := get(f.cashier, "/reports/debts", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân: %d", code)
	}
}

// Review 010 [QT-03]: người xem báo cáo thiếu "Quản lý quỹ" chỉ thấy câu cần quyền, kể cả khi ô lọc sai: trang trả
// 200 (không 422 với câu báo lỗi bị che), file Excel bị chặn bằng câu cần quyền.
func TestQT10_Web_SoQuy_CanQuyenTruocLoiLoc(t *testing.T) {
	f := newReportFx(t)
	if _, err := f.s.DB.Exec(context.Background(), `INSERT INTO roles (name) VALUES ('Chỉ xem báo cáo');
		INSERT INTO role_perms (role_id, perm) SELECT id, 'view_reports' FROM roles WHERE name = 'Chỉ xem báo cáo'`); err != nil {
		t.Fatal(err)
	}
	viewer := loginRole(t, f.s, "xembaocao", "Chỉ xem báo cáo")
	bad := url.Values{"from": {"2026-12-11"}, "to": {"2026-12-10"}}
	code, body := get(viewer, "/reports/cash", bad)
	if code != http.StatusOK || !strings.Contains(body, "Quản lý quỹ") || strings.Contains(body, "Đến ngày trước từ ngày") {
		t.Errorf("ô lọc sai, thiếu quyền: %d, muốn 200 chỉ có câu cần quyền", code)
	}
	bad.Set("format", "xlsx")
	if code, body := get(viewer, "/reports/cash", bad); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Quản lý quỹ") {
		t.Errorf("xuất Excel thiếu quyền: %d %q", code, body)
	}
}
