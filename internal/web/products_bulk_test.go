package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// Ngừng, xóa nhiều hàng (T095, tiêu chí 8, 9; contracts/man-hinh.md POST /products/bulk/…): hỏi lại trước
// (số hàng sẽ làm, hàng bị từ chối kèm lý do, hàng chế biến bị ảnh hưởng), đồng ý thì làm từng hàng theo
// luật từng hàng, mỗi hàng một dòng nhật ký; nhân viên không có quyền thì máy chủ từ chối.
func TestNgungXoaNhieuHang(t *testing.T) {
	s, owner, staff := newTestServer(t)
	ctx := context.Background()
	var chu int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&chu); err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, s.DB, catalog.Op{ActorID: chu})
	id := func(code string) int64 {
		t.Helper()
		var v int64
		if err := s.DB.QueryRow(ctx, `SELECT id FROM products WHERE code = $1`, code).Scan(&v); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		return v
	}
	phang := id("TON-HS-PHANG-4D")
	users, err := catalog.MaterialUsers(ctx, s.DB, phang)
	if err != nil || len(users) == 0 {
		t.Fatalf("TON-HS-PHANG-4D phải là nguyên liệu: %v %v", users, err)
	}
	// Hai hàng thường: không là nguyên liệu, không chế biến.
	var plain []int64
	var plainCodes []string
	rows, err := s.DB.Query(ctx, `SELECT p.id, p.code FROM products p WHERE p.code LIKE 'SH-%' AND p.deleted_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM product_recipes r WHERE r.material_id = p.id OR r.product_id = p.id) ORDER BY p.code LIMIT 4`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v int64
		var c string
		if err := rows.Scan(&v, &c); err != nil {
			t.Fatal(err)
		}
		plain, plainCodes = append(plain, v), append(plainCodes, c)
	}
	rows.Close()
	if len(plain) != 4 {
		t.Fatalf("cần 4 hàng thường: %v", plainCodes)
	}
	form := func(confirm bool, ids ...int64) url.Values {
		f := url.Values{}
		for _, v := range ids {
			f.Add("id", fmt.Sprint(v))
		}
		if confirm {
			f.Set("confirm", "1")
		}
		return f
	}
	hx := []string{"HX-Request", "true"}
	deleted := func(v int64) bool {
		var d bool
		if err := s.DB.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM products WHERE id = $1`, v).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	status := func(v int64) string {
		var st string
		if err := s.DB.QueryRow(ctx, `SELECT status FROM products WHERE id = $1`, v).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	logs := func(action string, ids ...int64) int {
		var n int
		if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1 AND entity_type = 'product' AND entity_id = ANY($2)`, action, ids).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	message := func(h http.Header) string {
		t.Helper()
		var ev map[string]struct{ Message string }
		if err := json.Unmarshal([]byte(h.Get("HX-Trigger")), &ev); err != nil {
			t.Fatalf("HX-Trigger: %q", h.Get("HX-Trigger"))
		}
		return ev["catalog-changed"].Message
	}

	// Tiêu chí 9: nhân viên gửi thẳng thì bị từ chối, không đổi gì.
	for _, p := range []string{"/products/bulk/delete", "/products/bulk/discontinue"} {
		if rec := staff.do("POST", p, form(true, plain[0]), hx...); rec.Code != http.StatusForbidden {
			t.Errorf("nhân viên %s: %d, muốn 403", p, rec.Code)
		}
	}
	if deleted(plain[0]) || status(plain[0]) != "active" {
		t.Fatal("nhân viên: không được đổi gì")
	}

	// Tiêu chí 8: xóa TON-HS-PHANG-4D cùng 2 hàng: hỏi lại ghi 2 hàng sẽ xóa, PHANG bị từ chối vì là nguyên
	// liệu (kèm hàng chế biến); chưa xóa gì.
	rec := owner.do("POST", "/products/bulk/delete", form(false, phang, plain[0], plain[1]), hx...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Xóa 3 hàng?") || !strings.Contains(body, "<b>2 hàng</b> sẽ xóa") {
		t.Fatalf("hỏi lại xóa: %d\n%s", rec.Code, body)
	}
	if !strings.Contains(body, "TON-HS-PHANG-4D") || !strings.Contains(body, "là nguyên liệu của hàng chế biến") || !strings.Contains(body, users[0].Code) {
		t.Errorf("hỏi lại phải ghi TON-HS-PHANG-4D bị từ chối kèm hàng chế biến %s:\n%s", users[0].Code, body)
	}
	if !strings.Contains(body, `name="confirm" value="1"`) || strings.Count(body, `name="id"`) != 3 {
		t.Errorf("hỏi lại phải có form gửi lại đủ hàng kèm confirm=1:\n%s", body)
	}
	if deleted(plain[0]) || deleted(phang) {
		t.Fatal("hỏi lại: chưa được xóa")
	}
	// Đồng ý: 2 hàng bị xóa, PHANG còn; mỗi hàng một dòng nhật ký; báo kết quả.
	rec = owner.do("POST", "/products/bulk/delete", form(true, phang, plain[0], plain[1]), hx...)
	if rec.Code != http.StatusOK {
		t.Fatalf("xóa: %d %s", rec.Code, rec.Body.String())
	}
	if msg := message(rec.Header()); !strings.Contains(msg, "Đã xóa 2 hàng") || !strings.Contains(msg, "TON-HS-PHANG-4D") {
		t.Errorf("lời báo xóa: %q", msg)
	}
	if !deleted(plain[0]) || !deleted(plain[1]) || deleted(phang) {
		t.Fatal("đồng ý: 2 hàng thường bị xóa, TON-HS-PHANG-4D còn")
	}
	if n := logs("delete", plain[0], plain[1]); n != 2 {
		t.Errorf("nhật ký xóa: %d dòng, muốn 2", n)
	}

	// Ngừng nhiều có TON-HS-PHANG-4D: hỏi lại liệt kê các hàng chế biến dùng nó; đồng ý thì ngừng cả 3.
	rec = owner.do("POST", "/products/bulk/discontinue", form(false, phang, plain[2], plain[3]), hx...)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Ngừng kinh doanh 3 hàng?") || !strings.Contains(body, "<b>3 hàng</b> sẽ ngừng kinh doanh") {
		t.Fatalf("hỏi lại ngừng: %d\n%s", rec.Code, body)
	}
	for _, u := range users {
		if u.Status == catalog.StatusActive && !strings.Contains(body, u.Code) {
			t.Errorf("hỏi lại ngừng phải liệt kê hàng chế biến %s:\n%s", u.Code, body)
		}
	}
	if status(phang) != "active" {
		t.Fatal("hỏi lại: chưa được ngừng")
	}
	rec = owner.do("POST", "/products/bulk/discontinue", form(true, phang, plain[2], plain[3]), hx...)
	if msg := message(rec.Header()); rec.Code != http.StatusOK || !strings.Contains(msg, "Đã ngừng kinh doanh 3 hàng") {
		t.Fatalf("ngừng: %d %q", rec.Code, msg)
	}
	for _, v := range []int64{phang, plain[2], plain[3]} {
		if status(v) != "discontinued" {
			t.Errorf("hàng %d chưa ngừng", v)
		}
	}
	if n := logs("discontinue", phang, plain[2], plain[3]); n != 3 {
		t.Errorf("nhật ký ngừng: %d dòng, muốn 3", n)
	}

	// Ngừng lại hàng đã ngừng, hàng đã xóa: bỏ qua, ghi lý do; không có gì làm được thì không có nút làm.
	body = owner.do("POST", "/products/bulk/discontinue", form(false, plain[2], plain[0]), hx...).Body.String()
	if !strings.Contains(body, "đã ngừng") || !strings.Contains(body, "đã xóa") || strings.Contains(body, `name="confirm"`) {
		t.Errorf("hàng đã ngừng, đã xóa:\n%s", body)
	}

	// Giá trị sai: 400.
	for _, f := range []url.Values{{}, {"id": {"abc"}}, {"id": {"0"}}} {
		if rec := owner.do("POST", "/products/bulk/delete", f, hx...); rec.Code != http.StatusBadRequest {
			t.Errorf("%v: %d, muốn 400", f, rec.Code)
		}
	}
}

// Review T095: chọn cả nguyên liệu lẫn các hàng chế biến dùng nó. Ngừng: không cảnh báo về hàng chế biến
// cũng đang ngừng trong lượt này. Xóa: theo luật từng hàng lúc xét, nguyên liệu vẫn bị từ chối (hàng chế
// biến chưa xóa); hàng chế biến xóa được. Bước hỏi lại liệt kê tối đa 20 hàng mỗi danh sách.
func TestNgungXoaNhieuHang_NguyenLieuVaDanhSachDai(t *testing.T) {
	s, owner, _ := newTestServer(t)
	ctx := context.Background()
	var chu, phang int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&chu); err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, s.DB, catalog.Op{ActorID: chu})
	if err := s.DB.QueryRow(ctx, `SELECT id FROM products WHERE code = 'TON-HS-PHANG-4D'`).Scan(&phang); err != nil {
		t.Fatal(err)
	}
	users, err := catalog.MaterialUsers(ctx, s.DB, phang)
	if err != nil || len(users) == 0 {
		t.Fatal("TON-HS-PHANG-4D phải là nguyên liệu")
	}
	f := url.Values{"id": {fmt.Sprint(phang)}}
	var userIDs []int64
	for _, u := range users {
		f.Add("id", fmt.Sprint(u.ID))
		userIDs = append(userIDs, u.ID)
	}
	hx := []string{"HX-Request", "true"}
	body := owner.do("POST", "/products/bulk/discontinue", f, hx...).Body.String()
	if strings.Contains(body, "là nguyên liệu của hàng chế biến còn kinh doanh") {
		t.Errorf("ngừng cả nguyên liệu và hàng chế biến dùng nó: không cảnh báo:\n%s", body)
	}

	rec := owner.do("POST", "/products/bulk/delete", f, hx...)
	if body := rec.Body.String(); !strings.Contains(body, fmt.Sprintf("<b>%d hàng</b> sẽ xóa", len(users))) || !strings.Contains(body, "TON-HS-PHANG-4D") {
		t.Fatalf("xóa nguyên liệu cùng hàng chế biến: hỏi lại\n%s", body)
	}
	f.Set("confirm", "1")
	f["id"] = append([]string{fmt.Sprint(phang)}, f["id"][1:]...)
	owner.do("POST", "/products/bulk/delete", f, hx...)
	var left int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM products WHERE id = ANY($1) AND deleted_at IS NULL`, userIDs).Scan(&left); err != nil || left != 0 {
		t.Fatalf("hàng chế biến phải bị xóa: còn %d (%v)", left, err)
	}
	var phangDeleted bool
	if err := s.DB.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM products WHERE id = $1`, phang).Scan(&phangDeleted); err != nil || phangDeleted {
		t.Fatalf("nguyên liệu bị từ chối theo luật từng hàng lúc xét, phải còn (%v)", err)
	}

	// Danh sách dài: 25 hàng đã ngừng thì chỉ liệt kê 20, ghi "và 5 hàng khác".
	var ids []int64
	rows, err := s.DB.Query(ctx, `UPDATE products SET status = 'discontinued' WHERE id IN
		(SELECT id FROM products WHERE deleted_at IS NULL AND status = 'active' ORDER BY code LIMIT 25) RETURNING id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v int64
		_ = rows.Scan(&v)
		ids = append(ids, v)
	}
	rows.Close()
	g := url.Values{}
	for _, v := range ids {
		g.Add("id", fmt.Sprint(v))
	}
	body = owner.do("POST", "/products/bulk/discontinue", g, hx...).Body.String()
	if !strings.Contains(body, "<b>25 hàng</b> không ngừng kinh doanh được") || strings.Count(body, "<li") != 21 || !strings.Contains(body, "và 5 hàng khác") {
		t.Errorf("danh sách dài: %d dòng\n%s", strings.Count(body, "<li"), body)
	}
}
