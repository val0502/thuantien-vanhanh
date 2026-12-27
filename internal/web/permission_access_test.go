package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
)

// loginRole tạo tài khoản vai trò role trên s và đăng nhập.
func loginRole(t *testing.T, s *Server, username string, role auth.Role) *client {
	t.Helper()
	if _, err := auth.CreateUser(context.Background(), s.DB, username, "mat-khau-"+username, role); err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, srv: s}
	c.login(username, "mat-khau-"+username)
	return c
}

// specs/007-tai-khoan-phan-quyen câu chuyện 3.6, FR-504: nhập hàng, NCC cần Lập phiếu nhập; hủy phiếu nhập cần
// Hủy phiếu nhập; kiểm kho cần Lập phiếu kiểm (xem được khi có Duyệt phiếu kiểm); xe, người đi giao cần Quản lý
// nhân viên. Thu ngân (trước đây lập được) bị chặn.
func TestQT3_6_Web_QuyenMoi(t *testing.T) {
	s, _, cashier := newTestServer(t)
	keeper := loginRole(t, s, "thukho", auth.RoleStorekeeper)
	manager := loginRole(t, s, "quanly", auth.RoleManager)
	if _, err := s.DB.Exec(context.Background(), `INSERT INTO roles (name) VALUES ('Chỉ duyệt kiểm');
		INSERT INTO role_perms (role_id, perm) SELECT id, 'approve_count' FROM roles WHERE name = 'Chỉ duyệt kiểm'`); err != nil {
		t.Fatal(err)
	}
	approver := loginRole(t, s, "duyetkiem", "Chỉ duyệt kiểm")

	for _, c := range []struct {
		who          string
		cl           *client
		method, path string
		want         int
	}{
		{"Thu ngân", cashier, "GET", "/purchases", http.StatusForbidden},
		{"Thu ngân", cashier, "GET", "/purchases/new", http.StatusForbidden},
		{"Thu ngân", cashier, "POST", "/purchases", http.StatusForbidden},
		{"Thu ngân", cashier, "GET", "/suppliers", http.StatusForbidden},
		{"Thu ngân", cashier, "POST", "/suppliers", http.StatusForbidden},
		{"Thu ngân", cashier, "GET", "/counts", http.StatusForbidden},
		{"Thu ngân", cashier, "POST", "/counts", http.StatusForbidden},
		{"Thu ngân", cashier, "GET", "/settings/delivery", http.StatusForbidden},
		{"Thủ kho", keeper, "GET", "/purchases", http.StatusOK},
		{"Thủ kho", keeper, "GET", "/purchases/new", http.StatusOK},
		{"Thủ kho", keeper, "GET", "/suppliers", http.StatusOK},
		{"Thủ kho", keeper, "GET", "/counts", http.StatusOK},
		{"Thủ kho", keeper, "POST", "/purchases/1/cancel", http.StatusForbidden},
		{"Thủ kho", keeper, "POST", "/counts/1/approve", http.StatusForbidden},
		{"Thủ kho", keeper, "GET", "/settings/delivery", http.StatusForbidden},
		{"Quản lý", manager, "GET", "/settings/delivery", http.StatusOK},
		{"Chỉ duyệt kiểm", approver, "GET", "/counts", http.StatusOK},
		{"Chỉ duyệt kiểm", approver, "POST", "/counts", http.StatusForbidden},
	} {
		var form url.Values
		if c.method == "POST" {
			form = url.Values{}
		}
		if rec := c.cl.do(c.method, c.path, form); rec.Code != c.want {
			t.Errorf("%s %s %s: %d; muốn %d", c.who, c.method, c.path, rec.Code, c.want)
		}
	}
	// Lời báo nói tên quyền thiếu.
	if b := cashier.do("GET", "/purchases", nil).Body.String(); !strings.Contains(b, "không có quyền lập phiếu nhập") {
		t.Error("trang 403 phải nói thiếu quyền Lập phiếu nhập")
	}
	// Menu theo quyền: Thu ngân không có Nhập hàng, Kiểm kho; Thủ kho có; người chỉ duyệt thấy Kiểm kho.
	if b := cashier.do("GET", "/sell", nil).Body.String(); strings.Contains(b, `href="/purchases"`) || strings.Contains(b, `href="/counts"`) {
		t.Error("menu Thu ngân không được có Nhập hàng, Kiểm kho")
	}
	if b := keeper.do("GET", "/purchases", nil).Body.String(); !strings.Contains(b, `href="/counts"`) || !strings.Contains(b, `href="/suppliers"`) {
		t.Error("menu Thủ kho phải có Kiểm kho, Nhà cung cấp")
	}
	if b := approver.do("GET", "/counts", nil).Body.String(); !strings.Contains(b, `href="/counts"`) {
		t.Error("menu người duyệt kiểm phải có Kiểm kho")
	}
}
