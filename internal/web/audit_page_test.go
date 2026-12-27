package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 6 [QT-02]: ⚙ Nhật ký: lọc người, loại việc, ngày, ô tìm; đăng nhập; trang.
func TestQT6_Web_NhatKy(t *testing.T) {
	s, owner, cashier := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	hoa := loginRole(t, s, "hoa", auth.RoleCashier)
	var hoaID int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'hoa'`).Scan(&hoaID); err != nil {
		t.Fatal(err)
	}
	pid := productID(t, s, "SH-2X4-12")
	rec := func(e audit.Entry) {
		t.Helper()
		if err := audit.Record(ctx, s.DB, e); err != nil {
			t.Fatal(err)
		}
	}
	rec(audit.Entry{ActorID: hoaID, Action: audit.Update, EntityType: audit.ProductUnitPrice, EntityID: pid, Field: "Giá lẻ", Old: audit.Text("100.000"), New: audit.Text("120.000")})
	rec(audit.Entry{ActorID: hoaID, Action: audit.Update, EntityType: audit.Customer, EntityID: 1, Field: "Ghi chú", Old: audit.Text("a"), New: audit.Text("b")})
	sixID := newStaffWeb(t, owner, s, "Tài xế Sáu", "Tài xế")
	if rec := owner.do("POST", "/staff/"+sixID+"/private", url.Values{"id_no": {"000000000002"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("hồ sơ riêng: %d", rec.Code)
	}
	bad := &client{t: t, srv: s}
	bad.do("POST", "/login", url.Values{"username": {"hoa"}, "password": {"sai-mat-khau-1"}})
	_ = hoa

	if code, _ := get(cashier, "/audit", nil); code != http.StatusForbidden {
		t.Errorf("Thu ngân mở nhật ký: %d", code)
	}
	code, body := get(owner, "/audit", nil)
	if code != http.StatusOK || !strings.Contains(body, `href="/audit"`) {
		t.Fatalf("GET /audit: %d", code)
	}
	if i, j := strings.Index(body, "đã đổi"), strings.Index(body, "120.000"); i < 0 || j < 0 || i > j {
		t.Error("mới nhất trước: dòng hồ sơ riêng (sau) phải đứng trước dòng giá (trước)")
	}
	if strings.Contains(body, "000000000002") {
		t.Error("nhật ký không được hiện số hồ sơ riêng")
	}

	// Kiểm độc lập: lọc người hoa, loại Hàng hóa: thấy dòng giá lẻ cũ → mới, không thấy dòng khách.
	_, body = get(owner, "/audit", url.Values{"user": {fmt.Sprint(hoaID)}, "kind": {"catalog"}})
	if !strings.Contains(body, "Giá lẻ") || !strings.Contains(body, "100.000") || !strings.Contains(body, "120.000") || !strings.Contains(body, "SH-2X4-12") {
		t.Error("lọc hoa + Hàng hóa: thiếu dòng giá lẻ")
	}
	if strings.Contains(body, "Ghi chú") || strings.Contains(body, "đã đổi") {
		t.Error("lọc hoa + Hàng hóa: lẫn dòng loại khác")
	}
	// Ô tìm theo mã hàng.
	if _, b := get(owner, "/audit", url.Values{"q": {"sh-2x4"}}); !strings.Contains(b, "120.000") || strings.Contains(b, "Ghi chú") {
		t.Error("ô tìm theo mã")
	}
	// Ô tìm theo tên nhân viên; ô hồ sơ riêng chỉ ghi "đã đổi".
	if _, b := get(owner, "/audit", url.Values{"kind": {"staff"}, "q": {"Sáu"}}); !strings.Contains(b, "đã đổi") || strings.Contains(b, "120.000") {
		t.Error("loại Nhân viên + tìm tên")
	}
	// Tên ô hiện bằng chữ (không hiện mã ô).
	if _, b := get(owner, "/audit", url.Values{"kind": {"staff"}}); !strings.Contains(b, "Số CCCD") || strings.Contains(b, "id_no") {
		t.Error("nhật ký phải hiện tên ô bằng chữ")
	}
	// 6.4: đăng nhập sai ở loại Đăng nhập.
	_, body = get(owner, "/audit", url.Values{"kind": {"login"}})
	if !strings.Contains(body, "Sai mật khẩu") || strings.Contains(body, "120.000") {
		t.Error("loại Đăng nhập: thiếu lần sai mật khẩu, hoặc lẫn dòng khác")
	}
	if _, b := get(owner, "/audit", url.Values{"kind": {"login"}, "user": {fmt.Sprint(hoaID)}}); !strings.Contains(b, "Sai mật khẩu") || strings.Contains(b, "<td>chu</td>") {
		t.Error("đăng nhập lọc theo người hoa")
	}
	// Khoảng ngày: hôm qua trở về trước thì không có gì.
	y := time.Now().In(vnZone).AddDate(0, 0, -1).Format("2006-01-02")
	if _, b := get(owner, "/audit", url.Values{"to": {y}}); strings.Contains(b, "120.000") || !strings.Contains(b, "Không có dòng nào") {
		t.Error("lọc tới hôm qua phải trống")
	}
	if _, b := get(owner, "/audit", url.Values{"to": {time.Now().In(vnZone).Format("2006-01-02")}}); !strings.Contains(b, "120.000") {
		t.Error("lọc tới hôm nay phải gồm cả hôm nay")
	}
	if _, b := get(owner, "/audit", url.Values{"from": {y}}); !strings.Contains(b, "120.000") {
		t.Error("lọc từ hôm qua phải có")
	}

	// 6.1: 100 dòng một trang.
	for i := 0; i < 105; i++ {
		rec(audit.Entry{ActorID: hoaID, Action: audit.Update, EntityType: audit.Customer, EntityID: 1, Field: fmt.Sprintf("Ô số %03d", i), Old: audit.Text("x"), New: audit.Text("y")})
	}
	_, p1 := get(owner, "/audit", url.Values{"kind": {"sales"}})
	_, p2 := get(owner, "/audit", url.Values{"kind": {"sales"}, "page": {"2"}})
	if !strings.Contains(p1, "Ô số 104") || strings.Contains(p1, "Ô số 004") || !strings.Contains(p1, `page=2`) {
		t.Error("trang 1: 100 dòng mới nhất, có link trang 2")
	}
	if !strings.Contains(p2, "Ô số 004") || !strings.Contains(p2, "Ô số 000") || strings.Contains(p2, "Ô số 005<") || !strings.Contains(p2, "Ghi chú") {
		t.Error("trang 2: 6 dòng còn lại")
	}
	if !strings.Contains(p2, "kind=sales") {
		t.Error("link trang giữ bộ lọc")
	}
}

// Review 007: khoảng ngày tính theo giờ Việt Nam dù máy chủ cơ sở dữ liệu đặt múi giờ UTC (câu chuyện 6.2) [QT-02].
func TestQT6_Web_NgayTheoGioVN(t *testing.T) {
	s, owner, _ := newTestServer(t)
	ctx := context.Background()
	if _, err := s.DB.Exec(ctx, `SET LOCAL TimeZone = 'UTC'`); err != nil {
		t.Fatal(err)
	}
	// 01:00 sáng 27/12 giờ Việt Nam = 18:00 ngày 26/12 giờ UTC.
	if _, err := s.DB.Exec(ctx, `INSERT INTO audit_log (at, actor_id, action, entity_type, entity_id, field, new_value)
		VALUES ('2026-12-27 01:00:00+07', (SELECT id FROM users WHERE username = 'chu'), 'update', 'customer', 1, 'Ô sáng sớm', '{"text": "x"}')`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from, to string
		want     bool
	}{{"2026-12-27", "2026-12-27", true}, {"2026-12-26", "2026-12-26", false}, {"2026-12-28", "", false}, {"", "2026-12-26", false}} {
		_, b := get(owner, "/audit", url.Values{"from": {c.from}, "to": {c.to}})
		if strings.Contains(b, "Ô sáng sớm") != c.want {
			t.Errorf("từ %q đến %q: có dòng = %v, muốn %v", c.from, c.to, !c.want, c.want)
		}
	}
}

// Review 007: số trang quá lớn không làm lỗi máy chủ (trang trống).
func TestQT6_Web_SoTrangQuaLon(t *testing.T) {
	s, owner, _ := newTestServer(t)
	_ = s
	for _, p := range []string{"100000000000000000", "-5", "abc"} {
		if code, b := get(owner, "/audit", url.Values{"page": {p}}); code != http.StatusOK || !strings.Contains(b, "Nhật ký") {
			t.Errorf("trang %s: %d", p, code)
		}
	}
}
