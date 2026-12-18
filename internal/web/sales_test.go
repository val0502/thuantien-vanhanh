package web

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/pricing"
)

// Câu chuyện 2 trên web: tìm hàng để bán (specs/002-ban-hang-tai-quay contracts/man-hinh.md
// "GET /sales/products"; tiêu chí 2.1).

func TestUS2_AC1_TimHangDeBanQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	m := meterUnit(t, s, id)
	p := func(v int64) *int64 { return &v }
	chu := chuUser(t, s)
	if err := pricing.Set(context.Background(), s.DB, pricing.Op{User: chu}, id,
		[]pricing.UnitPriceInput{{UnitID: 0, Price: p(120000), Floor: p(110000)}, {UnitID: m, Price: p(21000)}}, nil); err != nil {
		t.Fatal(err)
	}
	rec := staff.do("GET", "/sales/products?"+url.Values{"q": {"sh-2x4"}}.Encode(), nil, "Accept", "application/json")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("JSON: %d %s %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	var got []saleProductJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("đọc JSON: %v\n%s", err, rec.Body.String())
	}
	var hit *saleProductJSON
	for i := range got {
		if got[i].Code == "SH-2X4-12" {
			hit = &got[i]
		}
	}
	if hit == nil {
		t.Fatalf("không ra SH-2X4-12: %+v", got)
	}
	if hit.ID != id || hit.Name == "" || hit.BaseUnit != "cây" || len(hit.Units) != 2 {
		t.Fatalf("hàng = %+v", hit)
	}
	if u := hit.Units[0]; u.UnitID != 0 || u.Name != "cây" || u.Price == nil || *u.Price != 120000 || u.Floor == nil || *u.Floor != 110000 {
		t.Errorf("đơn vị cơ bản = %+v", u)
	}
	if u := hit.Units[1]; u.UnitID != m || u.Price == nil || *u.Price != 21000 || u.Floor != nil {
		t.Errorf("đơn vị quy đổi = %+v", u)
	}

	code, body := get(staff, "/sales/products", url.Values{"q": {"sh-2x4"}}, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("mảnh HTML: %d %s", code, body)
	}
	for _, want := range []string{"SH-2X4-12", "cây", "120.000", "110.000", "21.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("mảnh HTML thiếu %q", want)
		}
	}

	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET status = 'discontinued' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, body := get(staff, "/sales/products", url.Values{"q": {"SH-2X4-12"}}); strings.Contains(body, "SH-2X4-12") {
		t.Error("hàng ngừng kinh doanh vẫn ra khi tìm để bán")
	}

	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/sales/products?q=sh", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

// Đọc số kiểu Việt Nam ở các trang tạm bán hàng (contracts/man-hinh.md "Tham số dòng và phần đơn").
func TestParseQty(t *testing.T) {
	for in, want := range map[string]string{
		"10,3": "10.3", "10.3": "10.3", "1,824": "1.824", "22": "22", " 2,5 ": "2.5", "1.284,5": "1284.5", "-1": "-1",
		"0,0005": "0.0005", // số chữ số lẻ do sales.Create kiểm, để lời báo nêu đúng dòng
	} {
		got, err := parseQty(in)
		if err != nil || got == nil || got.Cmp(mustRat(want)) != 0 {
			t.Errorf("parseQty(%q) = %v, %v; muốn %s", in, got, err, want)
		}
	}
	if got, err := parseQty(""); got != nil || err != nil {
		t.Errorf("ô trống = %v, %v; muốn nil, nil", got, err)
	}
	for _, bad := range []string{"abc", "1,2,3", "1.2.3,4,5", "1/2", "1e3"} {
		if _, err := parseQty(bad); err == nil {
			t.Errorf("parseQty(%q) phải lỗi", bad)
		}
	}
}

func TestParseMoney(t *testing.T) {
	for in, want := range map[string]int64{"1.284.500": 1284500, "209000": 209000, "209.000": 209000, "0": 0, " 50.000 ": 50000} {
		got, err := parseMoney(in)
		if err != nil || got == nil || *got != want {
			t.Errorf("parseMoney(%q) = %v, %v; muốn %d", in, got, err, want)
		}
	}
	if got, err := parseMoney(""); got != nil || err != nil {
		t.Errorf("ô trống = %v, %v", got, err)
	}
	for _, bad := range []string{"abc", "12,5", "-1000"} {
		if _, err := parseMoney(bad); err == nil {
			t.Errorf("parseMoney(%q) phải lỗi", bad)
		}
	}
}

func TestParsePct(t *testing.T) {
	for in, want := range map[string]string{"5": "5", "2,5": "2.5", "2.5": "2.5", "100": "100"} {
		got, err := parsePct(in)
		if err != nil || got == nil || got.Cmp(mustRat(want)) != 0 {
			t.Errorf("parsePct(%q) = %v, %v; muốn %s", in, got, err, want)
		}
	}
	if got, err := parsePct(""); got != nil || err != nil {
		t.Errorf("ô trống = %v, %v", got, err)
	}
	if _, err := parsePct("năm"); err == nil {
		t.Error("parsePct(\"năm\") phải lỗi")
	}
}

// chuUser đọc tài khoản chu (chủ) của newTestServer.
func chuUser(t *testing.T, s *Server) *auth.User {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE username = 'chu'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	u, err := auth.UserByID(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func mustRat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}
