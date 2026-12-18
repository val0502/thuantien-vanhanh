package catalogfile_test

import (
	"bytes"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// Xuất một phần (T094, spec "Bảng danh sách hàng" đợt C): file chỉ có các hàng được chọn, vẫn đúng mẫu
// nhập; nhập lại báo 0 thêm, 0 sửa và không đụng tới hàng không có trong file (contracts/
// mau-nhap-danh-muc.md mục 2). Hàng chế biến có nguyên liệu không nằm trong file vẫn nhập lại được.
func TestXuatMotPhan_NhapLai0Sua(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	var ids []int64
	for _, code := range []string{"SH-2X4-12", "TON-HS-SV-4D"} {
		p, err := catalog.GetProductByCode(e.ctx, e.tx, code)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	var buf bytes.Buffer
	if err := catalogfile.ExportProducts(e.ctx, e.tx, &buf, "", ids); err != nil {
		t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Products) != 2 || f.Products[0].Code != "SH-2X4-12" || f.Products[1].Code != "TON-HS-SV-4D" || len(f.Units) != 1 {
		t.Fatalf("file xuất: %+v", f)
	}
	id, pv := e.upload(f)
	if len(pv.Added) != 0 || len(pv.Updated) != 0 || pv.Unchanged != 2 || len(pv.Errors) != 0 {
		t.Fatalf("nhập lại: thêm %d, sửa %d, giữ %d, lỗi %+v", len(pv.Added), len(pv.Updated), pv.Unchanged, pv.Errors)
	}
	e.confirm(id, false)
	if ps, _ := catalog.ListProducts(e.ctx, e.tx); len(ps) != 5 {
		t.Fatalf("hàng không có trong file phải còn nguyên: %d hàng", len(ps))
	}

	// Không có hàng nào: file chỉ có dòng tiêu đề, đọc lại được.
	buf.Reset()
	if err := catalogfile.ExportProducts(e.ctx, e.tx, &buf, "", []int64{}); err != nil {
		t.Fatal(err)
	}
	if f, err := catalogfile.Read(bytes.NewReader(buf.Bytes())); err != nil || len(f.Products) != 0 {
		t.Fatalf("file rỗng: %v %+v", err, f)
	}
}
