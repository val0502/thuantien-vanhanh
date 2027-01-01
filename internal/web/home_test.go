package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
)

// specs/010-bao-cao câu chuyện 1, T10, T11, FR-1006, FR-1010 [QT-03]: chủ thấy trang chính đầy đủ (số hôm nay, tháng
// này, biểu đồ 14 ngày, bán chạy, việc cần để ý), không còn danh sách đường dẫn tạm; thu ngân thấy bản rút gọn, không
// có chữ "lãi", không có công nợ tổng.
func TestQT10_Web_TrangChinh(t *testing.T) {
	f := newReportFx(t)
	code, body := get(f.owner, "/", nil)
	if code != http.StatusOK {
		t.Fatalf("/: %d", code)
	}
	main := mainPart(body)
	mustHave(t, "trang chính chủ", main, "Hôm nay", `href="/?k=month"`, `data-kpi="revenue"`, `data-kpi="gross"`, `data-kpi="orders"`,
		"Doanh thu, lãi gộp 14 ngày gần nhất", `<script type="application/json" data-chart>`, "Hàng bán chạy", "Quỹ lúc này", "Việc cần để ý")
	if strings.Contains(main, "trang tạm") || strings.Contains(main, `href="/catalog/export"`) {
		t.Error("còn danh sách đường dẫn tạm (FR-1010)")
	}
	_, body = get(f.owner, "/", url.Values{"k": {"month"}})
	mustHave(t, "tháng này", mainPart(body), "Lợi nhuận tạm tính", "1.000.000", `class="on"`)

	_, body = get(f.cashier, "/", nil)
	main = mainPart(body)
	mustHave(t, "trang chính thu ngân", main, "Đơn bạn bán hôm nay", "Bạn thu tiền mặt", "Bạn thu chuyển khoản", "Két theo sổ")
	if strings.Contains(strings.ToLower(main), "lãi") || strings.Contains(main, "Công nợ") || strings.Contains(main, "data-chart") {
		t.Errorf("bản rút gọn không có lãi, công nợ, biểu đồ:\n%s", main)
	}
}

// T11, câu chuyện 1.6, 1.7: sau đăng nhập có "Xem báo cáo" → Trang chính; có "Bán hàng" → /sell; có "Xem danh mục"
// → Chờ giao chỉ xem (anh Dũng chốt 28/12/2026); còn lại → Trang chính rút gọn.
func TestQT10_Web_VaoSauDangNhap(t *testing.T) {
	s, _, _ := newTestServer(t)
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, s.DB, "thukho", "mat-khau-tk-1", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET role_id = (SELECT id FROM roles WHERE name = 'Thủ kho') WHERE username = 'thukho'`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ user, pass, want string }{
		{"chu", "mat-khau-chu-1", "/"}, {"thungan", "mat-khau-tn-1", "/sell"}, {"thukho", "mat-khau-tk-1", "/deliveries"},
	} {
		anon := &client{t: t, srv: s}
		rec := anon.do("POST", "/login", url.Values{"username": {c.user}, "password": {c.pass}})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != c.want {
			t.Errorf("%s đăng nhập: %d → %q, muốn %q", c.user, rec.Code, rec.Header().Get("Location"), c.want)
		}
		if c.user == "thukho" /* bấm logo vẫn ra bản rút gọn */ {
			if _, body := get(anon, "/", nil); !strings.Contains(body, "Việc cần để ý") && !strings.Contains(body, "Chưa có việc") {
				t.Errorf("thủ kho thấy bản rút gọn:\n%s", mainPart(body))
			}
		}
	}
}

// mainPart là phần nội dung trang (bỏ thanh menu).
func mainPart(body string) string {
	if i := strings.Index(body, "<main"); i >= 0 {
		return body[i:]
	}
	return body
}
