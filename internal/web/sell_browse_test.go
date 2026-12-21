package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// T088 (phần máy chủ): khung lọc GET /sell/browse (AC 11.15): cây nhóm, thuộc tính của nhóm đã chọn, ô lọc
// chữ, lưới hàng chia trang. So với cơ sở dữ liệu mẫu thật, không so với số viết tay, để bắt lọc thiếu,
// thừa (quên nhóm con, lấy hàng ngừng bán, thuộc tính của nhóm khác).

var cellRe = regexp.MustCompile(`data-add="(\d+)"`)

func browseCells(body string) []string {
	var out []string
	for _, m := range cellRe.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// subtreeProducts: mã các hàng đang bán (chưa xóa) trong nhóm cat và mọi nhóm con.
func subtreeProducts(t *testing.T, s *Server, cats ...int64) map[string]bool {
	t.Helper()
	rows, err := s.DB.Query(context.Background(), `WITH RECURSIVE cat AS (SELECT id FROM categories WHERE id = ANY($1)
			UNION SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id)
		SELECT p.id FROM products p WHERE p.category_id IN (SELECT id FROM cat) AND p.deleted_at IS NULL AND p.status = 'active'`, cats)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out[fmt.Sprint(id)] = true
	}
	return out
}

// allPages lấy mọi ô hàng qua các trang của khung lọc với tham số q.
func allPages(t *testing.T, c *client, q url.Values) []string {
	t.Helper()
	var all []string
	for page := 1; page < 200; page++ {
		q.Set("page", fmt.Sprint(page))
		code, body := get(c, "/sell/browse", q, hxSell...)
		if code != http.StatusOK {
			t.Fatalf("%v: %d %s", q, code, body)
		}
		cells := browseCells(body)
		if len(cells) > sellBrowsePage {
			t.Fatalf("trang %d có %d ô, quá %d", page, len(cells), sellBrowsePage)
		}
		all = append(all, cells...)
		if !strings.Contains(body, fmt.Sprintf(`data-page-next="%d"`, page+1)) {
			return all
		}
	}
	t.Fatal("chia trang không dừng")
	return nil
}

func sameSet(t *testing.T, what string, got []string, want map[string]bool) {
	t.Helper()
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Errorf("%s: hàng %s lặp", what, id)
		}
		seen[id] = true
		if !want[id] {
			t.Errorf("%s: thừa hàng %s", what, id)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s: thiếu hàng %s", what, id)
		}
	}
}

func TestUS11_Sell_KhungLoc(t *testing.T) {
	s, _, staff := sellServer(t)
	ctx := context.Background()
	tamOp, nano := catID(t, s, "", "TẤM ỐP - TRẦN - VÁCH"), catID(t, s, "TẤM ỐP - TRẦN - VÁCH", "TẤM ỐP NANO")

	// Không chọn gì: cây có nhóm lớn và nhóm con; chưa có thuộc tính (chọn nhóm trước); lưới chia trang.
	code, body := get(staff, "/sell/browse", nil, hxSell...)
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("khung lọc: %d, phải là mảnh", code)
	}
	for _, id := range []int64{tamOp, nano} {
		if !strings.Contains(body, fmt.Sprintf(`name="groups" value="%d"`, id)) {
			t.Errorf("cây nhóm thiếu ô tick nhóm %d", id)
		}
	}
	if strings.Contains(body, `name="attr"`) {
		t.Error("chưa chọn nhóm mà đã bày thuộc tính")
	}
	if n := len(browseCells(body)); n != sellBrowsePage {
		t.Errorf("trang đầu %d ô, muốn %d", n, sellBrowsePage)
	}

	// Nhóm lớn gồm mọi nhóm con (qua mọi trang, không thiếu không thừa); nhóm con hiện đã tick, khóa.
	q := url.Values{"groups": {fmt.Sprint(tamOp)}}
	sameSet(t, "nhóm TẤM ỐP", allPages(t, staff, q), subtreeProducts(t, s, tamOp))
	_, body = get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(tamOp)}}, hxSell...)
	if !regexp.MustCompile(fmt.Sprintf(`name="groups" value="%d"[^>]*checked[^>]*disabled`, nano)).MatchString(body) {
		t.Error("tick nhóm lớn: nhóm con TẤM ỐP NANO chưa hiện tick và khóa")
	}

	// Thuộc tính: chỉ các thuộc tính hàng trong nhóm đã chọn đang dùng, giá trị cũng chỉ của nhóm đó.
	_, body = get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(nano)}}, hxSell...)
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT pa.attribute_id, pa.value FROM product_attributes pa JOIN products p ON p.id = pa.product_id
		WHERE p.category_id = $1 AND p.deleted_at IS NULL AND p.status = 'active'`, nano)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for rows.Next() {
		var id int64
		var v string
		if err := rows.Scan(&id, &v); err != nil {
			t.Fatal(err)
		}
		want[fmt.Sprintf("%d:%s", id, v)] = true
	}
	rows.Close()
	var got []string
	for _, m := range regexp.MustCompile(`name="attr" value="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		got = append(got, htmlUnescape(m[1]))
	}
	sameSet(t, "thuộc tính nhóm NANO", got, want)
	if len(want) == 0 {
		t.Fatal("dữ liệu mẫu: nhóm NANO không có thuộc tính")
	}

	// Lọc theo một giá trị thuộc tính (và nhóm): chỉ hàng có giá trị đó.
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pick := keys[0]
	var attrID int64
	var val string
	fmt.Sscanf(pick, "%d:", &attrID)
	val = pick[strings.Index(pick, ":")+1:]
	rows, err = s.DB.Query(ctx, `SELECT p.id FROM products p JOIN product_attributes pa ON pa.product_id = p.id
		WHERE p.category_id = $1 AND pa.attribute_id = $2 AND pa.value = $3 AND p.deleted_at IS NULL AND p.status = 'active'`, nano, attrID, val)
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := map[string]bool{}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		wantIDs[fmt.Sprint(id)] = true
	}
	rows.Close()
	sameSet(t, "lọc "+pick, allPages(t, staff, url.Values{"groups": {fmt.Sprint(nano)}, "attr": {pick}}), wantIDs)

	// Thuộc tính còn tick mà không thuộc nhóm đang chọn (bỏ tick nhóm, đổi nhóm): bỏ qua, không lọc ngầm.
	xm := catID(t, s, "", "XI MĂNG")
	sameSet(t, "đổi nhóm còn thuộc tính cũ", allPages(t, staff, url.Values{"groups": {fmt.Sprint(xm)}, "attr": {pick}}), subtreeProducts(t, s, xm))
	var active int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM products WHERE deleted_at IS NULL AND status = 'active'`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if _, body := get(staff, "/sell/browse", url.Values{"attr": {pick}}, hxSell...); !strings.Contains(body, fmt.Sprintf("%d hàng", active)) || strings.Contains(body, `name="attr"`) {
		t.Errorf("bỏ hết nhóm còn thuộc tính: muốn cả %d hàng, không bày thuộc tính", active)
	}

	// Ô lọc chữ (không dấu, mã) cùng nhóm.
	cells := allPages(t, staff, url.Values{"groups": {fmt.Sprint(tamOp)}, "q": {"nano9-394"}})
	pid := productID(t, s, "NANO9-394")
	if len(cells) == 0 || cells[0] != fmt.Sprint(pid) {
		t.Errorf("lọc chữ nano9-394: %v, muốn NANO9-394 (%d) đứng đầu", cells, pid)
	}
	if got := allPages(t, staff, url.Values{"groups": {fmt.Sprint(catID(t, s, "", "XI MĂNG"))}, "q": {"nano9-394"}}); len(got) != 0 {
		t.Errorf("lọc chữ trong nhóm XI MĂNG vẫn ra %v", got)
	}

	// Ô hàng: tên, mã, thuộc tính, giá lẻ / đơn vị, chỗ ảnh.
	_, body = get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(nano)}, "q": {"NANO9-394"}}, hxSell...)
	cell := body[strings.Index(body, fmt.Sprintf(`data-add="%d"`, pid)):]
	cell = cell[:strings.Index(cell, "</button>")]
	var name string
	if err := s.DB.QueryRow(ctx, `SELECT name FROM products WHERE id = $1`, pid).Scan(&name); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"NANO9-394", name, "37.000", "/mét", `class="img`} {
		if !strings.Contains(cell, w) {
			t.Errorf("ô hàng NANO9-394 thiếu %q: %s", w, cell)
		}
	}

	// Nhóm lớn (không có hàng trực tiếp): thuộc tính của mọi nhóm con.
	_, body = get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(tamOp)}}, hxSell...)
	sameSet(t, "thuộc tính nhóm TẤM ỐP", attrsShown(body), attrsWant(t, s, tamOp))

	// Hàng ngừng bán không hiện, giá trị thuộc tính chỉ hàng đó dùng cũng không.
	before := attrsWant(t, s, nano)
	if _, err := s.DB.Exec(ctx, `UPDATE products SET status = 'discontinued' WHERE id = $1`, pid); err != nil {
		t.Fatal(err)
	}
	after := attrsWant(t, s, nano)
	if len(after) >= len(before) {
		t.Fatal("dữ liệu mẫu: NANO9-394 không có giá trị thuộc tính riêng, đổi cách thử")
	}
	_, body = get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(nano)}}, hxSell...)
	sameSet(t, "thuộc tính sau khi ngừng bán NANO9-394", attrsShown(body), after)
	for _, id := range allPages(t, staff, url.Values{"groups": {fmt.Sprint(nano)}}) {
		if id == fmt.Sprint(pid) {
			t.Error("hàng ngừng bán vẫn hiện trong khung lọc")
		}
	}

	// Trang quá số trang: trang cuối; tham số sai: 422 kèm lời báo.
	_, last := get(staff, "/sell/browse", url.Values{"groups": {fmt.Sprint(nano)}, "page": {"99"}}, hxSell...)
	if len(browseCells(last)) == 0 {
		t.Error("trang 99: không có ô nào, muốn trang cuối")
	}
	for _, bad := range []url.Values{{"groups": {"abc"}}, {"attr": {"5"}}, {"attr": {"x:1"}}, {"page": {"-1"}}} {
		if code, _ := get(staff, "/sell/browse", bad, hxSell...); code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d, muốn 422", bad, code)
		}
	}
}

// attrsShown: các "mã:giá trị" thuộc tính bày trong khung lọc.
func attrsShown(body string) []string {
	var got []string
	for _, m := range regexp.MustCompile(`name="attr" value="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		got = append(got, htmlUnescape(m[1]))
	}
	return got
}

// attrsWant: các "mã:giá trị" mà hàng đang bán trong nhóm cats (gồm nhóm con) dùng.
func attrsWant(t *testing.T, s *Server, cats ...int64) map[string]bool {
	t.Helper()
	rows, err := s.DB.Query(context.Background(), `WITH RECURSIVE cat AS (SELECT id FROM categories WHERE id = ANY($1)
			UNION SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id)
		SELECT DISTINCT pa.attribute_id, pa.value FROM product_attributes pa JOIN products p ON p.id = pa.product_id
		WHERE p.category_id IN (SELECT id FROM cat) AND p.deleted_at IS NULL AND p.status = 'active'`, cats)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := map[string]bool{}
	for rows.Next() {
		var id int64
		var v string
		if err := rows.Scan(&id, &v); err != nil {
			t.Fatal(err)
		}
		want[fmt.Sprintf("%d:%s", id, v)] = true
	}
	return want
}

func htmlUnescape(s string) string {
	return strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&#34;", `"`, "&#39;", "'", "&quot;", `"`).Replace(s)
}

// AC 11.13: ô tìm hiện tối đa 30 hàng khớp (sắt hộp có hơn 100 hàng trong dữ liệu mẫu).
func TestUS11_OTim30Hang(t *testing.T) {
	_, _, staff := sellServer(t)
	_, body := get(staff, "/sales/products", url.Values{"q": {"sat hop"}}, "Accept", "application/json")
	if n := strings.Count(body, `"id":`); n != 30 {
		t.Errorf("tìm \"sat hop\": %d hàng, muốn 30", n)
	}
}
