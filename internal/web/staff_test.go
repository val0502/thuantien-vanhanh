package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/auth"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 4 [NS-01]: trang Nhân viên, hồ sơ ba khối, khối tài khoản.

func jobIDWeb(t *testing.T, s *Server, name string) string {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM jobs WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id64(id)
}

func newStaffWeb(t *testing.T, c *client, s *Server, name, job string) string {
	t.Helper()
	rec := c.do("POST", "/staff", url.Values{"name": {name}, "job": {jobIDWeb(t, s, job)}, "phone": {"0900000001"}, "joined_on": {"2026-01-05"}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/staff/") {
		t.Fatalf("thêm nhân viên %s: %d %s", name, rec.Code, rec.Body.String())
	}
	return strings.TrimPrefix(rec.Header().Get("Location"), "/staff/")
}

// 4.1, 4.2: menu Nhân sự → Nhân viên; tab Đang làm / Đã nghỉ; + Nhân viên: lỗi báo từng ô, giữ chữ đã gõ.
func TestQT4_Web_DanhSachVaTao(t *testing.T) {
	s, _, cashier := newTestServer(t)
	mgr := loginRole(t, s, "quanly", auth.RoleManager)
	code, body := get(mgr, "/staff", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /staff: %d", code)
	}
	for _, want := range []string{"+ Nhân viên", `href="/staff?tab=off"`, "Đang làm", `href="/staff"`} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Nhân viên thiếu %q", want)
		}
	}
	if _, b := get(cashier, "/sell", nil); strings.Contains(b, `href="/staff"`) {
		t.Error("Thu ngân không có menu Nhân viên")
	}
	rec := mgr.do("POST", "/staff", url.Values{"name": {" "}, "phone": {"0900"}, "joined_on": {"31/02/2026"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("thêm sai: %d", rec.Code)
	}
	for _, want := range []string{"Ghi họ tên", "Chọn chức vụ", "Ngày không đúng", `value="0900"`, "data-acc-open"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("lỗi thêm nhân viên thiếu %q", want)
		}
	}
	id := newStaffWeb(t, mgr, s, "Tài xế Sáu", "Tài xế")
	code, body = get(mgr, "/staff/"+id, nil)
	if code != http.StatusOK || !regexp.MustCompile(`NV\d{3,} · Tài xế Sáu`).MatchString(body) || !strings.Contains(body, `value="2026-01-05"`) {
		t.Errorf("hồ sơ mới: %d", code)
	}
	_, body = get(mgr, "/staff", nil)
	if !strings.Contains(body, "Tài xế Sáu") || !strings.Contains(body, "05/01/2026") || !strings.Contains(body, "chưa có") {
		t.Error("danh sách thiếu nhân viên mới (ngày vào làm, tài khoản chưa có)")
	}
	// Sửa hồ sơ: lưu, ô ngày sai thì báo.
	form := url.Values{"name": {"Tài xế Sáu"}, "job": {jobIDWeb(t, s, "Phụ xe")}, "phone": {"0900000002"}, "contract_kind": {"official"},
		"contract_from": {"2026-02-01"}, "contract_to": {"2026-01-01"}}
	if rec := mgr.do("POST", "/staff/"+id, form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "sau ngày bắt đầu") {
		t.Errorf("sửa hợp đồng ngược ngày: %d", rec.Code)
	}
	form.Set("contract_to", "")
	if rec := mgr.do("POST", "/staff/"+id, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("sửa hồ sơ: %d %s", rec.Code, rec.Body.String())
	}
	if _, body = get(mgr, "/staff/"+id, nil); !strings.Contains(body, `value="0900000002"`) {
		t.Error("sửa hồ sơ chưa lưu số điện thoại")
	}
	// Chức vụ mới.
	if rec := mgr.do("POST", "/jobs", url.Values{"name": {"Bốc xếp"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("thêm chức vụ: %d", rec.Code)
	}
	if _, body = get(mgr, "/staff", nil); !strings.Contains(body, "Bốc xếp") {
		t.Error("chức vụ mới phải có trên trang Nhân viên")
	}
}

// 4.3, 4.4: Quản lý không có khối Giấy tờ, ngân hàng trong HTML; gửi thẳng ô riêng không đổi gì. Giám đốc thấy, sửa.
func TestQT4_Web_KhoiRieng(t *testing.T) {
	s, owner, _ := newTestServer(t)
	mgr := loginRole(t, s, "quanly", auth.RoleManager)
	id := newStaffWeb(t, owner, s, "Thu ngân Bảy", "Thu ngân")
	if rec := owner.do("POST", "/staff/"+id+"/private", url.Values{"id_no": {"000000000001"}, "bank_account": {"0001112223"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("Giám đốc lưu khối riêng: %d %s", rec.Code, rec.Body.String())
	}
	_, body := get(owner, "/staff/"+id, nil)
	if !strings.Contains(body, `value="000000000001"`) || !strings.Contains(body, "Giấy tờ, ngân hàng") {
		t.Error("Giám đốc phải thấy khối riêng")
	}
	_, body = get(mgr, "/staff/"+id, nil)
	for _, no := range []string{"000000000001", "0001112223", `name="id_no"`, `action="/staff/` + id + `/private"`} {
		if strings.Contains(body, no) {
			t.Errorf("Quản lý thấy %s", no)
		}
	}
	if !strings.Contains(body, "cần quyền Xem hồ sơ riêng") {
		t.Error("Quản lý: phải có lời báo khối riêng ẩn")
	}
	if rec := mgr.do("POST", "/staff/"+id+"/private", url.Values{"id_no": {"999"}}); rec.Code != http.StatusForbidden {
		t.Errorf("Quản lý gửi thẳng khối riêng: %d", rec.Code)
	}
	if rec := mgr.do("POST", "/staff/"+id, url.Values{"name": {"Thu ngân Bảy"}, "job": {jobIDWeb(t, s, "Thu ngân")}, "id_no": {"999"},
		"bank_account": {"999"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("Quản lý lưu hồ sơ: %d", rec.Code)
	}
	var idNo, acct string
	if err := s.DB.QueryRow(context.Background(), `SELECT id_no, bank_account FROM employee_private WHERE employee_id = $1`, id).Scan(&idNo, &acct); err != nil ||
		idNo != "000000000001" || acct != "0001112223" {
		t.Errorf("khối riêng bị đổi: %q %q %v", idNo, acct, err)
	}
	var views int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'view'`, id).Scan(&views); err != nil || views != 1 {
		t.Errorf("nhật ký xem: %d %v (Giám đốc mở 1 lần, Quản lý không tính)", views, err)
	}
}

// 4.5: khối Tài khoản đăng nhập: chưa có thì nút Tạo tài khoản (gợi ý vai trò theo chức vụ); có thì Mở tài khoản;
// không có Sửa phân quyền thì không có nút.
func TestQT4_Web_KhoiTaiKhoan(t *testing.T) {
	s, owner, _ := newTestServer(t)
	mgr := loginRole(t, s, "quanly", auth.RoleManager)
	id := newStaffWeb(t, owner, s, "Thủ kho Chín", "Thủ kho")
	_, body := get(owner, "/staff/"+id, nil)
	if !strings.Contains(body, `href="/accounts?employee=`+id+`"`) {
		t.Fatal("chưa có tài khoản: phải có nút Tạo tài khoản")
	}
	_, body = get(owner, "/accounts?employee="+id, nil)
	if !regexp.MustCompile(`<option value="`+id+`"[^>]*selected`).MatchString(body) ||
		!regexp.MustCompile(`<option value="`+roleIDWeb(t, s, "Thủ kho")+`" selected>Thủ kho`).MatchString(body) || !strings.Contains(body, "data-acc-open") {
		t.Error("tạo tài khoản từ hồ sơ: khung mở sẵn, chọn sẵn nhân viên, gợi ý vai trò Thủ kho")
	}
	owner.do("POST", "/accounts", url.Values{"username": {"chin"}, "password": {"tam-thoi-123"}, "role": {roleIDWeb(t, s, "Thủ kho")}, "employee": {id}})
	_, body = get(owner, "/staff/"+id, nil)
	if !strings.Contains(body, `href="/accounts/`+accountID(t, s, "chin")+`"`) || !strings.Contains(body, "chin") {
		t.Error("có tài khoản: phải có Mở tài khoản")
	}
	_, body = get(mgr, "/staff/"+id, nil)
	if strings.Contains(body, `href="/accounts/`) || !strings.Contains(body, "chin") || !strings.Contains(body, "cần quyền Sửa phân quyền") {
		t.Error("Quản lý: thấy tên tài khoản, không có nút Mở tài khoản")
	}
}
