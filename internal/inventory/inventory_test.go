package inventory_test

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

// fx dựng hàng và các dòng chứng từ thật (sổ kho có khóa ngoại tới dòng phiếu nhập, hóa đơn, phiếu kiểm).
type fx struct {
	t        *testing.T
	ctx      context.Context
	tx       pgx.Tx
	user     int64
	cat      int64
	unit     int64
	purchase int64
	order    int64
	pos      int
}

func newFx(t *testing.T, tx pgx.Tx) *fx {
	f := &fx{t: t, ctx: context.Background(), tx: tx}
	f.user = f.id(`INSERT INTO users (username, password_hash, role_id) VALUES ('chu_kho', 'x', (SELECT id FROM roles WHERE is_director)) RETURNING id`)
	f.cat = f.id(`INSERT INTO categories (name) VALUES ('SẮT THÉP') RETURNING id`)
	f.unit = f.id(`INSERT INTO units (name) VALUES ('cây') RETURNING id`)
	sup := f.id(`INSERT INTO suppliers (code, name, created_by) VALUES ('NCC900001', 'Thép', $1) RETURNING id`, f.user)
	f.purchase = f.id(`INSERT INTO purchases (code, supplier_id, received_on, freight_mode, goods_total, created_by)
		VALUES ('PN900001', $1, '2026-12-26', 'total', 0, $2) RETURNING id`, sup, f.user)
	f.order = f.id(`INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step, rounding_mode,
		rounding_adj, amount_due) VALUES ('BH900001', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 0, 100,
		'down', 0, 0) RETURNING id`, f.user)
	return f
}

func (f *fx) id(sql string, args ...any) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (f *fx) product(code string) int64 {
	return f.id(`INSERT INTO products (code, name, category_id, base_unit_id) VALUES ($1, $1, $2, $3) RETURNING id`, code, f.cat, f.unit)
}

func (f *fx) purchaseLine(product int64) int64 {
	f.pos++
	return f.id(`INSERT INTO purchase_lines (purchase_id, position, product_id, product_code, product_name, unit_name,
		qty, base_qty, amount, unit_cost) VALUES ($1, $2, $3, 'x', 'x', 'cây', 1, 1, 0, 0) RETURNING id`, f.purchase, f.pos, product)
}

func (f *fx) saleLine(product int64) int64 {
	f.pos++
	return f.id(`INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name, unit_name, qty,
		list_price, unit_price, discount_per_unit, amount) VALUES ($1, $2, $3, 'x', 'x', 'cây', 1, 0, 0, 0, 0) RETURNING id`, f.order, f.pos, product)
}

func (f *fx) countLine(product int64) int64 {
	f.pos++
	c := f.id(`INSERT INTO stock_counts (code, scope, created_by) VALUES ($1, 'Hàng chọn', $2) RETURNING id`, fmt.Sprintf("KK9%05d", f.pos), f.user)
	return f.id(`INSERT INTO stock_count_lines (count_id, product_id) VALUES ($1, $2) RETURNING id`, c, product)
}

func (f *fx) buy(product int64, qty, cost string) inventory.Result {
	f.t.Helper()
	return f.apply(inventory.Move{ProductID: product, Kind: inventory.KindPurchase, Qty: rat(qty), UnitCost: rat(cost),
		PurchaseLineID: f.purchaseLine(product)})
}

func (f *fx) sell(product int64, qty string) inventory.Result {
	f.t.Helper()
	return f.apply(inventory.Move{ProductID: product, Kind: inventory.KindSale, Qty: new(big.Rat).Neg(rat(qty)),
		SaleLineID: f.saleLine(product)})
}

func (f *fx) count(product int64, diff string) inventory.Result {
	f.t.Helper()
	return f.apply(inventory.Move{ProductID: product, Kind: inventory.KindCount, Qty: rat(diff), CountLineID: f.countLine(product)})
}

func (f *fx) apply(m inventory.Move) inventory.Result {
	f.t.Helper()
	res, err := inventory.Apply(f.ctx, f.tx, f.user, []inventory.Move{m})
	if err != nil {
		f.t.Fatalf("Apply %+v: %v", m, err)
	}
	checkStock(f.t, f.tx)
	return res[0]
}

// checkStock: tồn mỗi hàng bằng tổng sổ kho (FR-407).
func checkStock(t *testing.T, q db.Conn) {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), `SELECT count(*) FROM product_stock s WHERE s.qty <>
		COALESCE((SELECT sum(m.qty) FROM stock_moves m WHERE m.product_id = s.product_id), 0)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tồn lệch sổ kho ở %d hàng (%v)", n, err)
	}
}

func (f *fx) level(product int64) inventory.Level {
	f.t.Helper()
	m, err := inventory.Stock(f.ctx, f.tx, []int64{product})
	if err != nil {
		f.t.Fatal(err)
	}
	return m[product]
}

func eq(t *testing.T, what string, got *big.Rat, want string) {
	t.Helper()
	if want == "" {
		if got != nil {
			t.Errorf("%s = %s, muốn trống", what, got.FloatString(6))
		}
		return
	}
	if got == nil || got.Cmp(rat(want)) != 0 {
		s := "trống"
		if got != nil {
			s = got.FloatString(6)
		}
		t.Errorf("%s = %s, muốn %s", what, s, want)
	}
}

// research R3: nhập vào tồn 0 lấy vốn lần nhập; nhập tiếp tính bình quân gia quyền, lưu 4 số lẻ.
func TestNH_BinhQuan_NhapTiep(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("SH-2X4-12")
	r := f.buy(p, "200", "118748")
	eq(t, "avg lần đầu", r.Avg, "118748")
	eq(t, "tồn", r.QtyAfter, "200")
	r = f.buy(p, "100", "121000")
	// (200·118.748 + 100·121.000) / 300 = 119.498,6666… → 119.498,6667
	eq(t, "avg nhập tiếp", r.Avg, "119498.6667")
	eq(t, "tồn", r.QtyAfter, "300")
	l := f.level(p)
	eq(t, "Stock avg", l.Avg, "119498.6667")
	eq(t, "Stock qty", l.Qty, "300")
}

// Đề xuất 14: tồn âm rồi nhập thì vốn = vốn lần nhập (cách làm sai: gộp tồn âm, ra (−5·118.748 + 10·120.000)/5).
func TestNH_BinhQuan_TonAm(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("SH-2X4-12")
	f.buy(p, "10", "118748")
	f.sell(p, "15")
	r := f.buy(p, "10", "120000")
	eq(t, "avg sau tồn âm", r.Avg, "120000")
	eq(t, "tồn", r.QtyAfter, "5")
}

// Đề xuất 16: tồn ban đầu chưa có giá vốn (kiểm kho thêm 10) rồi nhập: vốn lần nhập, không gộp với trống.
func TestNH_BinhQuan_ChuaCoGiaVon(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("TON-4D5")
	r := f.count(p, "10")
	eq(t, "avg sau kiểm", r.Avg, "")
	eq(t, "vốn dòng kiểm", r.UnitCost, "")
	r = f.buy(p, "5", "100")
	eq(t, "avg", r.Avg, "100")
	eq(t, "tồn", r.QtyAfter, "15")
}

// Xuất không đổi giá vốn; dòng sổ ghi avg lúc xuất. Chưa có giá vốn thì vẫn xuất, vốn trống (2.8).
func TestNH_Xuat_KhongDoiGiaVon(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("SH-2X4-12")
	f.buy(p, "200", "118748")
	r := f.sell(p, "3")
	eq(t, "avg sau xuất", r.Avg, "118748")
	eq(t, "vốn dòng xuất", r.UnitCost, "118748")
	eq(t, "tồn", r.QtyAfter, "197")
	q := f.product("XI-MANG")
	r = f.sell(q, "2")
	eq(t, "vốn hàng chưa có giá vốn", r.UnitCost, "")
	eq(t, "tồn âm", r.QtyAfter, "-2")
}

// 1 cây = 6 m: sáu lần bán 1 m giảm 1 cây (không làm tròn từng lần về 0,167); 12 m giảm đúng 2 cây.
func TestNH_Xuat_QuyDoiKhongLamTron(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("SH-2X4-12")
	f.buy(p, "10", "118748")
	sixth := units.ToBase(rat("1"), "base", rat("6"))
	for i := 0; i < 6; i++ {
		f.apply(inventory.Move{ProductID: p, Kind: inventory.KindSale, Qty: new(big.Rat).Neg(sixth), SaleLineID: f.saleLine(p)})
	}
	got := f.level(p).Qty
	diff := new(big.Rat).Sub(got, rat("9"))
	if diff.Abs(diff).Cmp(rat("1/1000000000000000")) > 0 {
		t.Errorf("sáu lần 1 m: tồn %s, muốn 9", got.FloatString(20))
	}
	if s := inventory.FormatQty(got); s != "9" {
		t.Errorf("tồn hiện %q, muốn 9", s)
	}
	eq(t, "12 m", units.ToBase(rat("12"), "base", rat("6")), "2")
	eq(t, "2 tấm loại 1 tấm = 0,64 m2", units.ToBase(rat("2"), "unit", rat("0.64")), "1.28")
	eq(t, "đơn vị cơ bản", units.ToBase(rat("3"), "", nil), "3")
}

// FR-405: hàng chế biến trừ nguyên liệu theo hệ số, không có dòng tồn riêng; giá vốn = vốn nguyên liệu × hệ số.
func TestNH_HangCheBien(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	flat := f.product("TON-PHANG")
	wave := f.product("TON-SONG")
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1.05)`, wave, flat); err != nil {
		t.Fatal(err)
	}
	f.buy(flat, "100", "80000")
	cost, err := inventory.CostOf(f.ctx, f.tx, wave, rat("10"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "giá vốn 10 m tôn sóng", cost, "840000") // 10 × 1,05 × 80.000
	r := f.sell(wave, "10")
	if r.ProductID != flat {
		t.Errorf("sổ kho ghi hàng %d, muốn nguyên liệu %d", r.ProductID, flat)
	}
	eq(t, "tồn tôn phẳng", f.level(flat).Qty, "89.5")
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM product_stock WHERE product_id = $1`, wave).Scan(&n); err != nil || n != 0 {
		t.Errorf("hàng chế biến có %d dòng tồn (%v)", n, err)
	}
	if _, err := inventory.Apply(f.ctx, f.tx, f.user, []inventory.Move{{ProductID: wave, Kind: inventory.KindPurchase,
		Qty: rat("1"), UnitCost: rat("1"), PurchaseLineID: f.purchaseLine(wave)}}); err == nil {
		t.Error("nhập hàng chế biến phải bị từ chối")
	}
	none, err := inventory.CostOf(f.ctx, f.tx, f.product("CHUA-NHAP"), rat("1"))
	if err != nil || none != nil {
		t.Errorf("hàng chưa có giá vốn: %v %v, muốn trống", none, err)
	}
}

// History: dòng sổ mới trước, kèm mã chứng từ.
func TestNH_LichSu(t *testing.T) {
	f := newFx(t, testkit.Tx(t))
	p := f.product("SH-2X4-12")
	f.buy(p, "200", "118748")
	f.sell(p, "3")
	h, err := inventory.History(f.ctx, f.tx, p, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 2 || h[0].Kind != inventory.KindSale || h[0].DocCode != "BH900001" || h[1].DocCode != "PN900001" {
		t.Fatalf("lịch sử: %+v", h)
	}
	eq(t, "tồn sau dòng bán", h[0].QtyAfter, "197")
}

// Hai giao dịch cùng xuất một hàng: không mất số (khóa product_stock).
func TestNH_SongSong(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f := newFx(t, setup)
	p := f.product("SH-2X4-12")
	f.buy(p, "100", "1000")
	lines := []int64{f.saleLine(p), f.saleLine(p)}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range lines {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer tx.Rollback(ctx)
			if _, err := inventory.Apply(ctx, tx, f.user, []inventory.Move{{ProductID: p, Kind: inventory.KindSale,
				Qty: rat("-1"), SaleLineID: lines[i]}}); err != nil {
				errs[i] = err
				return
			}
			errs[i] = tx.Commit(ctx)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var qty string
	if err := pool.QueryRow(ctx, `SELECT qty::text FROM product_stock WHERE product_id = $1`, p).Scan(&qty); err != nil || rat(qty).Cmp(rat("98")) != 0 {
		t.Errorf("tồn sau hai lần xuất song song = %s, muốn 98 (%v)", qty, err)
	}
	checkStock(t, pool)
}

// Thứ tự khóa: hai giao dịch xuất hai hàng theo thứ tự ngược nhau không khóa chéo (Apply khóa theo mã hàng tăng dần).
func TestNH_SongSong_HaiHangNguocThuTu(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f := newFx(t, setup)
	a, b := f.product("A"), f.product("B")
	f.buy(a, "10", "1")
	f.buy(b, "10", "1")
	la := []int64{f.saleLine(a), f.saleLine(a)}
	lb := []int64{f.saleLine(b), f.saleLine(b)}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	orders := [][]inventory.Move{
		{{ProductID: a, Kind: inventory.KindSale, Qty: rat("-1"), SaleLineID: la[0]}, {ProductID: b, Kind: inventory.KindSale, Qty: rat("-1"), SaleLineID: lb[0]}},
		{{ProductID: b, Kind: inventory.KindSale, Qty: rat("-1"), SaleLineID: lb[1]}, {ProductID: a, Kind: inventory.KindSale, Qty: rat("-1"), SaleLineID: la[1]}},
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range orders {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer tx.Rollback(ctx)
			if _, err := inventory.Apply(ctx, tx, f.user, orders[i]); err != nil {
				errs[i] = err
				return
			}
			errs[i] = tx.Commit(ctx)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	checkStock(t, pool)
}
