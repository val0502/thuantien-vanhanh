package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"thuantien/internal/audit"
	"thuantien/internal/catalog"
	"thuantien/internal/images"
)

// makeFamily đưa SH-2X4-12 vào nhóm cùng loại SH-2X4; trả id nhóm.
func makeFamily(t *testing.T, s *Server) int64 {
	t.Helper()
	ctx := context.Background()
	p, err := catalog.GetProductByCode(ctx, s.DB, "SH-2X4-12")
	if err != nil {
		t.Fatal(err)
	}
	in := p.Input()
	in.FamilyCode = "SH-2X4"
	if err := catalog.UpdateProduct(ctx, s.DB, ownerOp(t, s), p.ID, in); err != nil {
		t.Fatal(err)
	}
	p, _ = catalog.GetProductByCode(ctx, s.DB, "SH-2X4-12")
	return *p.FamilyID
}

func ownerOp(t *testing.T, s *Server) catalog.Op {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE username = 'chu'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return catalog.Op{ActorID: id}
}

// newProductForm là form thêm hàng hợp lệ.
func newProductForm(code string) url.Values {
	return url.Values{
		"code": {code}, "name": {"Sắt ống mạ kẽm"}, "category": {"SẮT THÉP>>SẮT ỐNG"}, "brand": {"Hoa Sen"},
		"base_unit": {"cây"}, "weight_kg": {"11.15"}, "barcode": {""}, "description": {""},
		"attr_name": {"ĐƯỜNG KÍNH", "ĐỘ DÀY", ""}, "attr_value": {"phi 60", "1.4mm", ""},
		"unit_name": {"mét", ""}, "unit_side": {"base", "base"}, "unit_factor": {"6", ""}, "unit_barcode": {"", ""},
	}
}

// Tiêu chí 4.9: "+ Thêm hàng" mở form trong popup (mảnh), mở thẳng là trang đủ.
func TestUS4_FormThem(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)

	code, body := get(owner, "/products/new", nil, hx...)
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("popup: %d %s", code, body)
	}
	for _, want := range []string{`hx-post="/products"`, `name="code"`, `name="name"`, `name="category"`, `name="base_unit"`,
		`name="attr_name"`, `name="unit_name"`, "data-close"} {
		if !strings.Contains(body, want) {
			t.Errorf("form thiếu %s", want)
		}
	}
	if code, body := get(owner, "/products/new", nil); code != http.StatusOK || !strings.Contains(body, "<html") {
		t.Fatalf("trang đủ: %d", code)
	}

	// ?family={id}: điền sẵn tên, nhóm, thương hiệu của nhóm, khóa không cho sửa ở đây.
	fam := makeFamily(t, s)
	_, body = get(owner, fmt.Sprintf("/products/new?family=%d", fam), nil, hx...)
	for _, want := range []string{`value="SH-2X4"`, `value="Sắt hộp chữ nhật mạ kẽm Cường Phát"`, `value="SẮT THÉP&gt;&gt;SẮT HỘP"`,
		`value="DST Cường Phát Sài Gòn"`, "readonly", `value="KÍCH THƯỚC"`} {
		if !strings.Contains(body, want) {
			t.Errorf("thêm vào nhóm: thiếu %s", want)
		}
	}
	if code, _ := get(owner, "/products/new?family=999999", nil, hx...); code != http.StatusNotFound {
		t.Errorf("nhóm không có: %d", code)
	}
}

// Tiêu chí 4.1, 4.9: lưu lỗi thì 422, lỗi dưới đúng ô, giữ chữ đã gõ, không ghi; lưu được thì báo
// catalog-changed.
func TestUS4_AC9_ThemQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	before := productCount(t, s)

	f := newProductForm("sh-2x4-12-met")
	f.Set("name", "Tên gõ dở")
	rec := owner.do("POST", "/products", f, hx...)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(body, "<html") {
		t.Fatalf("trùng mã: %d %s", rec.Code, body)
	}
	if !strings.Contains(body, `value="sh-2x4-12-met"`) || !strings.Contains(body, `value="Tên gõ dở"`) || !strings.Contains(body, `value="phi 60"`) {
		t.Errorf("không giữ chữ đã gõ: %s", body)
	}
	// Lỗi nằm ngay sau ô mã (trước ô kế tiếp).
	i, j := strings.Index(body, `name="code"`), strings.Index(body, `name="name"`)
	if e := strings.Index(body, "đã thuộc hàng SH-2X4-12"); i < 0 || e < i || e > j {
		t.Errorf("lỗi mã không nằm dưới ô mã: %d %d %d", i, e, j)
	}
	if rec.Header().Get("HX-Trigger") != "" || productCount(t, s) != before {
		t.Fatalf("lỗi mà vẫn ghi")
	}

	// Số sai: lỗi ở ô trọng lượng.
	f = newProductForm("SO-60-14")
	f.Set("weight_kg", "11,15")
	rec = owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "dấu chấm") {
		t.Fatalf("số sai: %d %s", rec.Code, rec.Body.String())
	}

	// Lưu được: popup đóng, bảng tải lại.
	rec = owner.do("POST", "/products", newProductForm("so-60-14"), hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "catalog-changed") || rec.Header().Get("HX-Reswap") != "none" {
		t.Fatalf("lưu: %d %q %s", rec.Code, rec.Header().Get("HX-Trigger"), rec.Body.String())
	}
	p, err := catalog.GetProductByCode(context.Background(), s.DB, "SO-60-14")
	if err != nil {
		t.Fatal(err)
	}
	if p.Brand != "Hoa Sen" || len(p.Attributes) != 2 || len(p.Units) != 1 || p.Units[0].Sentence(p.BaseUnit) != "1 cây = 6 mét" || catalog.DecimalText(p.WeightKg) != "11.15" {
		t.Fatalf("hàng ghi sai: %+v", p)
	}
	// Mở thẳng (không htmx): lưu xong chuyển về danh sách tìm đúng hàng.
	rec = owner.do("POST", "/products", newProductForm("SO-60-18"))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/products?q=SO-60-18" {
		t.Fatalf("trang đủ: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// Hàng chế biến qua form (hàng đặt qua form: TestUS4_AC12_FormTheoLoai; một hàng một loại, FR-039).
	f = newProductForm("TON-HS-SV-5D")
	f.Set("kind", "processed")
	f.Set("material", "ton-hs-phang-4d")
	f.Set("material_qty", "1.1")
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("chế biến: %d %s", rec.Code, rec.Body.String())
	}
	p, _ = catalog.GetProductByCode(context.Background(), s.DB, "TON-HS-SV-5D")
	if len(p.Recipes) == 0 || p.Recipes[0].MaterialCode != "TON-HS-PHANG-4D" || p.MadeToOrder {
		t.Fatalf("chế biến: %+v %v", p.Recipes, p.MadeToOrder)
	}
}

// Tiêu chí 4.7, 4.9: sửa trong popup; form điền sẵn; lỗi giữ chữ; lưu thì nhật ký ghi.
func TestUS4_SuaQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	path := fmt.Sprintf("/products/%d", id)

	code, body := get(owner, path+"/edit", nil, hx...)
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("form sửa: %d", code)
	}
	for _, want := range []string{`hx-post="` + path + `"`, `value="Sắt hộp chữ nhật mạ kẽm Cường Phát"`, `value="5.94"`,
		`value="m"`, `value="6"`, `value="20x40mm"`, "SH-2X4-12-MET"} {
		if !strings.Contains(body, want) {
			t.Errorf("form sửa thiếu %s", want)
		}
	}
	// Mã không sửa ở đây (đổi mã là nút riêng, câu chuyện 5).
	if strings.Contains(body, `name="code"`) && !strings.Contains(body, `name="code" value="SH-2X4-12" readonly`) {
		t.Errorf("ô mã phải chỉ đọc")
	}

	f := url.Values{
		"name": {"Sắt hộp CN mạ kẽm"}, "category": {"SẮT THÉP>>SẮT HỘP"}, "brand": {"DST Cường Phát Sài Gòn"},
		"base_unit": {"cây"}, "weight_kg": {"abc"},
		"attr_name": {"KÍCH THƯỚC", "ĐỘ DÀY"}, "attr_value": {"20x40mm", "1.2mm"},
		"unit_name": {"m"}, "unit_side": {"base"}, "unit_factor": {"6"},
	}
	rec := owner.do("POST", path, f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `value="abc"`) || !strings.Contains(rec.Body.String(), `value="Sắt hộp CN mạ kẽm"`) {
		t.Fatalf("lỗi: %d %s", rec.Code, rec.Body.String())
	}
	f.Set("weight_kg", "6.1")
	rec = owner.do("POST", path, f, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "catalog-changed") {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	p, _ := catalog.GetProduct(context.Background(), s.DB, id)
	if p.Name != "Sắt hộp CN mạ kẽm" || catalog.DecimalText(p.WeightKg) != "6.1" || len(p.Units) != 1 || len(p.Units[0].OldCodes) != 1 {
		t.Fatalf("sửa sai: %+v", p)
	}
	rows, _ := audit.List(context.Background(), s.DB, audit.Product, id)
	fields := map[string]bool{}
	for _, r := range rows {
		if r.ActorName == "chu" {
			fields[r.Field] = true
		}
	}
	if !fields["name"] || !fields["weight_kg"] || fields["units"] {
		t.Fatalf("nhật ký: %v", fields)
	}
	if code, _ := get(owner, "/products/999999/edit", nil, hx...); code != http.StatusNotFound {
		t.Errorf("hàng không có: %d", code)
	}
}

// Sửa chung nhóm cùng loại: tên, nhóm, thương hiệu đổi cho mọi hàng trong nhóm.
func TestUS4_SuaNhomCungLoaiQuaWeb(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	fam := makeFamily(t, s)
	path := fmt.Sprintf("/families/%d", fam)
	if code, body := get(staff, path, nil); code != http.StatusOK || strings.Contains(body, `hx-post="`+path+`"`) {
		t.Fatalf("nhân viên xem nhóm: %d", code)
	}
	code, body := get(owner, path, nil, hx...)
	if code != http.StatusOK || !strings.Contains(body, `hx-post="`+path+`"`) || !strings.Contains(body, "SH-2X4-12") {
		t.Fatalf("chủ xem nhóm: %d %s", code, body)
	}
	rec := owner.do("POST", path, url.Values{"name": {""}, "category": {"SẮT THÉP>>SẮT HỘP"}}, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "chưa có tên") {
		t.Fatalf("tên trống: %d", rec.Code)
	}
	rec = owner.do("POST", path, url.Values{"name": {"Sắt hộp mới"}, "category": {"SẮT THÉP>>SẮT HỘP"}, "brand": {"Hoa Sen"}}, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "catalog-changed") {
		t.Fatalf("lưu nhóm: %d %s", rec.Code, rec.Body.String())
	}
	p, _ := catalog.GetProductByCode(context.Background(), s.DB, "SH-2X4-12")
	if p.Name != "Sắt hộp mới" || p.Brand != "Hoa Sen" {
		t.Fatalf("hàng trong nhóm: %q %q", p.Name, p.Brand)
	}
}

// Danh sách chung (FR-030): ai cũng xem; chủ thêm, đổi tên; tên trùng báo lỗi.
func TestUS4_DanhSachChung(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	for _, kind := range []string{"categories", "brands", "units", "attributes"} {
		code, body := get(staff, "/lists/"+kind, nil)
		if code != http.StatusOK || strings.Contains(body, `hx-post="/lists/`+kind+`"`) {
			t.Fatalf("nhân viên xem %s: %d", kind, code)
		}
	}
	if code, _ := get(owner, "/lists/khac", nil); code != http.StatusNotFound {
		t.Fatalf("danh sách không có: %d", code)
	}
	_, body := get(owner, "/lists/brands", nil)
	if !strings.Contains(body, "Hoa Sen") || !strings.Contains(body, `hx-post="/lists/brands"`) {
		t.Fatalf("chủ xem thương hiệu: %s", body)
	}
	rec := owner.do("POST", "/lists/brands", url.Values{"name": {"Đông Á"}}, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đông Á") {
		t.Fatalf("thêm: %d %s", rec.Code, rec.Body.String())
	}
	rec = owner.do("POST", "/lists/brands", url.Values{"name": {"hoa sen"}}, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã có") || !strings.Contains(rec.Body.String(), `value="hoa sen"`) {
		t.Fatalf("trùng: %d %s", rec.Code, rec.Body.String())
	}
	var id int64
	s.DB.QueryRow(context.Background(), `SELECT id FROM brands WHERE name = 'Đông Á'`).Scan(&id)
	rec = owner.do("POST", fmt.Sprintf("/lists/brands/%d", id), url.Values{"name": {"Đông Á Group"}}, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đông Á Group") {
		t.Fatalf("đổi tên: %d %s", rec.Code, rec.Body.String())
	}
	rec = owner.do("POST", fmt.Sprintf("/lists/brands/%d", id), url.Values{"name": {"HOA SEN"}}, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã có") {
		t.Fatalf("đổi tên trùng: %d", rec.Code)
	}
	// Đơn vị viết thường; nhóm con thêm dưới nhóm cha.
	if rec := owner.do("POST", "/lists/units", url.Values{"name": {"Thùng"}}, hx...); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "thùng") {
		t.Fatalf("đơn vị: %d", rec.Code)
	}
	var sat int64
	s.DB.QueryRow(context.Background(), `SELECT id FROM categories WHERE name = 'SẮT THÉP' AND parent_id IS NULL`).Scan(&sat)
	rec = owner.do("POST", "/lists/categories", url.Values{"name": {"SẮT ỐNG"}, "parent": {fmt.Sprint(sat)}}, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SẮT ỐNG") {
		t.Fatalf("nhóm con: %d %s", rec.Code, rec.Body.String())
	}
	names, _ := catalog.LoadNames(context.Background(), s.DB)
	if !names.HasCategory("SẮT THÉP>>SẮT ỐNG") {
		t.Fatal("chưa có nhóm con SẮT THÉP>>SẮT ỐNG")
	}
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Tiêu chí 4.10: tải ảnh lên, bỏ ảnh; file sai loại, quá lớn báo ở ô ảnh; nhật ký ghi.
func TestUS4_AC10_TaiAnhLen(t *testing.T) {
	s, owner, _ := newTestServer(t)
	s.Images = &images.Store{Dir: t.TempDir()}
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	path := fmt.Sprintf("/products/%d/images", id)

	_, body := get(owner, fmt.Sprintf("/products/%d/edit", id), nil, hx...)
	if !strings.Contains(body, `hx-post="`+path+`"`) || !strings.Contains(body, `name="image"`) {
		t.Fatalf("form sửa thiếu ô ảnh")
	}

	rec := owner.upload(path, "image", "anh.png", pngBytes(t, 300, 200), hx...)
	if rec.Code != http.StatusOK {
		t.Fatalf("tải lên: %d %s", rec.Code, rec.Body.String())
	}
	p, _ := catalog.GetProduct(context.Background(), s.DB, id)
	if len(p.Images) != 1 || !strings.Contains(rec.Body.String(), "/images/"+p.Images[0].Key+"/s.jpg") {
		t.Fatalf("ảnh: %+v %s", p.Images, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "images-changed") {
		t.Errorf("phải báo danh sách nạp lại ảnh: %q", rec.Header().Get("HX-Trigger"))
	}
	key := p.Images[0].Key

	rec = owner.upload(path, "image", "a.txt", []byte("không phải ảnh"), hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "không phải ảnh JPEG, PNG hoặc WebP") {
		t.Fatalf("sai loại: %d %s", rec.Code, rec.Body.String())
	}
	big := append(pngBytes(t, 10, 10), make([]byte, images.MaxBytes)...)
	rec = owner.upload(path, "image", "to.png", big, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "10 MB") {
		t.Fatalf("quá lớn: %d %s", rec.Code, rec.Body.String())
	}

	rec = owner.do("POST", path+"/"+key+"/delete", url.Values{}, hx...)
	if rec.Code != http.StatusOK {
		t.Fatalf("bỏ ảnh: %d", rec.Code)
	}
	p, _ = catalog.GetProduct(context.Background(), s.DB, id)
	if len(p.Images) != 0 {
		t.Fatalf("còn ảnh: %+v", p.Images)
	}
	rows, _ := audit.List(context.Background(), s.DB, audit.Product, id)
	var changes []string
	for _, r := range rows {
		if r.Field == "images" {
			changes = append(changes, r.OldText()+"→"+r.NewText())
		}
	}
	if len(changes) != 2 || changes[0] != "→"+key || changes[1] != key+"→" {
		t.Fatalf("nhật ký ảnh: %v", changes)
	}
}

// Tiêu chí 3.11 (sửa 14/12/2026): nút "Sửa" trong phần chi tiết mở popup; chủ thấy, nhân viên không
// thấy, hàng đã xóa không có.
func TestUS4_NutSuaTrongChiTiet(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	row := fmt.Sprintf("/products/%d/row", id)
	btn := fmt.Sprintf(`hx-get="/products/%d/edit"`, id)
	if _, body := get(owner, row, nil, hx...); !strings.Contains(body, btn) || !strings.Contains(body, `hx-target="#popup-body"`) {
		t.Fatalf("chủ không thấy nút Sửa: %s", body)
	}
	if _, body := get(staff, row, nil, hx...); strings.Contains(body, "/edit") {
		t.Fatal("nhân viên thấy nút Sửa")
	}
	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET deleted_at = now(),
		deleted_by = (SELECT id FROM users WHERE username = 'chu') WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if code, body := get(owner, row, nil, hx...); code != http.StatusOK || strings.Contains(body, "/edit") {
		t.Fatalf("hàng đã xóa còn nút Sửa: %d", code)
	}
	if code, _ := get(owner, fmt.Sprintf("/products/%d/edit", id), nil, hx...); code != http.StatusNotFound {
		t.Fatalf("sửa hàng đã xóa: %d", code)
	}
}

// Review: lưu lỗi thì vẫn hiện mã cũ của đơn vị; mã vạch gõ ở dòng đơn vị trống không bị bỏ lặng lẽ.
func TestUS4_FormLoiGiuMaCuDonVi(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	path := fmt.Sprintf("/products/%d", productID(t, s, "SH-2X4-12"))
	f := url.Values{
		"name": {"Sắt hộp"}, "category": {"SẮT THÉP>>SẮT HỘP"}, "base_unit": {"cây"}, "weight_kg": {"x"},
		"unit_name": {"m", ""}, "unit_side": {"base", "base"}, "unit_factor": {"6", ""}, "unit_barcode": {"", "893111"},
	}
	rec := owner.do("POST", path, f, hx...)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "SH-2X4-12-MET") {
		t.Fatalf("mất mã cũ của đơn vị khi lưu lỗi: %d %s", rec.Code, body)
	}
	if !strings.Contains(body, "893111") || !strings.Contains(body, "chưa có tên đơn vị") {
		t.Fatalf("mã vạch ở dòng trống: %s", body)
	}
}

// Review: thêm nhóm con dưới nhóm cha không có thì báo lỗi ở ô, không phải lỗi máy chủ.
func TestUS4_NhomChaKhongCo(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	rec := owner.do("POST", "/lists/categories", url.Values{"name": {"X"}, "parent": {"999999"}}, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "nhóm cha không có") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

// Review: hai người cùng thêm một mã, người sau gặp chỉ mục duy nhất của cơ sở dữ liệu: báo ở ô, không 500.
func TestUS4_TrungMaLucGhi(t *testing.T) {
	err := uniqueViolation(&pgconn.PgError{Code: "23505", ConstraintName: "product_codes_live_key"})
	var fe catalog.FieldErrors
	if !errors.As(err, &fe) || !strings.Contains(fe["code"], "vừa có người") {
		t.Fatalf("mã: %v", err)
	}
	err = uniqueViolation(&pgconn.PgError{Code: "23505", ConstraintName: "brands_name_key"})
	if !errors.As(err, &fe) || fe["name"] == "" {
		t.Fatalf("tên: %v", err)
	}
	if err := uniqueViolation(errors.New("khác")); errors.As(err, &fe) {
		t.Fatal("lỗi khác không được thành lỗi ô")
	}
}
