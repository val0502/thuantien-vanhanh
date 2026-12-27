package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

func newOp(t *testing.T, tx pgx.Tx) catalog.Op {
	t.Helper()
	u, err := auth.CreateUser(context.Background(), tx, "chu_catalog", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Op{ActorID: u.ID}
}

func auditCount(t *testing.T, tx pgx.Tx, et audit.EntityType) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = $1 AND action = 'create'`, string(et)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Nhóm hàng theo đường dẫn: tạo cấp còn thiếu, dùng lại cấp đã có (FR-002, tiêu chí 2.9).
func TestEnsureCategoryPath(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	id1, err := catalog.EnsureCategoryPath(ctx, tx, op, "SẮT THÉP>>SẮT HỘP")
	if err != nil {
		t.Fatal(err)
	}
	if n := auditCount(t, tx, audit.Category); n != 2 {
		t.Fatalf("tạo 2 cấp phải có 2 dòng nhật ký, got %d", n)
	}
	id2, err := catalog.EnsureCategoryPath(ctx, tx, op, " sắt thép >>sắt hộp")
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Fatal("cùng đường dẫn khác hoa thường phải ra cùng nhóm")
	}
	id3, err := catalog.EnsureCategoryPath(ctx, tx, op, "SẮT THÉP>>SẮT ỐNG")
	if err != nil {
		t.Fatal(err)
	}
	if id3 == id1 {
		t.Fatal("nhóm khác phải khác id")
	}
	if n := auditCount(t, tx, audit.Category); n != 3 {
		t.Fatalf("chỉ thêm SẮT ỐNG, got %d dòng", n)
	}
	path, err := catalog.CategoryPath(ctx, tx, id3)
	if err != nil || path != "SẮT THÉP>>SẮT ỐNG" {
		t.Fatalf("CategoryPath = %q, %v", path, err)
	}
}

// So không phân biệt hoa thường: "hoa sen" dùng lại "Hoa Sen" (contracts/mau-nhap-danh-muc.md).
func TestEnsureBrandUnitAttribute(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	b1, err := catalog.EnsureBrand(ctx, tx, op, "Hoa Sen")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := catalog.EnsureBrand(ctx, tx, op, "  hoa sen ")
	if err != nil || b1 != b2 {
		t.Fatalf("thương hiệu: %d %d %v", b1, b2, err)
	}
	u1, err := catalog.EnsureUnit(ctx, tx, op, "Cây")
	if err != nil {
		t.Fatal(err)
	}
	u2, err := catalog.EnsureUnit(ctx, tx, op, "cây")
	if err != nil || u1 != u2 {
		t.Fatalf("đơn vị: %d %d %v", u1, u2, err)
	}
	var unitName string
	if err := tx.QueryRow(ctx, `SELECT name FROM units WHERE id = $1`, u1).Scan(&unitName); err != nil || unitName != "cây" {
		t.Fatalf("đơn vị phải lưu viết thường, got %q", unitName)
	}
	a1, err := catalog.EnsureAttribute(ctx, tx, op, "ĐỘ DÀY")
	if err != nil {
		t.Fatal(err)
	}
	a2, err := catalog.EnsureAttribute(ctx, tx, op, "độ dày")
	if err != nil || a1 != a2 {
		t.Fatalf("thuộc tính: %d %d %v", a1, a2, err)
	}
	for _, et := range []audit.EntityType{audit.Brand, audit.Unit, audit.Attribute} {
		if n := auditCount(t, tx, et); n != 1 {
			t.Errorf("%s: muốn 1 dòng nhật ký tạo, got %d", et, n)
		}
	}
	if _, err := catalog.EnsureBrand(ctx, tx, op, "  "); err == nil {
		t.Fatal("tên trống phải bị từ chối")
	}
}

// LoadNames cho biết tên nào đã có, để xem trước liệt kê tên sẽ tạo mới (tiêu chí 2.9).
func TestLoadNames(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	if _, err := catalog.EnsureCategoryPath(ctx, tx, op, "SẮT THÉP>>SẮT HỘP"); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.EnsureBrand(ctx, tx, op, "Hoa Sen"); err != nil {
		t.Fatal(err)
	}
	n, err := catalog.LoadNames(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if !n.HasCategory("sắt thép>>sắt hộp") || !n.HasCategory("SẮT THÉP") || n.HasCategory("SẮT THÉP>>SẮT ỐNG") {
		t.Fatal("HasCategory sai")
	}
	if !n.HasBrand("HOA SEN") || n.HasBrand("Hoa Sem") {
		t.Fatal("HasBrand sai")
	}
	if n.HasUnit("cây") || n.HasAttribute("ĐỘ DÀY") {
		t.Fatal("tên chưa tạo mà báo có")
	}
}

// Sửa danh sách chung trên màn hình (T063, FR-030): thêm và đổi tên; tên trùng không phân biệt hoa
// thường bị từ chối; đơn vị viết thường; nhật ký ghi đổi tên.
func TestListAddRename(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	fieldErr := func(t *testing.T, err error, want string) {
		t.Helper()
		var fe catalog.FieldErrors
		if !errors.As(err, &fe) || !strings.Contains(fe["name"], want) {
			t.Fatalf("muốn lỗi ô tên chứa %q, được %v", want, err)
		}
	}

	// Thêm: tên trùng (khác hoa thường) bị từ chối.
	hs, err := catalog.AddListItem(ctx, tx, op, catalog.ListBrands, "Hoa Sen", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = catalog.AddListItem(ctx, tx, op, catalog.ListBrands, " HOA  sen ", nil)
	fieldErr(t, err, "đã có")
	_, err = catalog.AddListItem(ctx, tx, op, catalog.ListBrands, "  ", nil)
	fieldErr(t, err, "")
	// Đơn vị lưu viết thường.
	cay, err := catalog.AddListItem(ctx, tx, op, catalog.ListUnits, "Cây", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Nhóm con thêm dưới nhóm cha; cùng tên ở nhóm cha khác thì được.
	sat, err := catalog.AddListItem(ctx, tx, op, catalog.ListCategories, "SẮT THÉP", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.AddListItem(ctx, tx, op, catalog.ListCategories, "KHÁC", &sat); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.AddListItem(ctx, tx, op, catalog.ListCategories, "KHÁC", nil); err != nil {
		t.Fatal(err)
	}
	_, err = catalog.AddListItem(ctx, tx, op, catalog.ListCategories, "khác", &sat)
	fieldErr(t, err, "đã có")

	// Đổi tên.
	if err := catalog.RenameListItem(ctx, tx, op, catalog.ListBrands, hs, "Hoa Sen Group"); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.AddListItem(ctx, tx, op, catalog.ListBrands, "Đông Á", nil); err != nil {
		t.Fatal(err)
	}
	fieldErr(t, catalog.RenameListItem(ctx, tx, op, catalog.ListBrands, hs, "đông á"), "đã có")
	// Đổi hoa thường của chính nó thì được.
	if err := catalog.RenameListItem(ctx, tx, op, catalog.ListBrands, hs, "HOA SEN GROUP"); err != nil {
		t.Fatal(err)
	}
	if err := catalog.RenameListItem(ctx, tx, op, catalog.ListUnits, cay, "Cây Dài"); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM units WHERE id = $1`, cay).Scan(&name); err != nil || name != "cây dài" {
		t.Fatalf("đơn vị: %q %v", name, err)
	}
	rows, err := audit.List(ctx, tx, audit.Brand, hs)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if last.Action != audit.Update || last.Field != "name" || last.OldText() != "Hoa Sen Group" || last.NewText() != "HOA SEN GROUP" {
		t.Fatalf("nhật ký: %+v", last)
	}
	if err := catalog.RenameListItem(ctx, tx, op, catalog.ListBrands, 999999, "X"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("id không có: %v", err)
	}
}

// Đổi tên thuộc tính thì chữ để tìm và chữ ký thuộc tính của hàng tính lại (FR-011).
func TestRenameAttribute_TinhLaiHang(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	in := catalog.ProductInput{Code: "SH-1", Name: "Sắt hộp", CategoryPath: "SẮT THÉP", BaseUnit: "cây", Active: true,
		FamilyCode: "SH", Attributes: []catalog.Attr{{Name: "DAY", Value: "1.2mm"}}}
	id, err := catalog.CreateProduct(ctx, tx, op, in)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := catalog.GetProduct(ctx, tx, id)
	if err := catalog.RenameListItem(ctx, tx, op, catalog.ListAttributes, p.Attributes[0].AttributeID, "ĐỘ DÀY"); err != nil {
		t.Fatal(err)
	}
	var sig string
	if err := tx.QueryRow(ctx, `SELECT attr_signature FROM products WHERE id = $1`, id).Scan(&sig); err != nil || sig != catalog.AttrSignature([]catalog.Attr{{Name: "ĐỘ DÀY", Value: "1.2mm"}}) {
		t.Fatalf("chữ ký: %q %v", sig, err)
	}
	// Hàng cùng thuộc tính với tên mới vẫn bị chặn trùng.
	in.Code, in.Attributes = "SH-2", []catalog.Attr{{Name: "độ dày", Value: "1.2MM"}}
	in.Name = ""
	_, err = catalog.CreateProduct(ctx, tx, op, in)
	var fe catalog.FieldErrors
	if !errors.As(err, &fe) || fe["attributes"] == "" {
		t.Fatalf("muốn trùng thuộc tính, được %v", err)
	}
}
