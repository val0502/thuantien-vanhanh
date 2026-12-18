package web

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/catalog"
)

// Thanh lọc bên trái (spec.md "Thanh lọc bên trái", 17/12/2026).

func catID(t *testing.T, s *Server, parent, name string) int64 {
	t.Helper()
	var id int64
	q := `SELECT id FROM categories WHERE name = $1 AND parent_id IS NULL`
	args := []any{name}
	if parent != "" {
		q = `SELECT c.id FROM categories c JOIN categories p ON p.id = c.parent_id WHERE p.name = $1 AND c.name = $2`
		args = []any{parent, name}
	}
	if err := s.DB.QueryRow(context.Background(), q, args...).Scan(&id); err != nil {
		t.Fatalf("nhóm %s>>%s: %v", parent, name, err)
	}
	return id
}

// fsec cắt phần một mục của thanh lọc (data-fsec="…" tới </section>), đã bỏ mã HTML (&amp; …).
func fsec(t *testing.T, body, name string) string {
	t.Helper()
	i := strings.Index(body, `data-fsec="`+name+`"`)
	if i < 0 {
		t.Fatalf("thanh lọc thiếu mục %s", name)
	}
	j := strings.Index(body[i:], "</section>")
	return html.UnescapeString(body[i : i+j])
}

var chipRe = regexp.MustCompile(`(?s)<span class="chip"[^>]*>\s*<span>([^<]*)</span>\s*<a href="([^"]*)"`)

// chips trả nhãn → link bỏ nhãn đó.
func chips(sec string) map[string]string {
	out := map[string]string{}
	for _, m := range chipRe.FindAllStringSubmatch(sec, -1) {
		out[m[1]] = m[2]
	}
	return out
}

// Tiêu chí 1: chưa chọn gì thì không bày danh sách ra: mọi ô tick nằm trong danh sách bật ra (combo-pop),
// không có nhãn, không có "Bỏ chọn".
func TestThanhLoc_GonKhiChuaChon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	_, body := get(staff, "/products", nil)
	for _, name := range []string{"category", "brand", "attr"} {
		sec := fsec(t, body, name)
		pop := strings.Index(sec, `class="combo-pop"`)
		box := strings.Index(sec, `type="checkbox"`)
		if pop < 0 || box < pop {
			t.Errorf("mục %s: ô tick phải nằm trong danh sách bật ra: %s", name, sec)
		}
		if len(chips(sec)) != 0 || strings.Contains(sec, "Bỏ chọn") {
			t.Errorf("mục %s: chưa chọn mà có nhãn hoặc Bỏ chọn", name)
		}
	}
	if !strings.Contains(fsec(t, body, "category"), `placeholder="Chọn nhóm hàng"`) ||
		!strings.Contains(fsec(t, body, "brand"), `placeholder="Chọn thương hiệu"`) {
		t.Error("ô chọn ghi Chọn …")
	}
	// Tìm trong ô chọn không gửi theo form (không có name), không lọc lại danh sách hàng.
	if regexp.MustCompile(`class="combo-q"[^>]*name=`).MatchString(body) {
		t.Error("ô tìm trong ô chọn không được có name")
	}
	// Dòng nhóm ghi đường dẫn để tìm (tiêu chí 4).
	if !strings.Contains(fsec(t, body, "category"), `data-path="SẮT THÉP › SẮT HỘP"`) {
		t.Error("dòng nhóm thiếu đường dẫn")
	}
}

// Tiêu chí 2, 6: đã chọn gì thì nhãn nằm dưới ô của đúng mục đó, kèm Bỏ chọn của mục.
func TestThanhLoc_NhanNamDungMuc(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	hop := catID(t, s, "SẮT THÉP", "SẮT HỘP")
	dd := attrID(t, s, "ĐỘ DÀY")
	var brand int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM brands WHERE name = 'DST Cường Phát Sài Gòn'`).Scan(&brand); err != nil {
		t.Fatal(err)
	}
	q := url.Values{"category": {fmt.Sprint(hop)}, "brand": {fmt.Sprint(brand)}, "attr": {fmt.Sprintf("%d:1.2mm", dd)}, "q": {"sat"}}
	_, body := get(staff, "/products", q)

	cat, br, at := fsec(t, body, "category"), fsec(t, body, "brand"), fsec(t, body, "attr")
	if c := chips(cat); len(c) != 1 || c["SẮT HỘP"] == "" {
		t.Errorf("nhãn nhóm: %v", c)
	}
	if c := chips(br); len(c) != 1 || c["DST Cường Phát Sài Gòn"] == "" {
		t.Errorf("nhãn thương hiệu: %v", c)
	}
	if c := chips(at); len(c) != 1 || c["1.2mm"] == "" {
		t.Errorf("nhãn thuộc tính: %v", c)
	}
	// Nhãn 1.2mm nằm trong dòng ĐỘ DÀY, tên thuộc tính ghi trên ô.
	row := at[strings.Index(at, `data-attr="`+fmt.Sprint(dd)+`"`):]
	if k := strings.Index(row[1:], `data-attr="`); k >= 0 {
		row = row[:k+1]
	}
	if !strings.Contains(row, `<div class="attr-name">ĐỘ DÀY</div>`) || len(chips(row)) != 1 {
		t.Errorf("dòng ĐỘ DÀY: %s", row)
	}
	for name, sec := range map[string]string{"category": cat, "brand": br, "attr": at} {
		if !strings.Contains(sec, "Bỏ chọn") {
			t.Errorf("mục %s đang chọn mà thiếu Bỏ chọn", name)
		}
	}
	// Tiêu chí 5: × bỏ đúng lựa chọn đó, giữ các lựa chọn khác và chữ đang tìm.
	rm, _ := url.Parse(chips(br)["DST Cường Phát Sài Gòn"])
	if rm.Path != "/products" || rm.Query().Has("brand") || rm.Query().Get("q") != "sat" ||
		rm.Query().Get("category") != fmt.Sprint(hop) || rm.Query().Get("attr") != fmt.Sprintf("%d:1.2mm", dd) {
		t.Errorf("link bỏ thương hiệu: %s", rm)
	}
	reset := regexp.MustCompile(`<a class="fsec-reset" href="([^"]*)"`).FindStringSubmatch(at)
	if reset == nil {
		t.Fatalf("Bỏ chọn thuộc tính: %s", at)
	}
	if u, _ := url.Parse(reset[1]); u.Query().Has("attr") || u.Query().Get("brand") != fmt.Sprint(brand) {
		t.Errorf("Bỏ chọn thuộc tính chỉ bỏ thuộc tính: %s", u)
	}
}

// Tiêu chí 3: chọn cả nhóm lớn thì một nhãn tên nhóm lớn; bỏ nhãn đó thì bỏ cả nhóm con.
func TestThanhLoc_NhanGopNhomLon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	sat, hop := catID(t, s, "", "SẮT THÉP"), catID(t, s, "SẮT THÉP", "SẮT HỘP")
	lanh := catID(t, s, "TÔN - MÁI", "TÔN LẠNH")
	_, body := get(staff, "/products", url.Values{"category": {fmt.Sprint(sat), fmt.Sprint(hop), fmt.Sprint(lanh)}})
	cat := fsec(t, body, "category")
	c := chips(cat)
	if len(c) != 2 || c["SẮT THÉP"] == "" || c["TÔN LẠNH"] == "" {
		t.Fatalf("nhãn gộp: %v", c)
	}
	u, _ := url.Parse(c["SẮT THÉP"])
	if got := u.Query()["category"]; len(got) != 1 || got[0] != fmt.Sprint(lanh) {
		t.Errorf("bỏ SẮT THÉP phải bỏ cả SẮT HỘP: %v", got)
	}
	if !strings.Contains(cat, fmt.Sprintf(`value="%d" checked`, sat)) || !strings.Contains(cat, fmt.Sprintf(`value="%d" checked`, hop)) {
		t.Error("ô nhóm đã chọn phải tick sẵn")
	}
}

// Tiêu chí 7: hiện 4 thuộc tính nhiều hàng nhất; thuộc tính đang chọn luôn hiện; còn lại sau "Thêm".
func TestThanhLoc_ThuocTinhGon(t *testing.T) {
	opts := []catalog.AttributeOption{
		{ID: 1, Name: "A", Products: 5}, {ID: 2, Name: "B", Products: 50}, {ID: 3, Name: "C", Products: 9},
		{ID: 4, Name: "D", Products: 40}, {ID: 5, Name: "E", Products: 1}, {ID: 6, Name: "F", Products: 30},
	}
	shown, more := splitAttrs(opts, map[int64]bool{5: true})
	name := func(l []catalog.AttributeOption) string {
		var s []string
		for _, o := range l {
			s = append(s, o.Name)
		}
		return strings.Join(s, "")
	}
	// 4 cái nhiều hàng nhất (B, D, F, C) + E đang chọn; giữ thứ tự tên trong mỗi phần.
	if name(shown) != "BCDEF" || name(more) != "A" {
		t.Fatalf("hiện %s, thêm %s", name(shown), name(more))
	}
}

// Địa chỉ chỉ ghi nhóm lớn (app.js bỏ nhóm con khi đã chọn nhóm trên, cho gọn): nhóm con vẫn tick sẵn;
// nhãn ghi giá trị để app.js bỏ đúng ô.
func TestThanhLoc_NhomConTickTheoNhomLon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	sat, hop := catID(t, s, "", "SẮT THÉP"), catID(t, s, "SẮT THÉP", "SẮT HỘP")
	_, body := get(staff, "/products", url.Values{"category": {fmt.Sprint(sat)}})
	cat := fsec(t, body, "category")
	if !strings.Contains(cat, fmt.Sprintf(`value="%d" checked`, hop)) {
		t.Error("SẮT HỘP phải tick theo SẮT THÉP")
	}
	if !strings.Contains(cat, fmt.Sprintf(`data-chip="%d"`, sat)) {
		t.Errorf("nhãn thiếu data-chip: %s", cat)
	}
}

// Review T086: link cũ có nhóm không còn (đã xóa) vẫn lọc theo nhóm đó, nên phải có nhãn để bỏ, không
// thì danh sách trống mà không biết vì sao.
func TestThanhLoc_NhomKhongCon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	_, body := get(staff, "/products", url.Values{"category": {"999999999"}, "q": {"sat"}})
	c := chips(fsec(t, body, "category"))
	u, ok := c["Nhóm không còn"]
	if !ok {
		t.Fatalf("thiếu nhãn nhóm không còn: %v", c)
	}
	if p, _ := url.Parse(u); p.Query().Has("category") || p.Query().Get("q") != "sat" {
		t.Errorf("bỏ nhãn: %s", u)
	}
}
