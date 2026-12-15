package catalogfile_test

import (
	"bytes"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// Tiêu chí 2.15: hàng chế biến 2 nguyên liệu (một là hàng chế biến) nhập được; xuất rồi nhập lại 0
// sửa; hai hàng làm nguyên liệu của nhau thì lỗi vòng ở cả hai.
func TestUS2_AC15_NhieuNguyenLieu(t *testing.T) {
	e := newEnv(t)
	f := fixture()
	f.Products = append(f.Products, catalogfile.ProductRow{Code: "TON-HS-MANG", Name: "Máng xối tôn", CategoryPath: "TÔN - MÁI>>TÔN LẠNH",
		BaseUnit: "m", MaterialCode: "TON-HS-SV-4D", MaterialQty: dec("0.5"), Active: true})
	f.Materials = []catalogfile.MaterialRow{{ProductCode: "TON-HS-MANG", Code: "SH-2X4-12", Qty: dec("0.2")}}
	e.load(f)
	p, err := catalog.GetProductByCode(e.ctx, e.tx, "TON-HS-MANG")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Recipes) != 2 || p.Recipes[0].MaterialCode != "SH-2X4-12" || p.Recipes[1].MaterialCode != "TON-HS-SV-4D" {
		t.Fatalf("công thức: %+v", p.Recipes)
	}

	_, pv := e.upload(e.export())
	if len(pv.Errors) != 0 || len(pv.Added) != 0 || len(pv.Updated) != 0 {
		t.Fatalf("xuất rồi nhập lại: thêm %d sửa %+v lỗi %+v", len(pv.Added), pv.Updated, pv.Errors)
	}

	// Vòng: TON-HS-PHANG-4D làm từ TON-HS-MANG (đang làm từ TON-HS-SV-4D ← PHANG): lỗi.
	g := fixture()
	for i := range g.Products {
		if g.Products[i].Code == "TON-HS-PHANG-4D" {
			g.Products[i].MaterialCode, g.Products[i].MaterialQty = "TON-HS-MANG", dec("1")
		}
	}
	_, pv = e.upload(g)
	if !hasReason(pv, "TON-HS-PHANG-4D", "vòng") {
		t.Fatalf("vòng qua hàng đã có: %+v", pv.Errors)
	}
	// Hai hàng mới trong file làm nguyên liệu của nhau: lỗi cả hai.
	h := &catalogfile.File{Products: []catalogfile.ProductRow{
		{Code: "VONG-A", Name: "A", CategoryPath: "G", BaseUnit: "m", MaterialCode: "VONG-B", MaterialQty: dec("1"), Active: true},
		{Code: "VONG-B", Name: "B", CategoryPath: "G", BaseUnit: "m", MaterialCode: "VONG-A", MaterialQty: dec("1"), Active: true},
	}}
	_, pv = e.upload(h)
	if !hasReason(pv, "VONG-A", "vòng") || !hasReason(pv, "VONG-B", "vòng") {
		t.Fatalf("vòng trong file: %+v", pv.Errors)
	}
}

// File mẫu có ví dụ hàng chế biến 2 nguyên liệu, nguyên liệu là hàng chế biến.
func TestFileMau_NhieuNguyenLieu(t *testing.T) {
	b, err := catalogfile.Template()
	if err != nil {
		t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var mats []string
	for _, p := range f.Products {
		if p.Code == "VD-TON-HS-4D-MANG" {
			mats = append(mats, p.MaterialCode)
		}
	}
	for _, m := range f.Materials {
		if m.ProductCode == "VD-TON-HS-4D-MANG" {
			mats = append(mats, m.Code)
		}
	}
	if strings.Join(mats, ",") != "VD-TON-HS-4D-SV,VD-TON-HS-3D" {
		t.Fatalf("nguyên liệu VD-TON-HS-4D-MANG: %v", mats)
	}
}
