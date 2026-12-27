package purchasing_test

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
	"thuantien/internal/purchasing"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Câu chuyện 1 của specs/006-nhap-hang: lập phiếu nhập (T007) [NH-01, NH-02, NH-03].

func rat(s string) *big.Rat { return units.MustDecimal(s) }

// sampleFx: như newFx nhưng trên danh mục mẫu thật; SH-2X4-12 đặt trọng lượng 5,787 kg/cây như ví dụ của đặc tả.
func sampleFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t), now: time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_nhap", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "kho_nhap", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET weight_kg = 5.787 WHERE code = 'SH-2X4-12'`); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) prod(code string) *catalog.Product {
	f.t.Helper()
	p, err := catalog.GetProductByCode(f.ctx, f.tx, code)
	if err != nil {
		f.t.Fatalf("hàng %s: %v", code, err)
	}
	return p
}

func (f *fx) unitID(p *catalog.Product, name string) int64 {
	f.t.Helper()
	if name == p.BaseUnit {
		return 0
	}
	for _, u := range p.Units {
		if u.Unit == name {
			return u.ID
		}
	}
	f.t.Fatalf("%s không có đơn vị %s", p.Code, name)
	return 0
}

func (f *fx) pl(code, unit, qty string, amount int64) purchasing.LineInput {
	f.t.Helper()
	p := f.prod(code)
	return purchasing.LineInput{ProductID: p.ID, UnitID: f.unitID(p, unit), Qty: rat(qty), Amount: amount}
}

func (f *fx) input(sup int64, lines ...purchasing.LineInput) purchasing.Input {
	return purchasing.Input{SupplierID: sup, ReceivedOn: f.now, FreightMode: purchasing.FreightTotal, Lines: lines}
}

func (f *fx) level(product int64) inventory.Level {
	f.t.Helper()
	m, err := inventory.Stock(f.ctx, f.tx, []int64{product})
	if err != nil {
		f.t.Fatal(err)
	}
	return m[product]
}

func ratIs(r *big.Rat, s string) bool { return r != nil && r.Cmp(rat(s)) == 0 }

func show(r *big.Rat) string {
	if r == nil {
		return "trống"
	}
	return r.FloatString(4)
}

// 1.1, 1.2: 200 cây SH-2X4-12: kg theo barem 1.157,4; tiền xe theo kg 150 đ → 173.610; vốn (23.576.000 + 173.610) ÷ 200.
func TestNH1_1_2_KgVaTienXe(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép Miền Tây")
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "200", 23576000))
	in.FreightMode, in.FreightPerKg = purchasing.FreightKg, 150
	pv, err := purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	l := pv.Lines[0]
	if !ratIs(l.Kg, "1157.4") || l.KgEdited || !ratIs(l.BaremKg, "1157.4") {
		t.Errorf("kg = %s (sửa %v), barem %s; muốn 1.157,4 theo barem", show(l.Kg), l.KgEdited, show(l.BaremKg))
	}
	if pv.FreightTotal != 173610 || l.FreightShare != 173610 {
		t.Errorf("tiền xe phiếu %d, dòng %d; muốn 173.610", pv.FreightTotal, l.FreightShare)
	}
	if !ratIs(l.UnitCost, "118748.05") {
		t.Errorf("vốn một cây = %s, muốn 118.748,05", show(l.UnitCost))
	}
	p, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Code, "PN") || p.GoodsTotal != 23576000 || p.FreightTotal != 173610 || p.Debt != 23576000 {
		t.Errorf("phiếu: %s tiền hàng %d tiền xe %d nợ %d", p.Code, p.GoodsTotal, p.FreightTotal, p.Debt)
	}
	// 1.8: tồn cộng 200, giá vốn bình quân = vốn lần nhập (tồn trước 0), nhật ký ghi phiếu.
	lv := f.level(l.ProductID)
	if !ratIs(lv.Qty, "200") || !ratIs(lv.Avg, "118748.05") {
		t.Errorf("tồn %s, vốn %s; muốn 200, 118.748,05", show(lv.Qty), show(lv.Avg))
	}
	rows, err := audit.List(f.ctx, f.tx, audit.Purchase, p.ID)
	if err != nil || len(rows) != 1 {
		t.Errorf("nhật ký phiếu nhập: %d dòng, %v", len(rows), err)
	}
}

// 1.3: dòng theo thùng (1 thùng = 1,08 m²): tồn cộng theo m², vốn một m².
func TestNH1_3_QuyDoi(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Gạch")
	p, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, f.input(sup.ID, f.pl("GACH-1580-POR", "thùng", "10", 1080000)))
	if err != nil {
		t.Fatal(err)
	}
	l := p.Lines[0]
	if !ratIs(l.BaseQty, "10.8") || !ratIs(l.UnitCost, "100000") {
		t.Errorf("quy đổi %s m², vốn %s; muốn 10,8 m², 100.000", show(l.BaseQty), show(l.UnitCost))
	}
	if lv := f.level(l.ProductID); !ratIs(lv.Qty, "10.8") {
		t.Errorf("tồn %s m², muốn 10,8", show(lv.Qty))
	}
}

// 1.4: sửa kg thành 1.100 (cân thực): đã sửa, nhẹ hơn barem 5,0%; tiền xe, vốn theo 1.100 kg.
func TestNH1_4_SuaKg(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	ln := f.pl("SH-2X4-12", "cây", "200", 23576000)
	ln.Kg = rat("1100")
	in := f.input(sup.ID, ln)
	in.FreightMode, in.FreightPerKg = purchasing.FreightKg, 150
	pv, err := purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	l := pv.Lines[0]
	if !l.KgEdited || !ratIs(l.Kg, "1100") || pv.FreightTotal != 165000 {
		t.Errorf("kg %s sửa %v, tiền xe %d; muốn 1.100, đã sửa, 165.000", show(l.Kg), l.KgEdited, pv.FreightTotal)
	}
	if l.DeviationPct == nil || units.RoundQty(new(big.Rat).Abs(l.DeviationPct)).Cmp(rat("4.959")) != 0 || l.DeviationPct.Sign() > 0 {
		t.Errorf("lệch barem %s%%, muốn −4,959…%% (nhẹ hơn 5,0%%)", show(l.DeviationPct))
	}
	if got := purchasing.DeviationText(l.DeviationPct); got != "nhẹ hơn barem 5,0%" {
		t.Errorf("chữ lệch barem %q", got)
	}
	if got := purchasing.DeviationText(rat("2.04")); got != "nặng hơn barem 2,0%" {
		t.Errorf("chữ nặng hơn %q", got)
	}
}

// 1.5: tiền xe Tổng tiền 300.000, hai dòng 1.000 kg và 500 kg → 200.000 và 100.000; phần lẻ dồn vào dòng kg lớn nhất,
// tổng khớp: 100.000 chia ba dòng 1 kg → 33.334 + 33.333 + 33.333.
func TestNH1_5_ChiaTienXe(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	a, b := f.pl("SH-2X4-12", "cây", "10", 1000000), f.pl("SH-25X50-12", "cây", "10", 1000000)
	a.Kg, b.Kg = rat("1000"), rat("500")
	in := f.input(sup.ID, a, b)
	in.FreightTotal = 300000
	pv, err := purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Lines[0].FreightShare != 200000 || pv.Lines[1].FreightShare != 100000 {
		t.Errorf("chia tiền xe %d, %d; muốn 200.000, 100.000", pv.Lines[0].FreightShare, pv.Lines[1].FreightShare)
	}
	c := f.pl("SH-2X4-14", "cây", "1", 0)
	a.Kg, b.Kg, c.Kg = rat("1"), rat("1"), rat("1")
	in = f.input(sup.ID, a, b, c)
	in.FreightTotal = 100000
	pv, err = purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	sum := int64(0)
	for _, l := range pv.Lines {
		sum += l.FreightShare
	}
	if sum != 100000 || pv.Lines[0].FreightShare != 33334 {
		t.Errorf("chia 100.000 ba dòng: %d %d %d", pv.Lines[0].FreightShare, pv.Lines[1].FreightShare, pv.Lines[2].FreightShare)
	}
}

// 1.6: có tiền xe mà dòng không có kg (chưa có trọng lượng, không gõ): báo dòng, không lưu gì, tồn không đổi.
// 1.7: tiền xe 0 thì thiếu kg vẫn lưu được.
func TestNH1_6_7_ThieuKg(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET weight_kg = NULL WHERE code = 'SH-25X50-12'`); err != nil {
		t.Fatal(err)
	}
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000), f.pl("SH-25X50-12", "cây", "10", 1000000))
	in.FreightTotal = 50000
	pv, err := purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Lines[1].Problem != "chưa có trọng lượng: gõ kg" || pv.Lines[0].Problem != "" {
		t.Errorf("báo dòng: %q, %q", pv.Lines[0].Problem, pv.Lines[1].Problem)
	}
	if pv.Lines[0].UnitCost != nil {
		t.Errorf("tiền xe chưa chia được thì chưa có giá vốn dòng: %s", show(pv.Lines[0].UnitCost))
	}
	before := f.count(`SELECT count(*) FROM purchases`)
	_, err = purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	wantInputErr(t, err, "có tiền xe mà thiếu kg")
	if err != nil && !strings.Contains(err.Error(), "Dòng 2") {
		t.Errorf("lỗi phải chỉ dòng 2: %v", err)
	}
	if f.count(`SELECT count(*) FROM purchases`) != before || f.level(in.Lines[1].ProductID).Qty.Sign() != 0 {
		t.Error("lỗi mà vẫn ghi phiếu hoặc đổi tồn")
	}
	zero := f.pl("SH-2X4-12", "cây", "1", 1000)
	zero.Kg = rat("0") // gõ kg 0 cũng là thiếu kg khi có tiền xe
	pz, err := purchasing.Preview(f.ctx, f.tx, purchasing.Input{SupplierID: sup.ID, ReceivedOn: f.now, FreightMode: purchasing.FreightTotal,
		FreightTotal: 50000, Lines: []purchasing.LineInput{in.Lines[0], zero}})
	if err != nil || pz.Lines[1].Problem != "chưa có trọng lượng: gõ kg" {
		t.Errorf("kg 0 có tiền xe: %q %v", pz.Lines[1].Problem, err)
	}
	in.FreightTotal = 0
	pv, err = purchasing.Preview(f.ctx, f.tx, in)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Lines[1].Problem != "" || pv.Lines[1].Hint != "không có tiền xe: không cần kg" {
		t.Errorf("tiền xe 0: báo %q, ghi %q", pv.Lines[1].Problem, pv.Lines[1].Hint)
	}
	if _, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in); err != nil {
		t.Fatalf("tiền xe 0 thiếu kg: %v", err)
	}
}

// 1.9: Trả ngay lưu kèm phiếu chi trừ vào phiếu; còn nợ = tiền hàng − trả ngay; trả ngay > tiền hàng bị chặn.
// 1.10: Đã trả tiền xe lưu phiếu chi tiền xe, không vào nợ NCC.
func TestNH1_9_10_TraNgay(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	in.FreightTotal = 60000
	in.PayNow, in.PayMethod = 1000001, purchasing.MethodCash
	_, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	wantInputErr(t, err, "trả ngay quá tiền hàng")
	in.PayNow = 400000
	in.FreightPaid, in.FreightPayee, in.FreightMethod = true, "Xe chú Tư", purchasing.MethodTransfer
	p, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Debt != 600000 || p.Paid != 400000 {
		t.Errorf("nợ %d, đã trả %d; muốn 600.000, 400.000", p.Debt, p.Paid)
	}
	if n := f.count(`SELECT count(*) FROM payouts WHERE kind = 'supplier' AND amount = 400000 AND method = 'cash' AND code LIKE 'PC%'`); n != 1 {
		t.Errorf("phiếu chi trả ngay: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM payouts WHERE kind = 'freight' AND amount = 60000 AND payee = 'Xe chú Tư' AND method = 'transfer'`); n != 1 {
		t.Errorf("phiếu chi tiền xe: %d", n)
	}
	s, err := purchasing.GetSupplier(f.ctx, f.tx, sup.ID)
	if err != nil || s.Debt != 600000 {
		t.Errorf("nợ NCC %d (tiền xe không vào nợ), %v", s.Debt, err)
	}
	in.PayNow, in.PayMethod = 1, ""
	_, err = purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	wantInputErr(t, err, "trả ngay không chọn cách trả")
}

// 1.12: không NCC, không dòng, số ≤ 0 hoặc lẻ quá 3 số, thành tiền < 0, hàng chế biến, chưa chọn ngày: báo lỗi, đúng dòng.
func TestNH1_12_DuLieuSai(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	ok := f.pl("SH-2X4-12", "cây", "1", 1000)
	cases := []struct {
		why  string
		in   purchasing.Input
		line string
	}{
		{"không NCC", f.input(0, ok), ""},
		{"không dòng", f.input(sup.ID), ""},
		{"số 0", f.input(sup.ID, ok, f.pl("SH-2X4-12", "cây", "0", 1)), "Dòng 2"},
		{"số lẻ 4 số", f.input(sup.ID, f.pl("SH-2X4-12", "cây", "1.0001", 1)), "Dòng 1"},
		{"thành tiền âm", f.input(sup.ID, f.pl("SH-2X4-12", "cây", "1", -1)), "Dòng 1"},
		{"hàng chế biến", f.input(sup.ID, ok, f.pl("TON-DASC-DD-SLP-3D", f.prod("TON-DASC-DD-SLP-3D").BaseUnit, "1", 1)), "Dòng 2"},
		{"kg âm", func() purchasing.Input { l := ok; l.Kg = rat("-1"); return f.input(sup.ID, l) }(), "Dòng 1"},
	}
	cases = append(cases, struct {
		why  string
		in   purchasing.Input
		line string
	}{"chưa chọn ngày", purchasing.Input{SupplierID: sup.ID, FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{ok}}, ""})
	for _, c := range cases {
		_, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, c.in)
		wantInputErr(t, err, c.why)
		if err != nil && c.line != "" && !strings.Contains(err.Error(), c.line) {
			t.Errorf("%s: lỗi %q phải chỉ %s", c.why, err, c.line)
		}
	}
	if n := f.count(`SELECT count(*) FROM purchases`); n != 0 {
		t.Errorf("dữ liệu sai mà lưu %d phiếu", n)
	}
}

// Nhập tiếp vào tồn đã có: giá vốn bình quân gia quyền (đề xuất 14) qua cả phiếu nhập.
func TestNH1_8_NhapTiepBinhQuan(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	if _, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, f.input(sup.ID, f.pl("SH-2X4-12", "cây", "200", 23749600))); err != nil {
		t.Fatal(err)
	}
	if _, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, f.input(sup.ID, f.pl("SH-2X4-12", "cây", "100", 12100000))); err != nil {
		t.Fatal(err)
	}
	if lv := f.level(f.prod("SH-2X4-12").ID); !ratIs(lv.Qty, "300") || !ratIs(lv.Avg, "119498.6667") {
		t.Errorf("tồn %s vốn %s; muốn 300, 119.498,6667", show(lv.Qty), show(lv.Avg))
	}
}

func (f *fx) count(sql string) int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, sql).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// FR-418, đề xuất 21: lưu phiếu có dòng gõ kg mà hàng chưa có trọng lượng thì gợi ý ghi kg/đơn vị cơ bản; đồng ý thì
// danh mục có trọng lượng, có nhật ký. Hàng đã có trọng lượng (kg lệch barem) không gợi ý.
func TestNH1_GhiTrongLuongVaoDanhMuc(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET weight_kg = NULL WHERE code = 'SH-25X50-12'`); err != nil {
		t.Fatal(err)
	}
	noW := f.pl("SH-25X50-12", "mét", "12", 200000) // 12 m = 2 cây, gõ 15 kg → 7,5 kg/cây
	noW.Kg = rat("15")
	hasW := f.pl("SH-2X4-12", "cây", "10", 1000000)
	hasW.Kg = rat("50")                          // lệch barem 57,87: không gợi ý
	plain := f.pl("SH-2X4-14", "cây", "1", 1000) // theo barem
	p, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, f.input(sup.ID, noW, hasW, plain))
	if err != nil {
		t.Fatal(err)
	}
	hints, err := purchasing.WeightHints(f.ctx, f.tx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(hints) != 1 || hints[0].ProductCode != "SH-25X50-12" || !ratIs(hints[0].KgPerUnit, "7.5") || hints[0].BaseUnit != "cây" {
		t.Fatalf("gợi ý: %+v", hints)
	}
	if err := catalog.SetWeight(f.ctx, f.tx, catalog.Op{ActorID: f.staff.ID}, hints[0].ProductID, hints[0].KgPerUnit); err != nil {
		t.Fatal(err)
	}
	if w := f.prod("SH-25X50-12").WeightKg; !ratIs(w, "7.5") {
		t.Errorf("trọng lượng sau khi ghi: %s", show(w))
	}
	rows, err := audit.List(f.ctx, f.tx, audit.Product, hints[0].ProductID)
	if err != nil || len(rows) == 0 || rows[len(rows)-1].Field != "weight_kg" || rows[len(rows)-1].NewText() != "7.5" { // cũ trước
		t.Errorf("nhật ký ghi trọng lượng: %+v %v", rows, err)
	}
	if again, _ := purchasing.WeightHints(f.ctx, f.tx, p.ID); len(again) != 0 {
		t.Errorf("đã có trọng lượng mà còn gợi ý: %+v", again)
	}
	if err := catalog.SetWeight(f.ctx, f.tx, catalog.Op{ActorID: f.staff.ID}, hints[0].ProductID, rat("9")); err == nil {
		t.Error("ghi đè trọng lượng đã có phải bị từ chối (sửa ở trang hàng hóa)")
	}
}
