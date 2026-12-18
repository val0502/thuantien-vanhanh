package web

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/testkit"
)

// Xuất theo bộ lọc và theo hàng đã chọn (T094, tiêu chí 7; contracts/man-hinh.md GET /catalog/export):
// có `id` thì chỉ các hàng đó; không có `id` mà có tham số lọc thì mọi hàng khớp; không có gì thì cả danh
// mục như cũ (tiêu chí 2.3). Lọc SẮT HỘP xuất đúng 135 hàng, nhập lại báo 0 thêm, 0 sửa.
func TestXuatTheoLocVaHangDaChon(t *testing.T) {
	s, _, staff := newTestServer(t)
	ctx := context.Background()
	var owner, sh int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: owner}
	testkit.LoadSample(t, s.DB, op)
	if err := s.DB.QueryRow(ctx, `SELECT c.id FROM categories c JOIN categories p ON p.id = c.parent_id
		WHERE c.name = 'SẮT HỘP' AND p.name = 'SẮT THÉP'`).Scan(&sh); err != nil {
		t.Fatal(err)
	}
	export := func(path string) *catalogfile.File {
		t.Helper()
		rec := staff.do("GET", path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		f, err := catalogfile.Read(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return f
	}

	// Lọc SẮT HỘP: 135 hàng; nhập lại 0 thêm, 0 sửa.
	f := export(fmt.Sprintf("/catalog/export?category=%d", sh))
	if len(f.Products) != 135 {
		t.Fatalf("SẮT HỘP: %d hàng, muốn 135", len(f.Products))
	}
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	_, pv, err := catalogfile.Upload(ctx, s.DB, op, "SatHop.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Added) != 0 || len(pv.Updated) != 0 || pv.Unchanged != 135 {
		for _, u := range pv.Updated {
			t.Logf("%s: %+v", u.Code, u.Changes)
		}
		t.Fatalf("nhập lại SẮT HỘP: thêm %d, sửa %d, giữ %d", len(pv.Added), len(pv.Updated), pv.Unchanged)
	}

	// Ô tìm cũng là bộ lọc; page, size của danh sách không làm đổi gì: đúng số hàng danh sách tìm thấy.
	{
		r := httptest.NewRequest("GET", fmt.Sprintf("/products?category=%d&q=SH-2X4", sh), nil)
		d, err := parseFilters(r, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		hits, err := catalog.Search(ctx, s.DB, d.query)
		if err != nil {
			t.Fatal(err)
		}
		if f := export(fmt.Sprintf("/catalog/export?category=%d&q=SH-2X4&page=3&size=20", sh)); len(f.Products) != len(hits) || len(hits) == 0 || len(hits) >= 135 {
			t.Fatalf("lọc và tìm: %d hàng, danh sách %d", len(f.Products), len(hits))
		}
	}

	// Hàng đã chọn: đúng các hàng đó, bỏ qua bộ lọc đi kèm; hàng đã xóa không xuất.
	var a, b, del int64
	var aCode, bCode string
	if err := s.DB.QueryRow(ctx, `SELECT id, code FROM products WHERE code = 'TON-HS-PHANG-4D'`).Scan(&a, &aCode); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(ctx, `SELECT id, code FROM products WHERE code LIKE 'SH-%' ORDER BY code LIMIT 1`).Scan(&b, &bCode); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(ctx, `SELECT id FROM products WHERE code LIKE 'GACH%' ORDER BY code LIMIT 1`).Scan(&del); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE products SET deleted_at = now(), deleted_by = $2 WHERE id = $1`, del, owner); err != nil {
		t.Fatal(err)
	}
	f = export(fmt.Sprintf("/catalog/export?id=%d&id=%d&id=%d&category=%d", a, b, del, sh))
	codes := func(f *catalogfile.File) string {
		var out []string
		for _, p := range f.Products {
			out = append(out, p.Code)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	want := []string{aCode, bCode}
	sort.Strings(want)
	if got := codes(f); got != strings.Join(want, " ") {
		t.Fatalf("hàng đã chọn: %q, muốn %q", got, want)
	}
	// POST cùng tham số (chọn nhiều hàng thì địa chỉ quá dài; review T094).
	rec := staff.do("POST", "/catalog/export", url.Values{"id": {fmt.Sprint(a), fmt.Sprint(b)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST xuất: %d %s", rec.Code, rec.Body.String())
	}
	if pf, err := catalogfile.Read(bytes.NewReader(rec.Body.Bytes())); err != nil || codes(pf) != strings.Join(want, " ") {
		t.Fatalf("POST xuất: %v %+v", err, pf)
	}

	// Lọc mà không ghi trạng thái: như danh sách, chỉ hàng đang kinh doanh; status=all thì cả hàng đã ngừng.
	if _, err := s.DB.Exec(ctx, `UPDATE products SET status = 'discontinued' WHERE id = $1`, b); err != nil {
		t.Fatal(err)
	}
	if n := len(export(fmt.Sprintf("/catalog/export?category=%d", sh)).Products); n != 134 {
		t.Errorf("lọc SẮT HỘP sau khi ngừng 1 hàng: %d, muốn 134", n)
	}
	if n := len(export(fmt.Sprintf("/catalog/export?category=%d&status=all", sh)).Products); n != 135 {
		t.Errorf("lọc SẮT HỘP, trạng thái Tất cả: %d, muốn 135", n)
	}

	// Không có gì: cả danh mục như cũ (hàng đã ngừng vẫn có, hàng đã xóa thì không).
	var all int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM products WHERE deleted_at IS NULL`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if f := export("/catalog/export"); len(f.Products) != all {
		t.Fatalf("cả danh mục: %d hàng, muốn %d", len(f.Products), all)
	}

	// Giá trị sai: 400.
	for _, p := range []string{"/catalog/export?id=abc", "/catalog/export?id=0", "/catalog/export?status=xyz"} {
		if rec := staff.do("GET", p, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, muốn 400", p, rec.Code)
		}
	}
}
