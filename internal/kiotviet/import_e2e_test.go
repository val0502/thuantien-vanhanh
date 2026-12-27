package kiotviet_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Tiêu chí 2.1, 2.2, 2.9 trên file do công cụ tạo từ file mẫu thật; đo luôn thời gian (SC-001).
func TestUS2_AC1_AC2_AC9_NhapFileMau(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_mau", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	start := time.Now()
	id, pv, err := catalogfile.Upload(ctx, tx, op, "MauNhap.xlsx", testkit.SampleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("xem trước: %v", time.Since(start))
	if len(pv.Errors) != 0 || len(pv.Added) != 2356 || len(pv.Updated) != 0 {
		t.Fatalf("xem trước: thêm %d, sửa %d, lỗi %d %+v", len(pv.Added), len(pv.Updated), len(pv.Errors), pv.Errors[:min(3, len(pv.Errors))])
	}
	nn := pv.NewNames
	t.Logf("tạo mới: %d nhóm, %d thương hiệu, %d đơn vị, %d thuộc tính", len(nn.Categories), len(nn.Brands), len(nn.Units), len(nn.Attributes))
	if len(nn.Categories) != 121 || len(nn.Brands) != 29 || len(nn.Units) != 22 || len(nn.Attributes) != 23 {
		t.Errorf("tiêu chí 2.9: %d nhóm, %d thương hiệu, %d đơn vị, %d thuộc tính; muốn 121, 29, 22, 23",
			len(nn.Categories), len(nn.Brands), len(nn.Units), len(nn.Attributes))
	}
	t0 := time.Now()
	res, err := catalogfile.Confirm(ctx, tx, op, id, catalog.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ghi: %v", time.Since(t0))
	if res.Added != 2356 {
		t.Fatalf("thêm %d", res.Added)
	}
	ps, err := catalog.ListProducts(ctx, tx)
	if err != nil || len(ps) != 2356 {
		t.Fatalf("danh mục có %d hàng (%v)", len(ps), err)
	}

	p, err := catalog.GetProductByCode(ctx, tx, "SH-2X4-12")
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]string{}
	for _, a := range p.Attributes {
		attrs[a.Name] = a.Value
	}
	if p.Name != "Sắt hộp chữ nhật mạ kẽm Cường Phát" || p.CategoryPath != "SẮT THÉP>>SẮT HỘP" || p.Brand != "DST Cường Phát Sài Gòn" ||
		attrs["KÍCH THƯỚC"] != "20x40mm" || attrs["ĐỘ DÀY"] != "1.2mm" || attrs["CHIỀU DÀI"] != "6000mm" || p.BaseUnit != "cây" ||
		p.WeightKg == nil || p.WeightKg.Cmp(units.MustDecimal("5.94")) != 0 || len(p.Units) != 1 || p.Units[0].Sentence(p.BaseUnit) != "1 cây = 6 mét" {
		t.Fatalf("tiêu chí 2.2: SH-2X4-12 = %+v", p)
	}
	// Tiêu chí 2.3 trên dữ liệu thật: xuất rồi nhập lại thì 0 thêm, 0 sửa.
	var buf bytes.Buffer
	if err := catalogfile.Export(ctx, tx, &buf); err != nil {
		t.Fatal(err)
	}
	_, pv2, err := catalogfile.Upload(ctx, tx, op, "Xuat.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pv2.Added) != 0 || len(pv2.Updated) != 0 || pv2.Unchanged != 2356 {
		var ex []string
		for _, it := range pv2.Updated[:min(3, len(pv2.Updated))] {
			for _, c := range it.Changes {
				ex = append(ex, it.Code+" "+c.Label+": "+c.Old+" → "+c.New)
			}
		}
		t.Fatalf("xuất nhập lại: thêm %d, sửa %d, không đổi %d; vd %v", len(pv2.Added), len(pv2.Updated), pv2.Unchanged, ex)
	}
	t.Logf("tổng: %v", time.Since(start))
}
