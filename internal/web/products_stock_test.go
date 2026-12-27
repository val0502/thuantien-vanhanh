package web

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/catalogfile"
	"thuantien/internal/purchasing"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// Câu chuyện 6 của specs/006-nhap-hang (T016): cột Tồn (âm đỏ), Giá vốn (chỉ người xem được giá vốn, FR-413), Kiểm lần
// cuối; thanh lọc Tồn âm, Chưa kiểm [NH-01, KH-04].

// stockFx: SH-2X4-12 nhập 35 cây giá vốn 100.000, đã kiểm (duyệt 27/12/2026); TON-HS-PHANG-4D bán 2 m khi tồn 0 (âm).
func stockFx(t *testing.T) *pnFx {
	t.Helper()
	f := newPnFx(t)
	ctx := context.Background()
	chu := chuUser(t, f.s)
	if _, err := purchasing.CreatePurchase(ctx, f.s.DB, chu, f.s.Now(), purchasing.Input{SupplierID: f.sup.ID, ReceivedOn: f.s.Now(),
		FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("35"), Amount: 3500000}}}); err != nil {
		t.Fatal(err)
	}
	sell(t, f.s, f.ton, "2")
	c, err := stockcount.Start(ctx, f.s.DB, chu, f.s.Now(), stockcount.StartInput{ProductIDs: []int64{f.sh}})
	if err != nil {
		t.Fatal(err)
	}
	if err := stockcount.SetLine(ctx, f.s.DB, chu, c.ID, c.Lines[0].ID, stockcount.LineInput{Qty: units.MustDecimal("35")}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(ctx, f.s.DB, chu, f.s.Now(), c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Approve(ctx, f.s.DB, chu, time.Date(2026, 12, 27, 9, 0, 0, 0, vnZone), c.ID); err != nil {
		t.Fatal(err)
	}
	return f
}

func productRowHTML(t *testing.T, body string, pid int64) string {
	t.Helper()
	return regexp.MustCompile(fmt.Sprintf(`(?s)<tr data-row="/products/%d/row".*?</tr>`, pid)).FindString(body)
}

func shownProducts(body string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<tr data-row="/products/(\d+)/row"`).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// 6.1: chủ bật cột Tồn, Giá vốn, Kiểm lần cuối: số tồn (âm có lớp đỏ), giá vốn bình quân, ngày kiểm hoặc "chưa kiểm".
func TestNH6_1_CotKho(t *testing.T) {
	f := stockFx(t)
	if code := postPrefs(f.owner, url.Values{"cols": {"1"}, "col": {"name", "stock", "cost", "counted"}}); code != http.StatusNoContent {
		t.Fatalf("bật cột: %d", code)
	}
	_, body := get(f.owner, "/products", nil)
	for _, h := range []string{">Tồn<", ">Giá vốn<", ">Kiểm lần cuối<"} {
		if !strings.Contains(body, h) {
			t.Errorf("thiếu đầu cột %s", h)
		}
	}
	sh := productRowHTML(t, body, f.sh)
	for _, want := range []string{`data-stock>35<`, `data-cost>100.000<`, `data-counted>27/12/2026<`} {
		if !strings.Contains(sh, want) {
			t.Errorf("dòng SH-2X4-12 thiếu %s:\n%s", want, sh)
		}
	}
	ton := productRowHTML(t, body, f.ton)
	if !regexp.MustCompile(`class="[^"]*\bneg\b[^"]*" data-stock>-2<`).MatchString(ton) || !strings.Contains(ton, "chưa kiểm") || strings.Contains(ton, "data-cost>") && !strings.Contains(ton, "data-cost><") {
		t.Errorf("dòng TON-HS-PHANG-4D: tồn -2 đỏ, chưa kiểm, chưa có giá vốn:\n%s", ton)
	}
}

// 6.1, FR-413: nhân viên không có cột Giá vốn trong menu; gửi thẳng thì bị bỏ, các cột khác vẫn lưu; menu có nhóm Kho.
func TestNH6_1_NhanVienKhongCoGiaVon(t *testing.T) {
	f := stockFx(t)
	_, body := get(f.staff, "/products", nil)
	menu := body[strings.Index(body, "data-colmenu"):]
	menu = menu[:strings.Index(menu, "</details>")]
	if !strings.Contains(menu, "<h4>Kho</h4>") || !strings.Contains(menu, `value="stock"`) || !strings.Contains(menu, `value="counted"`) {
		t.Errorf("menu cột phải có nhóm Kho với Tồn, Kiểm lần cuối:\n%s", menu)
	}
	if strings.Contains(menu, `value="cost"`) {
		t.Error("nhân viên không được có cột Giá vốn trong menu")
	}
	if code := postPrefs(f.staff, url.Values{"cols": {"1"}, "col": {"name", "cost:120", "stock"}}); code != http.StatusNoContent {
		t.Fatalf("gửi thẳng cột Giá vốn: %d", code)
	}
	_, body = get(f.staff, "/products", nil)
	if strings.Contains(body, ">Giá vốn<") || strings.Contains(body, "data-cost") || strings.Contains(body, "100.000") {
		t.Error("nhân viên không được thấy giá vốn")
	}
	if !strings.Contains(productRowHTML(t, body, f.sh), "data-stock>35<") {
		t.Error("các cột khác vẫn lưu (Tồn)")
	}
}

// 6.1: thanh lọc Kho: Tồn âm, Chưa kiểm (tick cả hai là hoặc); hàng chế biến không có tồn riêng nên không vào.
func TestNH6_1_LocTonAmChuaKiem(t *testing.T) {
	f := stockFx(t)
	_, body := get(f.staff, "/products", nil)
	if !strings.Contains(body, `name="stock" type="checkbox" value="neg"`) || !strings.Contains(body, `name="stock" type="checkbox" value="uncounted"`) {
		t.Fatal("thanh lọc thiếu Tồn âm, Chưa kiểm")
	}
	_, body = get(f.staff, "/products", url.Values{"stock": {"neg"}})
	if got := shownProducts(body); len(got) != 1 || got[0] != id64(f.ton) {
		t.Errorf("tồn âm: %v, muốn chỉ TON-HS-PHANG-4D (%d)", got, f.ton)
	}
	_, body = get(f.staff, "/products", url.Values{"stock": {"uncounted"}, "status": {"all"}})
	got := shownProducts(body)
	var processed int64
	if err := f.s.DB.QueryRow(context.Background(), `SELECT product_id FROM product_recipes LIMIT 1`).Scan(&processed); err != nil {
		t.Fatal(err)
	}
	for _, id := range got {
		if id == id64(f.sh) || id == id64(processed) {
			t.Errorf("chưa kiểm không được có hàng %s (đã kiểm hoặc chế biến)", id)
		}
	}
	if !strings.Contains(strings.Join(got, ","), id64(f.ton)) {
		t.Error("chưa kiểm phải có TON-HS-PHANG-4D")
	}
	if rec := f.staff.do("GET", "/products?stock=x", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("lọc kho lạ: %d", rec.Code)
	}
}

// 6.1: xuất file theo bộ lọc giữ lọc kho (Tồn âm chỉ một hàng).
func TestNH6_1_XuatTheoLocKho(t *testing.T) {
	f := stockFx(t)
	rec := f.staff.do("GET", "/catalog/export?stock=neg", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("xuất: %d %s", rec.Code, rec.Body.String())
	}
	file, err := catalogfile.Read(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Products) != 1 || file.Products[0].Code != "TON-HS-PHANG-4D" {
		t.Errorf("xuất lọc tồn âm: %d hàng", len(file.Products))
	}
}

// 6.2: sửa hàng chế biến: ô Hệ số, dòng "làm 1 [đơn vị] hàng này cần [hệ số] [đơn vị] [nguyên liệu]"; thêm mới thì
// hệ số điền sẵn 1.
func TestNH6_2_HeSo(t *testing.T) {
	f := newPnFx(t)
	var pid int64
	var qty, base, mname, mbase string
	if err := f.s.DB.QueryRow(context.Background(), `SELECT p.id, r.material_qty::text, pb.name, m.name, mb.name
		FROM product_recipes r JOIN products p ON p.id = r.product_id JOIN units pb ON pb.id = p.base_unit_id
		JOIN products m ON m.id = r.material_id JOIN units mb ON mb.id = m.base_unit_id ORDER BY p.code LIMIT 1`).
		Scan(&pid, &qty, &base, &mname, &mbase); err != nil {
		t.Fatal(err)
	}
	_, body := get(f.owner, fmt.Sprintf("/products/%d/edit", pid), nil)
	if !strings.Contains(body, "Hệ số") || strings.Contains(body, "Cần bao nhiêu cho 1") {
		t.Error("khối Nguyên liệu phải có cột Hệ số")
	}
	if strings.Contains(qty, ".") {
		qty = strings.TrimRight(strings.TrimRight(qty, "0"), ".")
	}
	want := fmt.Sprintf("làm 1 %s hàng này cần %s %s %s", base, qty, mbase, mname)
	if !strings.Contains(body, want) {
		t.Errorf("thiếu dòng giải thích %q", want)
	}
	_, body = get(f.owner, "/products/new", url.Values{"kind": {"processed"}})
	if !regexp.MustCompile(`name="material_qty" value="1"`).MatchString(body) {
		t.Error("thêm hàng chế biến: hệ số điền sẵn 1")
	}
}

// 6.3: chi tiết hàng có tab Tồn kho: tồn hiện tại, sổ kho mới trước (ngày, loại, chứng từ, số, tồn sau); hàng chế
// biến báo không có tồn riêng.
func TestNH6_3_LichSuTon(t *testing.T) {
	f := stockFx(t)
	sell(t, f.s, f.sh, "3")
	rec := f.staff.do("GET", fmt.Sprintf("/products/%d/row", f.sh), nil, "HX-Request", "true")
	if !strings.Contains(rec.Body.String(), fmt.Sprintf(`hx-get="/products/%d/stock"`, f.sh)) || !strings.Contains(rec.Body.String(), "Tồn kho") {
		t.Fatalf("chi tiết hàng thiếu tab Tồn kho:\n%s", rec.Body.String())
	}
	code, body := get(f.staff, fmt.Sprintf("/products/%d/stock", f.sh), nil, "HX-Request", "true")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	rows := regexp.MustCompile(`(?s)<tr data-move>.*?</tr>`).FindAllString(html.UnescapeString(body), -1)
	if len(rows) != 2 {
		t.Fatalf("muốn 2 dòng sổ (nhập, bán; kiểm khớp không đổi tồn):\n%s", body)
	}
	for i, want := range [][]string{{"Bán", "BH000002", "-3", ">32<"}, {"Nhập hàng", "PN000001", "+35", ">35<"}} {
		for _, w := range want {
			if !strings.Contains(rows[i], w) {
				t.Errorf("dòng %d thiếu %q:\n%s", i+1, w, rows[i])
			}
		}
	}
	if !strings.Contains(body, "Tồn hiện tại") || !strings.Contains(body, "32 cây") {
		t.Errorf("thiếu tồn hiện tại 32 cây:\n%s", body)
	}
	var processed int64
	if err := f.s.DB.QueryRow(context.Background(), `SELECT product_id FROM product_recipes LIMIT 1`).Scan(&processed); err != nil {
		t.Fatal(err)
	}
	if _, body = get(f.staff, fmt.Sprintf("/products/%d/stock", processed), nil, "HX-Request", "true"); !strings.Contains(body, "không có tồn riêng") {
		t.Errorf("hàng chế biến:\n%s", body)
	}
	if code, _ := get(f.staff, "/products/999999/stock", nil); code != http.StatusNotFound {
		t.Errorf("hàng không có: %d", code)
	}
}
