package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/delivery"
)

// Câu chuyện 4 trên web: trang /settings/delivery (bản vẽ 9 tab C) chỉ chủ sửa (FR-209) [GH-03]. Từ 0.8.0 trang chỉ
// còn xe; người đi giao thêm, sửa ở Nhân sự → Nhân viên (đặc tả 007 câu chuyện 4.7, anh Dũng chốt 27/12/2026).
func TestGH4_Web_BangXeNguoi(t *testing.T) {
	s, owner, staff := newTestServer(t)
	ctx := context.Background()
	// 4.5: nhân viên không mở trang, không gửi thẳng được vào route nào.
	if rec := staff.do("GET", "/settings/delivery", nil); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên mở trang: %d", rec.Code)
	}
	for _, p := range []string{"/settings/vehicles", "/settings/vehicles/1", "/settings/vehicles/1/delete"} {
		if rec := staff.do("POST", p, url.Values{"plate": {"67C-1"}, "name": {"X"}, "active": {"1"}}); rec.Code != http.StatusForbidden {
			t.Errorf("nhân viên POST %s: %d", p, rec.Code)
		}
	}
	if vs, _ := delivery.Vehicles(ctx, s.DB, false); len(vs) != 0 {
		t.Fatalf("nhân viên đã thêm được xe: %+v", vs)
	}

	// Chủ thêm xe, người; trùng biển số báo lỗi, giữ chữ đã gõ.
	if rec := owner.do("POST", "/settings/vehicles", url.Values{"plate": {"67C-123.45"}, "name": {"Xe tải nhỏ"}, "active": {"1"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thêm xe: %d %s", rec.Code, rec.Body.String())
	}
	rec := owner.do("POST", "/settings/vehicles", url.Values{"plate": {"67c-123.45"}, "name": {"Xe ben"}, "active": {"1"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Biển số 67c-123.45 đã có") || !strings.Contains(rec.Body.String(), `value="Xe ben"`) {
		t.Errorf("trùng biển số: %d, có lời báo và chữ đã gõ? %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"/settings/couriers", "/settings/couriers/1", "/settings/couriers/1/delete"} {
		if rec := owner.do("POST", p, url.Values{"name": {"Tài"}, "phone": {"0900 100 001"}, "active": {"1"}}); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: %d (đường dẫn thêm người đã bỏ)", p, rec.Code)
		}
	}
	vs, _ := delivery.Vehicles(ctx, s.DB, false)
	cs, _ := delivery.Couriers(ctx, s.DB, false)
	if len(vs) != 1 || len(cs) != 0 {
		t.Fatalf("xe %+v, người %+v", vs, cs)
	}
	// Ngưng dùng: bỏ tick "còn dùng".
	if rec := owner.do("POST", "/settings/vehicles/"+itoa(vs[0].ID), url.Values{"plate": {"67C-123.45"}, "name": {"Xe tải nhỏ"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("ngưng xe: %d", rec.Code)
	}
	if act, _ := delivery.Vehicles(ctx, s.DB, true); len(act) != 0 {
		t.Errorf("xe ngưng vẫn còn dùng: %+v", act)
	}
	page := owner.do("GET", "/settings/delivery", nil).Body.String()
	for _, want := range []string{"67C-123.45", "Xe tải nhỏ", "Xe ngoài (xe lôi, xe thuê) không vào bảng", `href="/staff"`} {
		if !strings.Contains(page, want) {
			t.Errorf("trang thiếu %q", want)
		}
	}
	if strings.Contains(page, `action="/settings/couriers`) || strings.Contains(page, "+ Người đi giao") {
		t.Error("trang không còn phần thêm, sửa người đi giao")
	}
}
