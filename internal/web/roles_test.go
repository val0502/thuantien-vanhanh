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

// specs/007-tai-khoan-phan-quyen câu chuyện 2 [QT-01]: trang Vai trò và quyền, bảng quyền của một tài khoản; ô mờ và
// máy chủ chặn theo đề xuất 17.

// permInput tìm thẻ input của quyền perm (value) trong trang: radio name="o-<perm>" value=state, hay checkbox
// name="perm" value=perm.
func permInput(body, name, value string) string {
	re := regexp.MustCompile(`<input[^>]*name="` + regexp.QuoteMeta(name) + `"[^>]*value="` + regexp.QuoteMeta(value) + `"[^>]*>`)
	return re.FindString(body)
}

func effective(t *testing.T, s *Server, username string) *auth.User {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE username = $1`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	u, err := auth.UserByID(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// 2.1, 2.2, 2.3: danh sách vai trò, + Vai trò, ô tick lưu ngay, Giám đốc không sửa được, xóa khi còn tài khoản bị chặn.
func TestQT2_Web_VaiTro(t *testing.T) {
	s, owner, _ := newTestServer(t)
	code, body := get(owner, "/roles", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /roles: %d", code)
	}
	// 22 quyền từ 010 (thêm "Xem báo cáo"): Thu ngân có 3/22.
	tn := roleIDWeb(t, s, "Thu ngân")
	for _, want := range []string{"Giám đốc", "luôn đủ mọi quyền", "Thu ngân", "3/22", `href="/roles/` + tn + `"`, "+ Vai trò"} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Vai trò thiếu %q", want)
		}
	}
	if rec := owner.do("POST", "/roles", url.Values{"name": {"THU NGÂN"}, "copy": {"0"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "đã có") || !strings.Contains(rec.Body.String(), "data-acc-open") {
		t.Errorf("+ Vai trò trùng tên: %d", rec.Code)
	}
	rec := owner.do("POST", "/roles", url.Values{"name": {"Kế toán"}, "copy": {tn}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/roles/") {
		t.Fatalf("+ Vai trò: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	kt := strings.TrimPrefix(rec.Header().Get("Location"), "/roles/")
	_, body = get(owner, "/roles/"+kt, nil)
	if in := permInput(body, "perm", "sell"); !strings.Contains(in, "checked") || strings.Contains(in, "disabled") {
		t.Errorf("Kế toán chép quyền Bán hàng: %s", in)
	}
	rec = owner.do("POST", "/roles/"+kt+"/perms", url.Values{"perm": {"count"}, "on": {"1"}}, "HX-Request", "true")
	if rec.Code != http.StatusOK || !strings.Contains(permInput(rec.Body.String(), "perm", "count"), "checked") {
		t.Errorf("tick Lập phiếu kiểm: %d", rec.Code)
	}
	if rec := owner.do("POST", "/roles/"+kt+"/rename", url.Values{"name": {"Kế toán trưởng"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("đổi tên: %d", rec.Code)
	}
	_, body = get(owner, "/roles/"+roleIDWeb(t, s, "Giám đốc"), nil)
	if in := permInput(body, "perm", "view_cost"); !strings.Contains(in, "checked") || !strings.Contains(in, "disabled") {
		t.Errorf("Giám đốc: ô phải tick sẵn và mờ: %s", in)
	}
	if strings.Contains(body, "Xóa vai trò") {
		t.Error("Giám đốc không có nút Xóa vai trò")
	}
	if rec := owner.do("POST", "/roles/"+roleIDWeb(t, s, "Giám đốc")+"/perms", url.Values{"perm": {"view_cost"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("sửa quyền Giám đốc gọi thẳng: %d", rec.Code)
	}
	_, body = get(owner, "/roles/"+tn, nil)
	if !regexp.MustCompile(`<button[^>]*disabled[^>]*>Xóa vai trò</button>`).MatchString(body) {
		t.Error("Thu ngân còn tài khoản: nút Xóa vai trò phải mờ")
	}
	if rec := owner.do("POST", "/roles/"+tn+"/delete", url.Values{}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "còn") {
		t.Errorf("xóa vai trò còn tài khoản: %d", rec.Code)
	}
	if rec := owner.do("POST", "/roles/"+kt+"/delete", url.Values{}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/roles" {
		t.Errorf("xóa vai trò: %d", rec.Code)
	}
}

// 2.4, 2.5, 2.6: bảng quyền của tài khoản: cột vai trò, Theo vai trò / Bật riêng / Tắt riêng, kết quả; dòng quyền
// riêng tô nền; Trả về quyền của vai trò; đổi vai trò hỏi xác nhận khi có quyền riêng.
func TestQT2_Web_QuyenRieng(t *testing.T) {
	s, owner, _ := newTestServer(t)
	id := accountID(t, s, "thungan")
	_, body := get(owner, "/accounts/"+id, nil)
	if in := permInput(body, "o-view_cost", "role"); !strings.Contains(in, "checked") {
		t.Errorf("Xem giá vốn ban đầu Theo vai trò: %s", in)
	}
	if strings.Contains(body, "Trả về quyền của vai trò") {
		t.Error("chưa có quyền riêng thì không có nút Trả về quyền của vai trò")
	}
	rec := owner.do("POST", "/accounts/"+id+"/perms", url.Values{"perm": {"view_cost"}, "state": {"on"}}, "HX-Request", "true")
	if rec.Code != http.StatusOK {
		t.Fatalf("bật riêng: %d %s", rec.Code, rec.Body.String())
	}
	b := rec.Body.String()
	if !strings.Contains(permInput(b, "o-view_cost", "on"), "checked") || !regexp.MustCompile(`<tr class="ovr"[^>]*data-perm="view_cost"`).MatchString(b) {
		t.Error("bật riêng: ô Bật riêng tick, dòng tô nền")
	}
	if !auth.Can(effective(t, s, "thungan"), auth.PermViewCost) {
		t.Error("thungan phải có Xem giá vốn")
	}
	_, body = get(owner, "/accounts/"+id, nil)
	if !strings.Contains(body, "Trả về quyền của vai trò") || !strings.Contains(body, `data-overrides="1"`) {
		t.Error("có quyền riêng: nút Trả về, ô vai trò biết số quyền riêng để hỏi xác nhận")
	}
	if rec := owner.do("POST", "/accounts/"+id+"/reset-perms", url.Values{}); rec.Code != http.StatusSeeOther {
		t.Errorf("Trả về quyền của vai trò: %d", rec.Code)
	}
	if auth.Can(effective(t, s, "thungan"), auth.PermViewCost) {
		t.Error("Trả về quyền của vai trò: mất Xem giá vốn")
	}
	if rec := owner.do("POST", "/accounts/"+id+"/role", url.Values{"role": {roleIDWeb(t, s, "Thủ kho")}}); rec.Code != http.StatusSeeOther {
		t.Errorf("đổi vai trò: %d", rec.Code)
	}
	if u := effective(t, s, "thungan"); u.Role != auth.RoleStorekeeper {
		t.Errorf("vai trò sau đổi: %s", u.Role)
	}
}

// 2.7, đề xuất 17: Quản trị hệ thống thấy ô mờ ở quyền mình không có, vai trò Giám đốc; máy chủ cũng chặn; trang tài
// khoản của chính mình, vai trò của chính mình mờ hết.
func TestQT2_Web_OMo(t *testing.T) {
	s, _, _ := newTestServer(t)
	admin := loginRole(t, s, "quantri", auth.RoleSysAdmin)
	id := accountID(t, s, "thungan")
	_, body := get(admin, "/accounts/"+id, nil)
	if in := permInput(body, "o-view_cost", "on"); !strings.Contains(in, "disabled") {
		t.Errorf("Bật riêng Xem giá vốn phải mờ: %s", in)
	}
	if in := permInput(body, "o-view_cost", "off"); strings.Contains(in, "disabled") {
		t.Errorf("Tắt riêng (bớt quyền) không mờ: %s", in)
	}
	if in := permInput(body, "o-view_audit", "on"); strings.Contains(in, "disabled") {
		t.Errorf("Bật riêng Xem nhật ký (người làm có) không mờ: %s", in)
	}
	for _, r := range []string{"Giám đốc", "Quản lý"} {
		if !regexp.MustCompile(`<option value="` + roleIDWeb(t, s, r) + `"[^>]*disabled`).MatchString(body) {
			t.Errorf("vai trò %s phải mờ", r)
		}
	}
	if rec := admin.do("POST", "/accounts/"+id+"/perms", url.Values{"perm": {"view_cost"}, "state": {"on"}}, "HX-Request", "true"); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Xem giá vốn") {
		t.Errorf("gọi thẳng bật riêng Xem giá vốn: %d", rec.Code)
	}
	if rec := admin.do("POST", "/accounts/"+id+"/role", url.Values{"role": {roleIDWeb(t, s, "Giám đốc")}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("gọi thẳng gán Giám đốc: %d", rec.Code)
	}
	if auth.Can(effective(t, s, "thungan"), auth.PermViewCost) || effective(t, s, "thungan").Director {
		t.Error("lần bị chặn không được đổi quyền")
	}
	_, body = get(admin, "/accounts/"+accountID(t, s, "quantri"), nil)
	if in := permInput(body, "o-sell", "on"); !strings.Contains(in, "disabled") || !regexp.MustCompile(`<select[^>]*name="role"[^>]*disabled`).MatchString(body) {
		t.Error("trang tài khoản của mình: ô quyền, ô vai trò mờ")
	}
	_, body = get(admin, "/roles/"+roleIDWeb(t, s, "Thu ngân"), nil)
	if in := permInput(body, "perm", "view_cost"); !strings.Contains(in, "disabled") {
		t.Errorf("vai trò Thu ngân: ô Xem giá vốn phải mờ với Quản trị: %s", in)
	}
	if in := permInput(body, "perm", "sell"); strings.Contains(in, "disabled") {
		t.Errorf("vai trò Thu ngân: bỏ tick Bán hàng (bớt quyền) không mờ: %s", in)
	}
	_, body = get(admin, "/roles/"+roleIDWeb(t, s, "Quản trị hệ thống"), nil)
	if in := permInput(body, "perm", "view"); !strings.Contains(in, "disabled") {
		t.Errorf("vai trò của chính mình phải mờ: %s", in)
	}
}
