package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/settings"
)

// settingsForm là biểu mẫu đủ 13 thiết lập với giá trị đang có, rồi đổi theo changes.
func settingsForm(t *testing.T, s *Server, changes map[string]string) url.Values {
	t.Helper()
	items, err := settings.Items(context.Background(), s.DB)
	if err != nil {
		t.Fatal(err)
	}
	f := url.Values{}
	for _, it := range items {
		f.Set(it.Key, it.Value)
	}
	for k, v := range changes {
		f.Set(k, v)
	}
	return f
}

// Tiêu chí 8.1: trang thiết lập hiện đủ thiết lập với giá trị mặc định; nhân viên xem được.
func TestUS8_AC1_TrangThietLap(t *testing.T) {
	_, owner, staff := newTestServer(t)
	for _, c := range []*client{owner, staff} {
		rec := c.do("GET", "/settings/sales", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /settings/sales: %d", rec.Code)
		}
		// Hai tab Bán hàng, Cửa hàng (đặc tả 007 câu chuyện 7.1): đủ thiết lập trên cả hai tab.
		body := rec.Body.String() + c.do("GET", "/settings/store", nil).Body.String()
		// Ba ô bank.* chuyển sang tab Tài khoản ngân hàng (specs/009-so-quy, plan mục 9).
		for _, want := range []string{"Làm tròn khách cần trả tới", "Khổ giấy in", "A4", "Tên cửa hàng"} {
			if !strings.Contains(body, want) {
				t.Errorf("trang thiết lập thiếu %q", want)
			}
		}
	}
	// Chủ có ô sửa cho mọi thiết lập.
	// Hạn mức phiếu chi ở tab Sổ quỹ (specs/009-so-quy bản vẽ 16 tab 1).
	body := owner.do("GET", "/settings/sales", nil).Body.String() + owner.do("GET", "/settings/store", nil).Body.String() +
		owner.do("GET", "/settings/cash", nil).Body.String()
	for _, k := range settings.Keys() {
		if strings.HasPrefix(k, "bank.") { // 009: thiết lập cũ, chỉ để chuyển sang tài khoản ngân hàng
			continue
		}
		if !strings.Contains(body, `name="`+k+`"`) {
			t.Errorf("trang của chủ thiếu ô %s", k)
		}
	}
	// Nhân viên xem, không có nút lưu.
	if strings.Contains(staff.do("GET", "/settings/sales", nil).Body.String(), "Lưu thiết lập") {
		t.Error("nhân viên không được có nút lưu")
	}
	// Từ trang chính tới thiết lập bán hàng: ⚙ → Thiết lập cửa hàng → tab Bán hàng. 010 FR-1010 bỏ trang chính tạm
	// (danh sách đường dẫn) nên không còn link thẳng trên trang chính.
	if !strings.Contains(owner.do("GET", "/", nil).Body.String(), `href="/settings/store"`) {
		t.Error("trang chính (menu ⚙) thiếu link Thiết lập cửa hàng")
	}
	if !strings.Contains(owner.do("GET", "/settings/store", nil).Body.String(), `href="/settings/sales"`) {
		t.Error("Thiết lập cửa hàng thiếu tab Bán hàng")
	}
}

// Tiêu chí 8.2: chủ đổi bước làm tròn thành 1.000 thì đọc ra 1.000 và có nhật ký.
func TestUS8_AC2_ChuDoiThietLap(t *testing.T) {
	s, owner, _ := newTestServer(t)
	rec := owner.do("POST", "/settings/sales", settingsForm(t, s, map[string]string{settings.KeyRoundingStep: "1.000"}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body.String())
	}
	cfg, err := settings.Sales(context.Background(), s.DB)
	if err != nil || cfg.RoundingStep != 1000 {
		t.Fatalf("bước làm tròn = %v, %v; muốn 1000", cfg, err)
	}
	var n int
	s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'setting' AND field = $1`, settings.KeyRoundingStep).Scan(&n)
	if n != 1 {
		t.Errorf("nhật ký đổi thiết lập: %d dòng, muốn 1 (chỉ ghi thiết lập có đổi)", n)
	}
	var all int
	s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'setting'`).Scan(&all)
	if all != 1 {
		t.Errorf("gửi cả biểu mẫu mà chỉ đổi một ô: %d dòng nhật ký, muốn 1", all)
	}
}

// Giá trị sai: 422, báo lỗi đúng ô, không đổi thiết lập nào (kể cả ô đúng gửi cùng).
func TestUS8_GiaTriSaiKhongDoiGi(t *testing.T) {
	s, owner, _ := newTestServer(t)
	rec := owner.do("POST", "/settings/sales", settingsForm(t, s, map[string]string{
		settings.KeyPaper: "A5", settings.KeyRoundingStep: "7"}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("giá trị sai: %d, muốn 422", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "chỉ được 1, 100, 500 hoặc 1.000 đồng") {
		t.Errorf("thiếu lời báo lỗi ô bước làm tròn")
	}
	if !strings.Contains(rec.Body.String(), `value="7"`) {
		t.Errorf("phải giữ chữ đã gõ trong ô lỗi")
	}
	cfg, _ := settings.Sales(context.Background(), s.DB)
	if cfg.Paper != settings.PaperA4 || cfg.RoundingStep != 1 {
		t.Errorf("thiết lập bị đổi dù có ô sai: %+v", cfg)
	}
}

// Tiêu chí 8.3: nhân viên gửi thẳng POST: 403, không đổi gì.
func TestUS8_AC3_NhanVienGuiThang(t *testing.T) {
	s, _, staff := newTestServer(t)
	logs := auditRows(t, s)
	for _, h := range [][]string{nil, hx} {
		rec := staff.do("POST", "/settings/sales", settingsForm(t, s, map[string]string{settings.KeyStaffBelowFlr: "true"}), h...)
		if rec.Code != http.StatusForbidden {
			t.Errorf("nhân viên POST (htmx %v): %d, muốn 403", h != nil, rec.Code)
		}
	}
	cfg, _ := settings.Sales(context.Background(), s.DB)
	if cfg.StaffBelowFloor || auditRows(t, s) != logs {
		t.Error("nhân viên đổi được thiết lập")
	}
}
