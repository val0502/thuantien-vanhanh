package sales_test

import (
	"context"
	"math/big"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/delivery"
	"thuantien/internal/inventory"
	"thuantien/internal/sales"
)

// Câu chuyện 2 của specs/006-nhap-hang: tồn kho chạy theo bán hàng (T004) [NH-01].

// seedStock nhập qty đơn vị cơ bản hàng code với giá vốn cost (phiếu nhập dựng bằng SQL), để có tồn và giá vốn.
func seedStock(t *testing.T, ctx context.Context, tx pgx.Tx, actor int64, product int64, qty, cost string) {
	t.Helper()
	var line int64
	err := tx.QueryRow(ctx, `WITH s AS (INSERT INTO suppliers (code, name, created_by)
			VALUES ('NCC' || lpad((SELECT count(*) + 900001 FROM suppliers)::text, 6, '0'), 'NCC thử', $1) RETURNING id),
		p AS (INSERT INTO purchases (code, supplier_id, received_on, freight_mode, goods_total, created_by)
			SELECT 'PN' || lpad((SELECT count(*) + 900001 FROM purchases)::text, 6, '0'), s.id, '2026-12-17', 'total', 0, $1 FROM s RETURNING id)
		INSERT INTO purchase_lines (purchase_id, position, product_id, product_code, product_name, unit_name, qty, base_qty,
			amount, unit_cost) SELECT p.id, 1, $2, 'x', 'x', 'x', 1, 1, 0, 0 FROM p RETURNING id`, actor, product).Scan(&line)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inventory.Apply(ctx, tx, actor, []inventory.Move{{ProductID: product, Kind: inventory.KindPurchase,
		Qty: rat(qty), UnitCost: rat(cost), PurchaseLineID: line}}); err != nil {
		t.Fatal(err)
	}
}

func (f *fx) seed(code, qty, cost string) int64 {
	f.t.Helper()
	p := f.product(code)
	seedStock(f.t, f.ctx, f.tx, f.owner.ID, p.ID, qty, cost)
	return p.ID
}

// stockOf là tồn hiện tại (đơn vị cơ bản) của hàng; checkStock: tồn = Σ sổ kho (FR-407).
func (f *fx) stockOf(product int64) *big.Rat {
	f.t.Helper()
	m, err := inventory.Stock(f.ctx, f.tx, []int64{product})
	if err != nil {
		f.t.Fatal(err)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM product_stock s WHERE s.qty <>
		COALESCE((SELECT sum(m.qty) FROM stock_moves m WHERE m.product_id = s.product_id), 0)`).Scan(&n); err != nil || n != 0 {
		f.t.Fatalf("tồn lệch sổ kho ở %d hàng (%v)", n, err)
	}
	return m[product].Qty
}

func (f *fx) wantStock(product int64, want string) {
	f.t.Helper()
	if got := f.stockOf(product); got.Cmp(rat(want)) != 0 {
		f.t.Errorf("tồn = %s, muốn %s", got.FloatString(6), want)
	}
}

// lineCost đọc sale_lines.cost (nil = chưa có giá vốn).
func (f *fx) lineCost(lineID int64) *int64 {
	f.t.Helper()
	var c *int64
	if err := f.tx.QueryRow(f.ctx, `SELECT cost FROM sale_lines WHERE id = $1`, lineID).Scan(&c); err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fx) sell(code, unit, qty string) *sales.Order {
	f.t.Helper()
	ln := f.line(code, unit, qty)
	ln.Price = i64(100000)
	return f.mustCreate(f.owner, sales.OrderInput{Lines: []sales.LineInput{ln}, Cash: 1 << 40})
}

// 2.1: hóa đơn 3 cây trừ 3; dòng ghi giá vốn 3 × giá vốn bình quân lúc đó (làm tròn đồng).
func TestNH2_1_HoaDonTruKho(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "10", "118748.5")
	o := f.sell("SH-25X50-12", "cây", "3")
	f.wantStock(p, "7")
	if c := f.lineCost(o.Lines[0].ID); c == nil || *c != 356246 { // 3 × 118.748,5 = 356.245,5 → 356.246
		t.Errorf("giá vốn dòng = %v, muốn 356.246", c)
	}
}

// 2.2: bán theo mét (1 cây = 6 m): 12 m giảm đúng 2 cây; 1 m sáu lần giảm 1 cây.
func TestNH2_2_QuyDoi(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "10", "120000")
	o := f.sell("SH-25X50-12", "mét", "12")
	f.wantStock(p, "8")
	if c := f.lineCost(o.Lines[0].ID); c == nil || *c != 240000 {
		t.Errorf("giá vốn 12 m = %v, muốn 240.000", c)
	}
	for i := 0; i < 6; i++ {
		f.sell("SH-25X50-12", "mét", "1")
	}
	if s := inventory.FormatQty(f.stockOf(p)); s != "7" {
		t.Errorf("sau sáu lần 1 m: tồn hiện %s, muốn 7", s)
	}
}

// 2.3: tồn 2 mà bán 5: bán được, tồn −3.
func TestNH2_3_BanAm(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "2", "120000")
	f.sell("SH-25X50-12", "cây", "5")
	f.wantStock(p, "-3")
}

// 2.5: hủy hóa đơn thường trả lại đúng số đã trừ (theo mét: đúng 2 cây).
func TestNH2_5_HuyHoaDon(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "10", "120000")
	o := f.sell("SH-25X50-12", "mét", "12")
	if _, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "nhập nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(p, "10")
}

// 2.6: phiếu đổi trả trả 1 cây, lấy 2 cây hàng khác: hàng trả +1, hàng đổi −2. Hàng trả nhập lại với giá vốn đã ghi
// trên dòng gốc, không phải giá vốn hiện tại; giá vốn bình quân không đổi.
func TestNH2_6_DoiTra(t *testing.T) {
	f := newFx(t)
	a := f.seed("SH-25X50-12", "10", "100000")
	b := f.seed("SH-13X26-12", "10", "50000")
	o := f.sell("SH-25X50-12", "cây", "3")
	seedStock(t, f.ctx, f.tx, f.owner.ID, a, "7", "130000") // vốn bình quân thành (7·100.000 + 7·130.000)/14 = 115.000
	nl := f.line("SH-13X26-12", "cây", "2")
	nl.Price = i64(100000)
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("1")}}, NewLines: []sales.LineInput{nl}, Cash: 1 << 40})
	if err != nil {
		t.Fatal(err)
	}
	f.wantStock(a, "15")
	f.wantStock(b, "8")
	var cost string
	if err := f.tx.QueryRow(f.ctx, `SELECT m.unit_cost::text FROM stock_moves m JOIN return_lines rl ON rl.id = m.return_line_id
		WHERE rl.return_id = $1`, r.ID).Scan(&cost); err != nil {
		t.Fatal(err)
	}
	if rat(cost).Cmp(rat("100000")) != 0 {
		t.Errorf("hàng trả nhập lại với vốn %s, muốn vốn dòng gốc 100.000", cost)
	}
	if l, _ := inventory.Stock(f.ctx, f.tx, []int64{a}); l[a].Avg.Cmp(rat("115000")) != 0 {
		t.Errorf("đổi trả làm đổi giá vốn bình quân: %s", l[a].Avg.FloatString(4))
	}
}

// 2.6: Khách không lấy (đơn có giao, chưa đi) trả hết hàng về kho.
func TestNH2_6_KhachKhongLay(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "10", "100000")
	o := f.sell("SH-25X50-12", "cây", "4")
	if err := delivery.CreateForOrder(f.ctx, f.tx, f.owner.ID, f.now, o.ID, delivery.Info{Method: "pickup", Date: f.now},
		delivery.AssignInput{}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(p, "6")
	if _, err := sales.NoTake(f.ctx, f.tx, f.owner, f.now, o.ID, sales.NoTakeInput{Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(p, "10")
}

// 2.7: bán 10 m tôn sóng (hàng chế biến, nguyên liệu tôn phẳng hệ số 1,05): tôn phẳng giảm 10,5; hàng chế biến không
// có tồn riêng; giá vốn dòng = 10 × 1,05 × vốn tôn phẳng. Hủy trả lại tôn phẳng.
func TestNH2_7_HangCheBien(t *testing.T) {
	f := newFx(t)
	wave := f.product("TON-DASC-DD-SLP-3D")
	flat := f.seed("TON-DASC-DD-PHANG-3D", "100", "80000")
	if _, err := f.tx.Exec(f.ctx, `UPDATE product_recipes SET material_qty = 1.05 WHERE product_id = $1`, wave.ID); err != nil {
		t.Fatal(err)
	}
	o := f.sell("TON-DASC-DD-SLP-3D", wave.BaseUnit, "10")
	f.wantStock(flat, "89.5")
	if c := f.lineCost(o.Lines[0].ID); c == nil || *c != 840000 {
		t.Errorf("giá vốn 10 m tôn sóng = %v, muốn 840.000", c)
	}
	if n := f.count(`SELECT count(*) FROM product_stock WHERE product_id = ` + itoa(wave.ID)); n != 0 {
		t.Errorf("hàng chế biến có %d dòng tồn", n)
	}
	if _, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "nhập nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(flat, "100")
}

// 2.8: hàng chưa có giá vốn vẫn bán được, dòng ghi giá vốn trống.
func TestNH2_8_ChuaCoGiaVon(t *testing.T) {
	f := newFx(t)
	o := f.sell("SH-25X50-12", "cây", "2")
	if c := f.lineCost(o.Lines[0].ID); c != nil {
		t.Errorf("giá vốn dòng = %d, muốn trống", *c)
	}
	f.wantStock(f.product("SH-25X50-12").ID, "-2")
}

// Biên: hóa đơn trước 0.7.0 (không có dòng sổ kho) hủy hoặc đổi trả thì không cộng kho (chưa từng trừ).
func TestNH2_HoaDonCuKhongCongKho(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "10", "100000")
	old := f.sell("SH-25X50-12", "cây", "3")
	old2 := f.sell("SH-25X50-12", "cây", "2")
	// Giả hóa đơn cũ: hóa đơn không có dòng sổ kho. Sổ kho không xóa được, nên dựng lại hai hóa đơn bằng SQL chép từ
	// hai hóa đơn vừa lập (cùng dòng), không qua Apply.
	ids := f.legacyCopy(old.ID, "BH900101")
	ids2 := f.legacyCopy(old2.ID, "BH900102")
	f.wantStock(p, "5")
	if _, err := f.cancel(f.owner, ids, sales.CancelInput{Reason: "hóa đơn cũ", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(p, "5")
	o2 := f.get(ids2)
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, ids2, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o2.Lines[0].ID, Qty: rat("1")}}}); err != nil {
		t.Fatal(err)
	}
	f.wantStock(p, "5")
}

// legacyCopy chép hóa đơn id (đầu, dòng) sang mã code bằng SQL, không có dòng sổ kho: như hóa đơn lập trước 0.7.0.
func (f *fx) legacyCopy(id int64, code string) int64 {
	f.t.Helper()
	var nid int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, created_at, seller_id, price_list_id, goods_total,
			rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given)
		SELECT $2, created_at, seller_id, price_list_id, goods_total, rounding_step, rounding_mode, rounding_adj, amount_due,
			amount_due, amount_due FROM sale_orders WHERE id = $1 RETURNING id`, id, code).Scan(&nid); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name,
			unit_name, qty, list_price, unit_price, discount_per_unit, amount)
		SELECT $2, position, product_id, product_code, product_name, unit_name, qty, list_price, unit_price,
			discount_per_unit, amount FROM sale_lines WHERE order_id = $1`, id, nid); err != nil {
		f.t.Fatal(err)
	}
	return nid
}

func itoa(v int64) string { return big.NewInt(v).String() }

// Trường hợp biên của đặc tả 006 (6 lần 1 m = đúng 1 cây): sau sáu lần bán 1 m tồn đúng 7 cây, không còn phần dư
// 1e-20 (phần dư làm hàng rơi vào lọc Tồn âm, kiểm kho đếm đúng mà vẫn báo lệch). Sổ kho vẫn khớp tồn.
func TestNH2_2_SauLanMetKhongDu(t *testing.T) {
	f := newFx(t)
	p := f.seed("SH-25X50-12", "1", "120000")
	for i := 0; i < 6; i++ {
		f.sell("SH-25X50-12", "mét", "1")
	}
	f.wantStock(p, "0")
	for i := 0; i < 6; i++ {
		f.sell("SH-25X50-12", "mét", "1")
	}
	f.wantStock(p, "-1")
}
