package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var thRe = regexp.MustCompile(`<th[^>]*data-col="([^"]+)"[^>]*>`)

// heads trả khóa các cột của bảng theo thứ tự (thuộc tính data-col của <th>).
func heads(body string) string {
	var out []string
	for _, m := range thRe.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, " ")
}

func postPrefs(c *client, form url.Values) int {
	c.t.Helper()
	return c.do("POST", "/prefs/products", form).Code
}

// Bảng danh sách hàng, tiêu chí 4, 6 phía máy chủ (T091): bảng dựng theo cách bày của người đang đăng
// nhập; tài khoản khác không đổi; "Về mặc định"; giá trị sai bị từ chối, không ghi gì.
func TestBangDanhSach_CachBayTheoTaiKhoan(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	var doDay int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM attributes WHERE name = 'ĐỘ DÀY'`).Scan(&doDay); err != nil {
		t.Fatal(err)
	}
	const def = "code image name category unit tags"

	_, body := get(staff, "/products", nil)
	if got := heads(body); got != def {
		t.Fatalf("mặc định: %q, muốn %q", got, def)
	}

	// Bật Thương hiệu, tắt Ảnh, thêm cột ĐỘ DÀY, Mã cũ, Trọng lượng, Trạng thái; Nhóm rộng 300px.
	form := url.Values{"cols": {"1"}, "col": {"name", "category:300", "unit", "tags", "brand", fmt.Sprintf("attr:%d", doDay),
		"old_code", "weight", "status", "attrs", "barcode", "created"}}
	if code := postPrefs(staff, form); code != http.StatusNoContent {
		t.Fatalf("lưu cột: %d", code)
	}
	_, body = get(staff, "/products", nil)
	want := fmt.Sprintf("code name category unit tags brand attr:%d old_code weight status attrs barcode created", doDay)
	if got := heads(body); got != want {
		t.Fatalf("sau khi lưu: %q, muốn %q", got, want)
	}
	if !regexp.MustCompile(`<th[^>]*data-col="category"[^>]*style="width: ?300px`).MatchString(body) {
		t.Error("cột Nhóm phải rộng 300px")
	}
	for _, s := range []string{"DST Cường Phát Sài Gòn", "Hoa Sen", ">1.2mm<", "SH-2X4-12-MET", "5.94 kg", "Đang kinh doanh", "Thương hiệu", "ĐỘ DÀY"} {
		if !strings.Contains(body, s) {
			t.Errorf("thiếu %q trong bảng", s)
		}
	}
	if strings.Contains(body, `class="img-box"`) {
		t.Error("đã tắt Ảnh mà vẫn có ô ảnh")
	}
	// Tài khoản khác không bị đổi.
	if _, body := get(owner, "/products", nil); heads(body) != def {
		t.Fatalf("tài khoản khác: %q", heads(body))
	}

	// Số dòng một trang nhớ theo tài khoản: không ghi size thì theo cách bày đã lưu.
	if code := postPrefs(staff, url.Values{"size": {"50"}}); code != http.StatusNoContent {
		t.Fatalf("lưu số dòng: %d", code)
	}
	if _, body := get(staff, "/products", nil); !strings.Contains(body, `<option value="50" selected>`) || heads(body) != want {
		t.Fatal("lần sau mở phải vẫn 50 dòng một trang, giữ cột")
	}
	if _, body := get(owner, "/products", nil); !strings.Contains(body, `<option value="20" selected>`) {
		t.Fatal("tài khoản khác vẫn 20")
	}

	// Giá trị sai: từ chối, không ghi gì.
	for _, f := range []url.Values{
		{"cols": {"1"}, "col": {"xyz"}},
		{"cols": {"1"}, "col": {"code"}}, // Mã hàng luôn hiện, không lưu
		{"cols": {"1"}, "col": {"name", "name"}},
		{"cols": {"1"}, "col": {"name:49"}},
		{"cols": {"1"}, "col": {"name:801"}},
		{"cols": {"1"}, "col": {"name:abc"}},
		{"cols": {"1"}, "col": {"attr:999999"}},
		{"size": {"30"}},
		{"size": {"0"}},
	} {
		if code := postPrefs(staff, f); code != http.StatusBadRequest {
			t.Errorf("%v: %d, muốn 400", f, code)
		}
	}
	if _, body := get(staff, "/products", nil); heads(body) != want || !strings.Contains(body, `<option value="50" selected>`) {
		t.Fatalf("giá trị sai đã ghi: %q", heads(body))
	}

	// Cột không còn trong cách bày đã lưu (vd thuộc tính đã bỏ) thì bỏ qua.
	if _, err := s.DB.Exec(ctx, `UPDATE user_list_prefs SET columns = columns || '[{"key":"attr:999999"},{"key":"khong-co"}]'::jsonb
		WHERE user_id = (SELECT id FROM users WHERE username = 'thungan')`); err != nil {
		t.Fatal(err)
	}
	if code, body := get(staff, "/products", nil); code != http.StatusOK || heads(body) != want {
		t.Fatalf("cột lạ đã lưu: %d %q", code, heads(body))
	}

	// Về mặc định: 5 cột ban đầu, giữ số dòng một trang.
	if code := postPrefs(staff, url.Values{"reset": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("về mặc định: %d", code)
	}
	if _, body := get(staff, "/products", nil); heads(body) != def || !strings.Contains(body, `<option value="50" selected>`) {
		t.Fatalf("về mặc định: %q", heads(body))
	}
}

// Dòng nhóm cùng loại trải hết các cột đang hiện; hàng con xổ ra cũng theo cách bày.
func TestBangDanhSach_CachBayDongNhom(t *testing.T) {
	s, _, staff := newTestServer(t)
	fam := loadFamily(t, s)
	if code := postPrefs(staff, url.Values{"cols": {"1"}, "col": {"name", "brand"}}); code != http.StatusNoContent {
		t.Fatalf("lưu cột: %d", code)
	}
	_, body := get(staff, "/products", nil)
	if !regexp.MustCompile(fmt.Sprintf(`data-family="%d"[^>]*>\s*<td colspan="3"`, fam)).MatchString(body) {
		t.Fatalf("dòng nhóm phải trải 3 cột (Mã hàng, Tên hàng, Thương hiệu):\n%s", body)
	}
	_, body = get(staff, fmt.Sprintf("/families/%d/rows", fam), nil, "HX-Request", "true")
	if strings.Count(body, "DST Cường Phát Sài Gòn") != 3 || strings.Contains(body, `class="img-box"`) {
		t.Fatalf("hàng con phải theo cách bày (có Thương hiệu, không Ảnh):\n%s", body)
	}
}

// Nút "Cột ▾" (tiêu chí 4, T092; giao-dien.md "Bảng danh sách" mục 4): đủ cột theo nhóm, mỗi thuộc tính
// một cột; ô tick theo cách bày của người đang đăng nhập; Mã hàng tick mờ, ghi "luôn hiện"; cột mặc định
// có dấu data-default để "Về mặc định" tick lại đúng.
func TestBangDanhSach_MenuCot(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	var doDay int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM attributes WHERE name = 'ĐỘ DÀY'`).Scan(&doDay); err != nil {
		t.Fatal(err)
	}
	box := func(body, key string) string {
		m := regexp.MustCompile(`<input[^>]*value="` + regexp.QuoteMeta(key) + `"[^>]*>`).FindString(body)
		if m == "" {
			t.Fatalf("menu cột thiếu ô %q", key)
		}
		return m
	}
	_, body := get(staff, "/products", nil)
	if !strings.Contains(body, "data-colmenu") || !strings.Contains(body, "Cột ▾") {
		t.Fatal(`thiếu nút "Cột ▾"`)
	}
	// menuOf cắt đúng thẻ menu "Cột ▾" (tới </details>), không lẫn các ô khác của trang.
	menuOf := func(body string) string {
		m := body[strings.Index(body, "data-colmenu"):]
		return m[:strings.Index(m, "</details>")]
	}
	menu := menuOf(body)
	for _, g := range []string{"<h4>Cơ bản</h4>", "<h4>Mã</h4>", "<h4>Thuộc tính</h4>", "<h4>Khác</h4>", "<h4>Kho</h4>"} {
		if !strings.Contains(menu, g) {
			t.Errorf("menu cột thiếu nhóm %s", g)
		}
	}
	if code := box(menu, "code"); !strings.Contains(code, "checked") || !strings.Contains(code, "disabled") || !strings.Contains(menu, "luôn hiện") {
		t.Errorf("Mã hàng phải tick mờ, luôn hiện: %s", code)
	}
	for _, k := range []string{"image", "name", "category", "unit", "tags"} {
		if b := box(menu, k); !strings.Contains(b, "checked") || !strings.Contains(b, "data-default") {
			t.Errorf("cột mặc định %s: %s", k, b)
		}
	}
	for _, k := range []string{"brand", "barcode", "old_code", "attrs", fmt.Sprintf("attr:%d", doDay), "weight", "created", "status"} {
		if b := box(menu, k); strings.Contains(b, "checked") || strings.Contains(b, "data-default") {
			t.Errorf("cột %s không mặc định: %s", k, b)
		}
	}
	if !strings.Contains(menu, "data-cols-reset") || !strings.Contains(menu, "Về mặc định") {
		t.Error(`thiếu "Về mặc định"`)
	}
	// Thứ tự trong menu: theo nhóm, thuộc tính riêng sau cột gộp.
	keys := regexp.MustCompile(`<input[^>]*type="checkbox"[^>]*value="([^"]+)"`).FindAllStringSubmatch(menu, -1)
	var order []string
	for _, k := range keys {
		order = append(order, k[1])
	}
	if got := strings.Join(order, " "); !strings.HasPrefix(got, "code image name category brand unit tags barcode old_code attrs attr:") ||
		!strings.HasSuffix(got, "weight created status booked stock counted") { // 005: Đang đặt (nhóm Bán hàng); 006: nhóm Kho (nhân viên không có Giá vốn)
		t.Errorf("thứ tự cột trong menu: %s", got)
	}

	if code := postPrefs(staff, url.Values{"cols": {"1"}, "col": {"name", "brand:120"}}); code != http.StatusNoContent {
		t.Fatalf("lưu cột: %d", code)
	}
	_, body = get(staff, "/products", nil)
	menu = menuOf(body)
	if !strings.Contains(box(menu, "brand"), "checked") || strings.Contains(box(menu, "image"), "checked") {
		t.Error("ô tick phải theo cách bày đã lưu")
	}
	if !regexp.MustCompile(`<th[^>]*data-col="brand"[^>]*data-w="120"`).MatchString(body) {
		t.Error(`tên cột có độ rộng đã lưu phải ghi data-w (app.js gửi lại khi lưu)`)
	}
	if regexp.MustCompile(`<th[^>]*data-col="code"[^>]*>[^<]*<span class="rz"`).MatchString(body) || !strings.Contains(body, `<span class="rz"`) {
		t.Error("mép kéo độ rộng ở mọi cột trừ Mã hàng")
	}
}
