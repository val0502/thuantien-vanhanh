package sales_test

import (
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/money"
	"thuantien/internal/pricing"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Tiêu chí nghiệm thu câu chuyện 2 (specs/002-ban-hang-tai-quay/spec.md; BH-02). Dữ liệu: danh mục mẫu
// thật, giá theo đặc tả.

// 2.2: TON-DASV-SLP-3D 10,3 m, giá lẻ 85.000 đ/m → thành tiền 875.500 đ.
func TestUS2_AC2_SoLuongLe(t *testing.T) {
	f := newFx(t)
	ton := f.product("TON-DASV-SLP-3D")
	f.setPrice(ton, "mét", i64(85000), nil)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("TON-DASV-SLP-3D", "mét", "10.3")}})
	l := f.get(o.ID).Lines[0]
	if l.Amount != 875500 || l.UnitPrice != 85000 || !i64Eq(l.ListPrice, i64(85000)) {
		t.Errorf("dòng = giá lẻ %v, giá bán %d, thành tiền %d; muốn 85.000, 85.000, 875.500", l.ListPrice, l.UnitPrice, l.Amount)
	}
	if !ratEq(l.Qty, rat("10.3")) {
		t.Errorf("số lượng = %v, muốn 10,3", l.Qty)
	}
}

// 2.3: SH-3X6-12 22 cây, giá lẻ 209.000, giảm 9.000 mỗi cây → giá bán 200.000, thành tiền 4.400.000;
// lưu cả giá lẻ lúc bán.
func TestUS2_AC3_GiamTrenDonGia(t *testing.T) {
	f := newFx(t)
	ln := f.line("SH-3X6-12", "cây", "22")
	ln.Disc = i64(9000)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	l := f.get(o.ID).Lines[0]
	if !i64Eq(l.ListPrice, i64(209000)) || l.UnitPrice != 200000 || l.DiscountPerUnit != 9000 || l.Amount != 4400000 {
		t.Errorf("dòng = giá lẻ %v, giá bán %d, giảm %d, thành tiền %d; muốn 209.000, 200.000, 9.000, 4.400.000",
			l.ListPrice, l.UnitPrice, l.DiscountPerUnit, l.Amount)
	}
	if l.DiscountPct != nil {
		t.Errorf("giảm bằng đồng thì không có phần trăm, có %v", l.DiscountPct)
	}
}

// 2.4: giảm 5% trên dòng và 5% trên đơn: lưu cả phần trăm lẫn số tiền (ra đồng).
func TestUS2_AC4_GiamPhanTram(t *testing.T) {
	f := newFx(t)
	f.round100()
	ln := f.line("SH-3X6-12", "cây", "2")
	ln.DiscPct = rat("5")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, OrderDiscPct: rat("5")})
	got := f.get(o.ID)
	l := got.Lines[0]
	// 5% của 209.000 = 10.450 → giá bán 198.550; 2 cây = 397.100.
	if !ratEq(l.DiscountPct, rat("5")) || l.DiscountPerUnit != 10450 || l.UnitPrice != 198550 || l.Amount != 397100 {
		t.Errorf("dòng = %v%%, giảm %d, giá bán %d, thành tiền %d; muốn 5%%, 10.450, 198.550, 397.100",
			l.DiscountPct, l.DiscountPerUnit, l.UnitPrice, l.Amount)
	}
	// 5% của 397.100 = 19.855; 397.100 − 19.855 = 377.245 → làm tròn xuống 100 đ: 377.200.
	if !ratEq(got.DiscountPct, rat("5")) || got.DiscountAmount != 19855 || got.AmountDue != 377200 || got.RoundingAdj != -45 {
		t.Errorf("đơn = %v%%, giảm %d, cần trả %d, làm tròn %d; muốn 5%%, 19.855, 377.200, −45",
			got.DiscountPct, got.DiscountAmount, got.AmountDue, got.RoundingAdj)
	}
	if l.OrderDiscountShare != 19855 {
		t.Errorf("phần giảm đơn của dòng duy nhất = %d, muốn 19.855", l.OrderDiscountShare)
	}
}

// 2.5: tiền hàng 1.234.567 + phí giao 50.000 → khách cần trả 1.284.500, làm tròn −67.
func TestUS2_AC5_LamTronTongDon(t *testing.T) {
	f := newFx(t)
	f.round100()
	ln := f.line("TON-DASV-SLP-3D", "mét", "1")
	ln.Price = i64(1234567)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln},
		Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}})
	got := f.get(o.ID)
	if got.GoodsTotal != 1234567 || got.ChargesTotal != 50000 || got.AmountDue != 1284500 || got.RoundingAdj != -67 {
		t.Errorf("đơn = tiền hàng %d, thu khác %d, cần trả %d, làm tròn %d; muốn 1.234.567, 50.000, 1.284.500, −67",
			got.GoodsTotal, got.ChargesTotal, got.AmountDue, got.RoundingAdj)
	}
	if len(got.Charges) != 1 || got.Charges[0].Name != "Phí giao" || got.Charges[0].Amount != 50000 {
		t.Errorf("thu khác = %+v", got.Charges)
	}
	if got.RoundingStep != 100 || got.RoundingMode != money.Down {
		t.Errorf("thiết lập lúc lưu = %d %s, muốn 100 down", got.RoundingStep, got.RoundingMode)
	}
}

// 2.6: đơn đầu BH000001, đơn sau BH000002 (lưu song song không trùng: sales/codes_test.go).
func TestUS2_AC6_MaDon(t *testing.T) {
	f := newFx(t)
	in := sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1")}}
	for _, want := range []string{"BH000001", "BH000002"} {
		if o := f.mustCreate(f.staff, in); o.Code != want {
			t.Errorf("mã đơn = %s, muốn %s", o.Code, want)
		}
	}
}

// 2.7: đơn ghi người bán, thời gian, khách lẻ, bảng giá Giá lẻ, ghi chú; mỗi dòng đủ trường lúc lập
// (data-model.md sale_lines), có câu quy đổi của đơn vị bán; nhật ký create.
func TestUS2_AC7_DuTruong(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	f.setPrice(sh, "cây", i64(209000), i64(195000))
	l1 := f.line("SH-3X6-12", "mét", "3.5")
	l1.Note = "3.5m x 1, 3.4m x 2"
	l2 := f.line("SH-3X6-12", "cây", "2")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{l1, l2}, Note: "đang xe lôi chủ nhà trả"})
	got := f.get(o.ID)
	if got.SellerID != f.staff.ID || got.Seller != "nv_ban" || !got.CreatedAt.Equal(f.now) || got.CustomerID != nil ||
		got.PriceList != pricing.RetailCode || got.Note != "đang xe lôi chủ nhà trả" || got.Status != sales.StatusCompleted {
		t.Errorf("đầu đơn = người bán %d %q, lúc %v, khách %v, bảng giá %q, ghi chú %q, trạng thái %q",
			got.SellerID, got.Seller, got.CreatedAt, got.CustomerID, got.PriceList, got.Note, got.Status)
	}
	if len(got.Lines) != 2 {
		t.Fatalf("%d dòng, muốn 2", len(got.Lines))
	}
	m, c := got.Lines[0], got.Lines[1]
	if m.Position != 1 || m.ProductID != sh.ID || m.ProductCode != "SH-3X6-12" || m.ProductName != sh.Name ||
		m.UnitName != "mét" || m.UnitID != f.unit(sh, "mét") || m.UnitBigSide != units.BigBase || !ratEq(m.UnitFactor, rat("6")) ||
		!ratEq(m.Qty, rat("3.5")) || !i64Eq(m.ListPrice, i64(41000)) || m.FloorPrice != nil || m.UnitPrice != 41000 ||
		m.DiscountPerUnit != 0 || m.Amount != 143500 || m.Note != "3.5m x 1, 3.4m x 2" || m.BelowFloor {
		t.Errorf("dòng mét = %+v", m)
	}
	if c.Position != 2 || c.UnitName != "cây" || c.UnitID != 0 || c.UnitBigSide != "" || c.UnitFactor != nil ||
		!i64Eq(c.ListPrice, i64(209000)) || !i64Eq(c.FloorPrice, i64(195000)) || c.Amount != 418000 {
		t.Errorf("dòng cây (đơn vị cơ bản, không có câu quy đổi; giá sàn chép lúc bán) = %+v", c)
	}
	rows, err := audit.List(f.ctx, f.tx, audit.SaleOrder, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Action != audit.Create || rows[0].ActorName != "nv_ban" {
		t.Fatalf("nhật ký đơn = %+v, muốn một dòng create bởi nv_ban", rows)
	}
	if rows[0].NewText() == "" {
		t.Error("nhật ký create phải có chữ hiển thị (mã, tổng)")
	}
}

// 2.9: hàng chưa có giá lẻ: không nhập giá bán thì từ chối, nhập thì lưu (giá lẻ để trống).
func TestUS2_AC9_HangChuaCoGia(t *testing.T) {
	f := newFx(t)
	ln := f.line("TON-DASV-SLP-3D", "mét", "2") // "Giá bán" 0 trong KiotViet: chưa có giá
	before := f.state()
	_, err := f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	wantInputErr(t, err, "hàng chưa có giá, không nhập giá bán")
	if f.state() != before {
		t.Error("lỗi mà vẫn ghi đơn hoặc tăng mã")
	}
	ln.Price = i64(80000)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	l := f.get(o.ID).Lines[0]
	if l.ListPrice != nil || l.UnitPrice != 80000 || l.Amount != 160000 || l.DiscountPerUnit != 0 {
		t.Errorf("dòng = giá lẻ %v, giá bán %d, thành tiền %d, giảm %d; muốn trống, 80.000, 160.000, 0",
			l.ListPrice, l.UnitPrice, l.Amount, l.DiscountPerUnit)
	}
}

// 2.10: VIT-GO-5P chưa có tồn vẫn lưu được (đợt này không kiểm tồn).
func TestUS2_AC10_KhongKiemTon(t *testing.T) {
	f := newFx(t)
	vit := f.product("VIT-GO-5P")
	ln := f.line("VIT-GO-5P", vit.BaseUnit, "3")
	ln.Price = i64(25000)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	if got := f.get(o.ID); got.GoodsTotal != 75000 {
		t.Errorf("tiền hàng = %d, muốn 75.000", got.GoodsTotal)
	}
}
