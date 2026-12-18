package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

func id(t *testing.T, tx pgx.Tx, sql string, args ...any) int64 {
	t.Helper()
	var v int64
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func exec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// seedSatHop ghi thẳng bằng SQL hàng SH-2X4-12 như tiêu chí 2.2, và một hàng chế biến dùng nguyên
// liệu, để test phần đọc mà chưa cần phần ghi.
func seedSatHop(t *testing.T, tx pgx.Tx) (satHop, tonPhang, tonSong int64) {
	ctx := context.Background()
	op := newOp(t, tx)
	cat, err := catalog.EnsureCategoryPath(ctx, tx, op, "SẮT THÉP>>SẮT HỘP")
	if err != nil {
		t.Fatal(err)
	}
	brand, _ := catalog.EnsureBrand(ctx, tx, op, "DST Cường Phát Sài Gòn")
	cay, _ := catalog.EnsureUnit(ctx, tx, op, "cây")
	m, _ := catalog.EnsureUnit(ctx, tx, op, "m")
	kt, _ := catalog.EnsureAttribute(ctx, tx, op, "KÍCH THƯỚC")
	dd, _ := catalog.EnsureAttribute(ctx, tx, op, "ĐỘ DÀY")
	fam := id(t, tx, `INSERT INTO product_families (code, name, category_id, brand_id) VALUES ('SH-13X26-9', 'Sắt hộp chữ nhật mạ kẽm Cường Phát', $1, $2) RETURNING id`, cat, brand)
	satHop = id(t, tx, `INSERT INTO products (code, name, category_id, brand_id, base_unit_id, weight_kg, family_id)
		VALUES ('SH-2X4-12', 'Sắt hộp chữ nhật mạ kẽm Cường Phát', $1, $2, $3, 5.94, $4) RETURNING id`, cat, brand, cay, fam)
	// Ảnh (FR-038, sửa 14/12/2026): 2 ảnh trong kho, gắn theo thứ tự 2 rồi 1 để kiểm đọc đúng thứ tự.
	exec(t, tx, `INSERT INTO images (key, width, height) VALUES (repeat('a', 64), 10, 10), (repeat('b', 64), 20, 20)`)
	exec(t, tx, `INSERT INTO product_images (product_id, position, image_key, source_url, created_by)
		VALUES ($1, 2, repeat('a', 64), 'https://a/1.jpg', $2), ($1, 1, repeat('b', 64), 'https://a/2.jpg', $2)`, satHop, op.ActorID)
	exec(t, tx, `INSERT INTO product_codes (code, product_id, kind) VALUES ('SH-2X4-12', $1, 'current'), ('SH-2X4-12-OLD', $1, 'former')`, satHop)
	exec(t, tx, `INSERT INTO product_attributes (product_id, attribute_id, value, position) VALUES ($1, $2, '1.2mm', 1), ($1, $3, '20x40mm', 0)`, satHop, dd, kt)
	pu := id(t, tx, `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 6) RETURNING id`, satHop, m)
	exec(t, tx, `INSERT INTO product_codes (code, product_id, product_unit_id, kind) VALUES ('SH-2X4-12-MET', $1, $2, 'kiotviet_unit')`, satHop, pu)
	exec(t, tx, `INSERT INTO barcodes (barcode, product_id) VALUES ('0893000000012', $1)`, satHop)
	exec(t, tx, `INSERT INTO barcodes (barcode, product_id, product_unit_id) VALUES ('0893000000099', $1, $2)`, satHop, pu)

	tonPhang = id(t, tx, `INSERT INTO products (code, name, category_id, base_unit_id) VALUES ('TON-HS-PHANG-4D', 'Tôn lạnh phẳng', $1, $2) RETURNING id`, cat, m)
	exec(t, tx, `INSERT INTO product_codes (code, product_id, kind) VALUES ('TON-HS-PHANG-4D', $1, 'current')`, tonPhang)
	tonSong = id(t, tx, `INSERT INTO products (code, name, category_id, base_unit_id, status) VALUES ('TON-HS-SV-4D', 'Tôn 9 sóng vuông', $1, $2, 'discontinued') RETURNING id`, cat, m)
	exec(t, tx, `INSERT INTO product_codes (code, product_id, kind) VALUES ('TON-HS-SV-4D', $1, 'current')`, tonSong)
	exec(t, tx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, tonSong, tonPhang)
	return
}

func TestGetProduct_DuTruong(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	satHop, _, _ := seedSatHop(t, tx)
	p, err := catalog.GetProduct(ctx, tx, satHop)
	if err != nil {
		t.Fatal(err)
	}
	if p.Code != "SH-2X4-12" || p.Name != "Sắt hộp chữ nhật mạ kẽm Cường Phát" || p.CategoryPath != "SẮT THÉP>>SẮT HỘP" ||
		p.Brand != "DST Cường Phát Sài Gòn" || p.BaseUnit != "cây" || p.FamilyCode != "SH-13X26-9" {
		t.Fatalf("p = %+v", p)
	}
	if w, _ := units.FormatDecimal(p.WeightKg); w != "5.94" {
		t.Fatalf("trọng lượng %s", w)
	}
	if len(p.Images) != 2 || p.Images[0].SourceURL != "https://a/2.jpg" || p.Images[1].Width != 10 || p.Barcode != "0893000000012" {
		t.Fatalf("ảnh %v, mã vạch %q", p.Images, p.Barcode)
	}
	if len(p.Attributes) != 2 || p.Attributes[0].Name != "KÍCH THƯỚC" || p.Attributes[0].Value != "20x40mm" || p.Attributes[1].Name != "ĐỘ DÀY" {
		t.Fatalf("thuộc tính theo thứ tự: %+v", p.Attributes)
	}
	if len(p.Units) != 1 {
		t.Fatalf("đơn vị: %+v", p.Units)
	}
	u := p.Units[0]
	if u.Unit != "m" || u.BigSide != units.BigBase || u.Sentence(p.BaseUnit) != "1 cây = 6 m" || u.Barcode != "0893000000099" ||
		len(u.OldCodes) != 1 || u.OldCodes[0] != "SH-2X4-12-MET" {
		t.Fatalf("đơn vị m: %+v", u)
	}
	if len(p.OldCodes) != 1 || p.OldCodes[0] != "SH-2X4-12-OLD" {
		t.Fatalf("mã cũ: %v", p.OldCodes)
	}
	got, err := p.UnitSet().Convert(units.MustDecimal("12"), "m", "cây")
	if err != nil || got.RatString() != "2" {
		t.Fatalf("12 m = %v cây, %v", got, err)
	}
}

func TestGetProduct_CongThuc(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	_, _, tonSong := seedSatHop(t, tx)
	p, err := catalog.GetProduct(ctx, tx, tonSong)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Recipes) == 0 || p.Recipes[0].MaterialCode != "TON-HS-PHANG-4D" || p.Recipes[0].Qty.RatString() != "1" {
		t.Fatalf("công thức: %+v", p.Recipes)
	}
	if p.Status != catalog.StatusDiscontinued {
		t.Fatalf("trạng thái %q", p.Status)
	}
}

func TestGetProductByCode_KhongPhanBietHoaThuong(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	satHop, _, _ := seedSatHop(t, tx)
	p, err := catalog.GetProductByCode(ctx, tx, "sh-2x4-12")
	if err != nil || p.ID != satHop {
		t.Fatalf("got %v %v", p, err)
	}
	if _, err := catalog.GetProductByCode(ctx, tx, "KHONG-CO"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

// ListProducts: mọi hàng chưa xóa (cả đã ngừng), sắp theo mã.
func TestListProducts(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	satHop, _, _ := seedSatHop(t, tx)
	ps, err := catalog.ListProducts(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, p := range ps {
		codes = append(codes, p.Code)
	}
	want := []string{"SH-2X4-12", "TON-HS-PHANG-4D", "TON-HS-SV-4D"}
	if len(codes) != 3 || codes[0] != want[0] || codes[1] != want[1] || codes[2] != want[2] {
		t.Fatalf("got %v", codes)
	}
	exec(t, tx, `UPDATE products SET deleted_at = now() WHERE id = $1`, satHop)
	ps, _ = catalog.ListProducts(ctx, tx)
	if len(ps) != 2 {
		t.Fatalf("hàng đã xóa không được có, got %d", len(ps))
	}
}

// data-model.md products.attr_signature: chuẩn hóa thuộc tính đã sắp xếp, không phân biệt hoa thường,
// có dấu hay không; data-model.md products.search_text: tên + giá trị thuộc tính, không dấu.
func TestAttrSignatureVaSearchText(t *testing.T) {
	a := []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: "1.2mm"}}
	b := []catalog.Attr{{Name: "độ dày", Value: "1.2MM"}, {Name: "kích thước", Value: "20X40mm"}}
	if catalog.AttrSignature(a) != catalog.AttrSignature(b) {
		t.Fatalf("%q != %q", catalog.AttrSignature(a), catalog.AttrSignature(b))
	}
	c := []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: "1.4mm"}}
	if catalog.AttrSignature(a) == catalog.AttrSignature(c) {
		t.Fatal("thuộc tính khác phải khác chữ ký")
	}
	if catalog.AttrSignature(nil) != "" {
		t.Fatal("không thuộc tính: chữ ký trống")
	}
	got := catalog.SearchText("Sắt hộp chữ nhật mạ kẽm", a)
	if got != "sat hop chu nhat ma kem 20x40mm 1.2mm" {
		t.Fatalf("search_text = %q", got)
	}
}
