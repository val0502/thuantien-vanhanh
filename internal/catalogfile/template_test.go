package catalogfile_test

import (
	"bytes"
	"sort"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalogfile"
)

// Tiêu chí 2.10: file mẫu để điền: 1 trang, cột bắt buộc có dấu *, ví dụ đủ trường hợp
// (contracts/mau-nhap-danh-muc.md), nhập nguyên file thì 0 lỗi, thêm đúng các hàng VD-.
func TestUS2_AC10_FileMau(t *testing.T) {
	b, err := catalogfile.Template()
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got := x.GetSheetList(); len(got) != 1 {
		t.Fatalf("trang: %v", got)
	}
	rows, _ := x.GetRows(x.GetSheetList()[0])
	if head := strings.Join(rows[0], "|"); !strings.Contains(head, "Mã hàng*") || !strings.Contains(head, "Đơn vị cơ bản*") {
		t.Fatalf("tiêu đề: %s", head)
	}

	f, err := catalogfile.Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	p := map[string]catalogfile.ProductRow{}
	var codes []string
	for _, r := range f.Products {
		p[r.Code] = r
		codes = append(codes, r.Code)
		if !strings.HasPrefix(r.Code, "VD-") {
			t.Errorf("mã ví dụ phải bắt đầu VD-: %s", r.Code)
		}
	}
	units := map[string][]catalogfile.UnitRow{}
	for _, u := range f.Units {
		units[u.ProductCode] = append(units[u.ProductCode], u)
	}
	// Đủ trường hợp.
	check := func(ok bool, what string) {
		t.Helper()
		if !ok {
			t.Errorf("file mẫu thiếu ví dụ: %s", what)
		}
	}
	check(p["VD-CAT-CHAM-4"].Code != "" && p["VD-CAT-CHAM-4"].Brand == "" && len(units["VD-CAT-CHAM-4"]) == 0, "hàng thường")
	xm := p["VD-XM-HT-PCB40"]
	check(xm.Brand != "" && xm.Barcode != "" && xm.WeightKg != nil && len(xm.ImageURLs) > 0 && xm.Description != "", "thương hiệu, mã vạch, trọng lượng, hình, mô tả")
	sh := units["VD-SH-2X4-12"]
	check(len(sh) == 1 && sh[0].Unit == "mét" && sh[0].BigUnit == "cây" && len(sh[0].OldCodes) == 1, "nhiều đơn vị, mã cũ đơn vị")
	qh := map[string]string{} // đơn vị → đơn vị lớn
	for _, u := range units["VD-QUE-HAN"] {
		qh[u.Unit] = u.BigUnit
	}
	check(len(qh) == 2 && qh["cây"] == "hộp" && qh["thùng"] == "thùng", "hai đơn vị, đơn vị lớn là chính đơn vị")
	gach := units["VD-GACH-8080"]
	check(len(gach) == 1 && gach[0].Barcode != "", "đơn vị có mã vạch riêng")
	var fam []string
	for _, r := range f.Products {
		if r.FamilyCode == "VD-TON-HS" {
			fam = append(fam, r.Code)
		}
	}
	sort.Strings(fam)
	check(strings.Join(fam, " ") == "VD-TON-HS-3D VD-TON-HS-4D VD-TON-HS-5D", "nhóm cùng loại 3 hàng")
	check(p["VD-TON-HS-4D-SV"].MaterialCode == "VD-TON-HS-4D", "hàng chế biến")
	check(p["VD-CUA-SAT"].MadeToOrder, "hàng đặt")
	check(!p["VD-SON-CU"].Active && len(p["VD-SON-CU"].OldCodes) == 1, "ngừng kinh doanh, có mã cũ")

	// Nhập nguyên file vào hệ thống trống: 0 lỗi, thêm đúng các hàng VD-.
	e := newEnv(t)
	id, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "MauNhapDanhMuc.xlsx", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 || len(pv.ExtraColumns) != 0 || len(pv.Added) != len(codes) {
		t.Fatalf("xem trước: thêm %d/%d, lỗi %+v, cột thừa %v", len(pv.Added), len(codes), pv.Errors, pv.ExtraColumns)
	}
	if res := e.confirm(id, false); res.Added != len(codes) {
		t.Fatalf("thêm %d", res.Added)
	}
}
