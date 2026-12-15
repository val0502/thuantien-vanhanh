package catalogfile_test

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

func dec(s string) *big.Rat { return units.MustDecimal(s) }

// fixture là vài hàng như file mẫu: hai sắt hộp cùng loại có đơn vị m, tôn phẳng và tôn sóng chế
// biến từ nó, gạch có đơn vị viên, mã vạch, mã cũ.
func fixture() *catalogfile.File {
	sh := func(code, day, w string) catalogfile.ProductRow {
		return catalogfile.ProductRow{Code: code, Name: "Sắt hộp chữ nhật mạ kẽm Cường Phát", CategoryPath: "SẮT THÉP>>SẮT HỘP",
			Brand: "DST Cường Phát Sài Gòn", BaseUnit: "cây", WeightKg: dec(w), FamilyCode: "SH-13X26-9", Active: true,
			Attributes: []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: day}, {Name: "CHIỀU DÀI", Value: "6000mm"}}}
	}
	return &catalogfile.File{
		Products: []catalogfile.ProductRow{
			sh("SH-2X4-12", "1.2mm", "5.94"),
			sh("SH-2X4-14", "1.4mm", "6.87"),
			{Code: "TON-HS-PHANG-4D", Name: "Tôn lạnh Hoa Sen AZ100 phẳng", CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen", BaseUnit: "m", Active: true},
			{Code: "TON-HS-SV-4D", Name: "Tôn lạnh Hoa Sen AZ100 9 sóng vuông", CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen", BaseUnit: "m",
				MaterialCode: "TON-HS-PHANG-4D", MaterialQty: dec("1"), Active: true},
			{Code: "GACH-8080-XO", Name: "Gạch men 80x80 bán xô", CategoryPath: "GẠCH", BaseUnit: "m2", Barcode: "0893000000012",
				ImageURLs: []string{"https://a/1.jpg"}, OldCodes: []string{"GACH-CU"}, MadeToOrder: true, Active: true},
		},
		Units: []catalogfile.UnitRow{
			{ProductCode: "SH-2X4-12", Unit: "m", BigUnit: "cây", N: dec("6"), OldCodes: []string{"SH-2X4-12-MET"}},
			{ProductCode: "SH-2X4-14", Unit: "m", BigUnit: "cây", N: dec("6"), OldCodes: []string{"SH-2X4-14-MET"}},
			{ProductCode: "GACH-8080-XO", Unit: "viên", BigUnit: "viên", N: dec("0.64"), Barcode: "0893000000099", OldCodes: []string{"GACH-8080-XO-VIEN"}},
		},
	}
}

func bytesOf(t *testing.T, f *catalogfile.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type env struct {
	t   *testing.T
	ctx context.Context
	tx  pgx.Tx
	op  catalog.Op
}

func newEnv(t *testing.T) *env {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_nhap", "mat-khau-dai-du", auth.RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, ctx: ctx, tx: tx, op: catalog.Op{ActorID: u.ID}}
}

func (e *env) upload(f *catalogfile.File) (int64, *catalogfile.Preview) {
	e.t.Helper()
	id, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "DanhMuc.xlsx", bytesOf(e.t, f))
	if err != nil {
		e.t.Fatal(err)
	}
	return id, pv
}

func (e *env) confirm(id int64, skip bool) *catalog.ImportResult {
	e.t.Helper()
	res, err := catalogfile.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{SkipErrors: skip})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func (e *env) load(f *catalogfile.File) {
	e.t.Helper()
	id, pv := e.upload(f)
	if len(pv.Errors) != 0 {
		e.t.Fatalf("file mẫu có lỗi: %+v", pv.Errors)
	}
	e.confirm(id, false)
}

func (e *env) count() int {
	e.t.Helper()
	ps, err := catalog.ListProducts(e.ctx, e.tx)
	if err != nil {
		e.t.Fatal(err)
	}
	return len(ps)
}

func (e *env) export() *catalogfile.File {
	e.t.Helper()
	var buf bytes.Buffer
	if err := catalogfile.Export(e.ctx, e.tx, &buf); err != nil {
		e.t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		e.t.Fatal(err)
	}
	return f
}

// Tiêu chí 2.1 (phần hành vi; số 2.356 kiểm ở T050): hệ thống trống, xem trước báo thêm mới đủ,
// xác nhận xong có đúng số hàng; hàng ghi đủ trường như tiêu chí 2.2.
func TestUS2_NhapVaoHeThongTrong(t *testing.T) {
	e := newEnv(t)
	id, pv := e.upload(fixture())
	if len(pv.Added) != 5 || len(pv.Updated) != 0 || pv.Unchanged != 0 || len(pv.Errors) != 0 {
		t.Fatalf("xem trước: thêm %d, sửa %d, giữ %d, lỗi %+v", len(pv.Added), len(pv.Updated), pv.Unchanged, pv.Errors)
	}
	if e.count() != 0 {
		t.Fatal("xem trước không được ghi hàng nào")
	}
	res := e.confirm(id, false)
	if res.Added != 5 || e.count() != 5 {
		t.Fatalf("thêm %d, danh mục có %d", res.Added, e.count())
	}
	p, err := catalog.GetProductByCode(e.ctx, e.tx, "SH-2X4-12")
	if err != nil {
		t.Fatal(err)
	}
	if p.CategoryPath != "SẮT THÉP>>SẮT HỘP" || p.Brand != "DST Cường Phát Sài Gòn" || p.BaseUnit != "cây" || p.FamilyCode != "SH-13X26-9" {
		t.Fatalf("p = %+v", p)
	}
	if len(p.Units) != 1 || p.Units[0].Sentence(p.BaseUnit) != "1 cây = 6 m" || p.Units[0].OldCodes[0] != "SH-2X4-12-MET" {
		t.Fatalf("đơn vị: %+v", p.Units)
	}
	if w, _ := units.FormatDecimal(p.WeightKg); w != "5.94" {
		t.Fatalf("trọng lượng %s", w)
	}
	g, _ := catalog.GetProductByCode(e.ctx, e.tx, "GACH-8080-XO")
	if g.Units[0].Sentence(g.BaseUnit) != "1 viên = 0.64 m2" || g.Units[0].Barcode != "0893000000099" || g.Barcode != "0893000000012" ||
		!g.MadeToOrder || len(g.OldCodes) != 1 || g.OldCodes[0] != "GACH-CU" {
		t.Fatalf("gạch: %+v", g)
	}
	s, _ := catalog.GetProductByCode(e.ctx, e.tx, "TON-HS-SV-4D")
	if len(s.Recipes) == 0 || s.Recipes[0].MaterialCode != "TON-HS-PHANG-4D" {
		t.Fatalf("tôn sóng: %+v", s.Recipes)
	}
}

// Tiêu chí 2.3: xuất danh mục rồi nhập lại chính file đó thì xem trước báo 0 thêm, 0 sửa.
func TestUS2_AC3_XuatNhapLai0Sua(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	_, pv := e.upload(e.export())
	if len(pv.Added) != 0 || len(pv.Updated) != 0 || pv.Unchanged != 5 {
		for _, u := range pv.Updated {
			t.Logf("%s: %+v", u.Code, u.Changes)
		}
		t.Fatalf("thêm %d, sửa %d, giữ %d", len(pv.Added), len(pv.Updated), pv.Unchanged)
	}
}

// Tiêu chí 2.4: sửa trọng lượng SH-2X4-14 từ 6,87 thành 6,9 thì xem trước báo 1 hàng sửa, chỉ rõ
// trường và giá trị cũ, mới; hàng khác không đổi.
func TestUS2_AC4_SuaTrongLuong1Hang(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := e.export()
	for i := range f.Products {
		if f.Products[i].Code == "SH-2X4-14" {
			f.Products[i].WeightKg = dec("6.9")
		}
	}
	id, pv := e.upload(f)
	if len(pv.Updated) != 1 || pv.Unchanged != 4 || len(pv.Added) != 0 {
		t.Fatalf("sửa %d, giữ %d, thêm %d", len(pv.Updated), pv.Unchanged, len(pv.Added))
	}
	u := pv.Updated[0]
	if u.Code != "SH-2X4-14" || len(u.Changes) != 1 || u.Changes[0].Label != "Trọng lượng (kg)" || u.Changes[0].Old != "6.87" || u.Changes[0].New != "6.9" {
		t.Fatalf("thay đổi: %+v", u)
	}
	res := e.confirm(id, false)
	if res.Updated != 1 || res.Unchanged != 4 {
		t.Fatalf("kết quả %+v", res)
	}
	p, _ := catalog.GetProductByCode(e.ctx, e.tx, "SH-2X4-14")
	if w, _ := units.FormatDecimal(p.WeightKg); w != "6.9" {
		t.Fatalf("trọng lượng sau nhập %s", w)
	}
}

// Tiêu chí 2.5: hàng không có trong file thì giữ nguyên (không tự ngừng, không tự xóa).
func TestUS2_AC5_HangKhongCoTrongFileGiuNguyen(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := fixture()
	f.Products = f.Products[:1]
	f.Units = f.Units[:1]
	id, _ := e.upload(f)
	e.confirm(id, false)
	g, err := catalog.GetProductByCode(e.ctx, e.tx, "GACH-8080-XO")
	if err != nil || g.Status != catalog.StatusActive || g.DeletedAt != nil || len(g.Units) != 1 {
		t.Fatalf("gạch phải giữ nguyên: %+v %v", g, err)
	}
	if e.count() != 5 {
		t.Fatalf("còn %d hàng", e.count())
	}
}

// Tiêu chí 2.6: dòng lỗi (thiếu mã, mã trùng trong file, nguyên liệu không có, nguyên liệu là hàng
// chế biến) được liệt kê kèm lý do; không ghi gì cho tới khi chọn "bỏ qua các dòng lỗi".
func TestUS2_AC6_DongLoiKhongGhi(t *testing.T) {
	e := newEnv(t)
	f := fixture()
	f.Products = append(f.Products,
		catalogfile.ProductRow{Name: "Không mã", CategoryPath: "G", BaseUnit: "cây", Active: true},
		catalogfile.ProductRow{Code: "TON-HS-PHANG-4D", Name: "Trùng", CategoryPath: "G", BaseUnit: "m", Active: true},
		catalogfile.ProductRow{Code: "TON-NGOI", Name: "Tôn sóng ngói", CategoryPath: "G", BaseUnit: "m", MaterialCode: "KHONG-CO", MaterialQty: dec("1"), Active: true},
		catalogfile.ProductRow{Code: "TON-NGOI-2", Name: "Tôn từ tôn sóng", CategoryPath: "G", BaseUnit: "m", MaterialCode: "TON-HS-SV-4D", MaterialQty: dec("1"), Active: true},
	)
	id, pv := e.upload(f)
	reasons := map[string]string{}
	for _, er := range pv.Errors {
		reasons[er.Code] += er.Reason + "; "
	}
	for code, want := range map[string]string{"": "thiếu mã", "TON-HS-PHANG-4D": "trùng trong file", "TON-NGOI": "không có", "TON-NGOI-2": "là hàng chế biến"} {
		if !strings.Contains(reasons[code], want) {
			t.Errorf("%q: muốn lỗi %q, got %q", code, want, reasons[code])
		}
	}
	_, err := catalogfile.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{})
	if !errors.Is(err, catalog.ErrHasErrors) {
		t.Fatalf("còn dòng lỗi mà xác nhận không chọn bỏ qua: got %v", err)
	}
	if e.count() != 0 {
		t.Fatalf("không được ghi gì, got %d hàng", e.count())
	}
	res := e.confirm(id, true)
	// TON-HS-PHANG-4D trùng trong file nên bị bỏ cả hai dòng; TON-HS-SV-4D dùng nó làm nguyên liệu
	// cũng không ghi được (nguyên liệu không có).
	if e.count() != res.Added || res.Skipped == 0 {
		t.Fatalf("kết quả %+v, danh mục %d", res, e.count())
	}
	if _, err := catalog.GetProductByCode(e.ctx, e.tx, "SH-2X4-12"); err != nil {
		t.Fatalf("hàng đúng phải được ghi: %v", err)
	}
	if _, err := catalog.GetProductByCode(e.ctx, e.tx, "TON-NGOI"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("hàng lỗi không được ghi: %v", err)
	}
}

// Tiêu chí 2.7: hủy ở bước xem trước, hoặc lỗi giữa chừng khi ghi, thì danh mục y như trước.
func TestUS2_AC7_HuyHoacLoiGiuaChungDanhMucYNhuCu(t *testing.T) {
	e := newEnv(t)
	id, _ := e.upload(fixture())
	if err := catalogfile.Cancel(e.ctx, e.tx, e.op, id); err != nil {
		t.Fatal(err)
	}
	if e.count() != 0 {
		t.Fatal("hủy mà vẫn ghi")
	}
	if _, err := catalogfile.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err == nil {
		t.Fatal("lần nhập đã hủy không xác nhận được nữa")
	}

	id, _ = e.upload(fixture())
	_, err := catalogfile.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{FailAfter: 3})
	if err == nil {
		t.Fatal("muốn lỗi giữa chừng")
	}
	if e.count() != 0 {
		t.Fatalf("lỗi giữa chừng mà còn %d hàng", e.count())
	}
	var names int
	if err := e.tx.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM categories) + (SELECT count(*) FROM brands) + (SELECT count(*) FROM units)`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != 0 {
		t.Fatalf("lỗi giữa chừng mà còn %d tên tự tạo", names)
	}
	// Lần nhập lỗi vẫn xác nhận lại được.
	if res := e.confirm(id, false); res.Added != 5 {
		t.Fatalf("xác nhận lại: %+v", res)
	}
}

// Tiêu chí 2.8: nhật ký ghi lần nhập (ai, lúc nào, tên file, số hàng thêm, sửa, bỏ qua) và từng thay
// đổi của từng hàng.
func TestUS2_AC8_NhatKyLanNhap(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := e.export()
	f.Products[0].Name = f.Products[0].Name + " (mới)" // GACH-8080-XO
	id, _ := e.upload(f)
	e.confirm(id, false)
	var by int64
	var name, status string
	var added, updated, skipped int
	err := e.tx.QueryRow(e.ctx, `SELECT created_by, file_name, status, added, updated, skipped FROM import_batches WHERE id = $1`, id).
		Scan(&by, &name, &status, &added, &updated, &skipped)
	if err != nil {
		t.Fatal(err)
	}
	if by != e.op.ActorID || name != "DanhMuc.xlsx" || status != "confirmed" || added != 0 || updated != 1 || skipped != 0 {
		t.Fatalf("lần nhập: %d %q %q %d %d %d", by, name, status, added, updated, skipped)
	}
	var n int
	if err := e.tx.QueryRow(e.ctx, `SELECT count(*) FROM audit_log WHERE import_batch_id = $1 AND entity_type = 'product' AND field = 'name'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("nhật ký đổi tên của lần nhập: %d dòng", n)
	}
	if err := e.tx.QueryRow(e.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'import_batch' AND entity_id = $1 AND action = 'import'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("nhật ký lần nhập: %d dòng", n)
	}
}

// Tiêu chí 2.9: tên chưa có thì tự tạo khi xác nhận; xem trước liệt kê từng tên sẽ tạo kèm số hàng.
func TestUS2_AC9_TuTaoTenMoi(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := e.export()
	f.Products = append(f.Products, catalogfile.ProductRow{Code: "TON-MOI", Name: "Tôn mới", CategoryPath: "TÔN - MÁI>>TÔN KẼM",
		Brand: "Hoa Sem", BaseUnit: "Tấm", Active: true, Attributes: []catalog.Attr{{Name: "MÀU", Value: "xanh"}}})
	id, pv := e.upload(f)
	nn := pv.NewNames
	if len(nn.Brands) != 1 || nn.Brands[0].Name != "Hoa Sem" || nn.Brands[0].Count != 1 {
		t.Fatalf("thương hiệu mới: %+v", nn.Brands)
	}
	if len(nn.Categories) != 1 || nn.Categories[0].Name != "TÔN - MÁI>>TÔN KẼM" {
		t.Fatalf("nhóm mới: %+v", nn.Categories)
	}
	if len(nn.Units) != 1 || nn.Units[0].Name != "tấm" || len(nn.Attributes) != 1 || nn.Attributes[0].Name != "MÀU" {
		t.Fatalf("đơn vị, thuộc tính mới: %+v %+v", nn.Units, nn.Attributes)
	}
	e.confirm(id, false)
	p, err := catalog.GetProductByCode(e.ctx, e.tx, "TON-MOI")
	if err != nil || p.Brand != "Hoa Sem" || p.BaseUnit != "tấm" || p.CategoryPath != "TÔN - MÁI>>TÔN KẼM" {
		t.Fatalf("hàng mới: %+v %v", p, err)
	}
}

// Tiêu chí 2.9, hệ thống trống: mọi nhóm (cả cấp 1) đều là tên mới.
func TestUS2_AC9_HeThongTrongMoiTenLaMoi(t *testing.T) {
	e := newEnv(t)
	_, pv := e.upload(fixture())
	nn := pv.NewNames
	if len(nn.Categories) != 5 || len(nn.Brands) != 2 || len(nn.Units) != 4 || len(nn.Attributes) != 3 {
		t.Fatalf("hệ thống trống: %d nhóm, %d thương hiệu, %d đơn vị, %d thuộc tính", len(nn.Categories), len(nn.Brands), len(nn.Units), len(nn.Attributes))
	}
}
