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

// rawTripWeb ghi thẳng một hóa đơn có giao và một chuyến Chờ soạn có tài xế driver (004).
func rawTripWeb(t *testing.T, s *Server, code, driver string) string {
	t.Helper()
	ctx := context.Background()
	var trip string
	if err := s.DB.QueryRow(ctx, `WITH o AS (INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due) VALUES ($1, (SELECT id FROM users WHERE username = 'chu'), (SELECT id FROM price_lists WHERE code = 'retail'),
		100000, 100, 'down', 0, 100000) RETURNING id), d AS (INSERT INTO deliveries (order_id, method, address, phone, ship_date)
		SELECT id, 'own', 'Ấp 3', '0900', '2026-12-27' FROM o RETURNING order_id)
		INSERT INTO delivery_trips (order_id, driver_id) SELECT order_id, $2::bigint FROM d RETURNING id::text`, code, driver).Scan(&trip); err != nil {
		t.Fatal(err)
	}
	return trip
}

// specs/007-tai-khoan-phan-quyen câu chuyện 5 [NS-01]: khung Ngưng làm việc, việc dở, người thay, làm lại.
func TestQT5_Web_NgungLam(t *testing.T) {
	s, owner, cashier := newTestServer(t)
	mgr := loginRole(t, s, "quanly", auth.RoleManager)
	sau := newStaffWeb(t, mgr, s, "Tài xế Sáu", "Tài xế")
	tam := newStaffWeb(t, mgr, s, "Tài xế Tám", "Tài xế")
	trip := rawTripWeb(t, s, "BH800001", sau)

	if code, _ := get(cashier, "/staff/"+sau+"/stop", nil); code != http.StatusForbidden {
		t.Errorf("Thu ngân mở khung: %d", code)
	}
	code, body := get(mgr, "/staff/"+sau+"/stop", nil)
	if code != http.StatusOK {
		t.Fatalf("GET stop: %d", code)
	}
	for _, want := range []string{"Ngưng làm việc", "Việc đang dở", "Chuyến BH800001", "Tài xế", `name="left_on"`, "bỏ khỏi ô chọn"} {
		if !strings.Contains(body, want) {
			t.Errorf("khung thiếu %q", want)
		}
	}
	sel := regexp.MustCompile(`(?s)<select name="w-trip_driver:` + trip + `".*?</select>`).FindString(body)
	if !strings.Contains(sel, `value="`+tam+`"`) || strings.Contains(sel, `value="`+sau+`"`) || !strings.Contains(sel, `value="0"`) {
		t.Errorf("ô người thay: %s", sel)
	}
	version := regexp.MustCompile(`name="version" value="([^"]*)"`).FindStringSubmatch(body)
	if version == nil {
		t.Fatal("khung thiếu phiên bản")
	}
	if c, _ := get(mgr, "/staff/"+tam+"/stop", nil); c != http.StatusOK {
		t.Fatal(c)
	} else if _, b := get(mgr, "/staff/"+tam+"/stop", nil); strings.Contains(b, "Việc đang dở") {
		t.Error("không có việc dở thì không hiện bảng")
	}

	form := url.Values{"version": {"cu"}, "left_on": {"2026-12-26"}, "w-trip_driver:" + trip: {tam}}
	if rec := mgr.do("POST", "/staff/"+sau+"/stop", form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "vừa đổi") {
		t.Errorf("phiên bản cũ: %d", rec.Code)
	}
	form.Set("version", version[1])
	form.Set("left_on", "31/02/2026")
	if rec := mgr.do("POST", "/staff/"+sau+"/stop", form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Ngày không đúng") {
		t.Errorf("ngày sai: %d", rec.Code)
	}
	form.Set("left_on", "2026-12-26")
	if rec := mgr.do("POST", "/staff/"+sau+"/stop", form); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/staff/"+sau {
		t.Fatalf("ngưng: %d %s", rec.Code, rec.Body.String())
	}
	var drv string
	if err := s.DB.QueryRow(context.Background(), `SELECT driver_id::text FROM delivery_trips WHERE id = $1`, trip).Scan(&drv); err != nil || drv != tam {
		t.Errorf("chuyến chuyển cho Tám: %s %v", drv, err)
	}
	_, body = get(mgr, "/staff/"+sau, nil)
	if !strings.Contains(body, "nghỉ từ 26/12/2026") || !strings.Contains(body, `action="/staff/`+sau+`/rejoin"`) || strings.Contains(body, `href="/staff/`+sau+`/stop"`) {
		t.Error("hồ sơ người đã nghỉ: phải ghi nghỉ từ, có Làm lại, không có Ngưng làm việc")
	}
	if _, b := get(mgr, "/staff?tab=off", nil); !strings.Contains(b, "Tài xế Sáu") || !strings.Contains(b, "26/12/2026") {
		t.Error("tab Đã nghỉ thiếu người vừa nghỉ")
	}
	if rec := mgr.do("POST", "/staff/"+sau+"/rejoin", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("làm lại: %d", rec.Code)
	}
	if _, b := get(mgr, "/staff/"+sau, nil); !strings.Contains(b, "đang làm") || !strings.Contains(b, `href="/staff/`+sau+`/stop"`) {
		t.Error("làm lại: hồ sơ về Đang làm")
	}
	if rec := cashier.do("POST", "/staff/"+sau+"/rejoin", nil); rec.Code != http.StatusForbidden {
		t.Errorf("Thu ngân làm lại: %d", rec.Code)
	}

	// 5.6: không ngưng chính mình.
	me := newStaffWeb(t, owner, s, "Chủ", "Giám đốc")
	if _, err := s.DB.Exec(context.Background(), `UPDATE users SET employee_id = $1 WHERE username = 'chu'`, me); err != nil {
		t.Fatal(err)
	}
	_, body = get(owner, "/staff/"+me+"/stop", nil)
	if !strings.Contains(body, "chính mình") || strings.Contains(body, `action="/staff/`+me+`/stop"`) {
		t.Error("khung ngưng chính mình: báo, không có nút xác nhận")
	}
}
