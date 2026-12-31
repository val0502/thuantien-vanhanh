package legacy_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/legacy"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Câu chuyện 2 (QT-04): nhập hóa đơn cũ, nợ cũ. Danh mục mẫu thật (SH-2X4-12 cây, đơn vị mét mã cũ SH-2X4-12-MET;
// BAT-NANO đơn vị cái mã cũ BAT-NANO-LE; NANO9-394 mét). Khách chỉ qua mã.

type importFx struct {
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
}

func newImportFx(t *testing.T) *importFx {
	t.Helper()
	ctx := context.Background()
	tx := testkit.SampleTx(t)
	owner, staff := users(t, tx)
	for _, c := range []struct{ code, phone string }{{"KH000010", "0900 000 010"}, {"KH000048", ""}} {
		if _, err := tx.Exec(ctx, `INSERT INTO customers (code, name, phone, address, created_at, created_by)
			VALUES ($1, 'Khách '||$1, $2, 'Ấp 1', now(), $3)`, c.code, c.phone, owner.ID); err != nil {
			t.Fatal(err)
		}
	}
	// Giá vốn SH-2X4-12: 50.000 một cây (T12). BAT-NANO ngừng bán (2.5).
	if _, err := tx.Exec(ctx, `INSERT INTO product_stock (product_id, qty, avg_cost) SELECT id, 0, 50000 FROM products WHERE code = 'SH-2X4-12'
		ON CONFLICT (product_id) DO UPDATE SET avg_cost = 50000`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE products SET status = 'discontinued' WHERE code = 'BAT-NANO'`); err != nil {
		t.Fatal(err)
	}
	return &importFx{tx: tx, owner: owner, staff: staff, now: time.Date(2026, 12, 31, 15, 0, 0, 0, legacy.VN)}
}

func d(s string) time.Time {
	t, err := time.ParseInLocation("02/01/2006 15:04", s, legacy.VN)
	if err != nil {
		panic(err)
	}
	return t
}

func ln(code, unit, qty string, price, amount int64) legacy.Line {
	return legacy.Line{ProductCode: code, Unit: unit, Qty: units.MustDecimal(qty), UnitPrice: price, Amount: amount}
}

// storyFile: kịch bản độc lập câu chuyện 2.
func storyFile() *legacy.File {
	return &legacy.File{Orders: []legacy.Order{
		{Row: 2, Code: "HD000101", At: d("20/12/2026 08:30"), CustomerCode: "KH000010", Seller: "NV A", PriceList: "Bảng giá chung",
			Note: "giao chiều", GoodsTotal: 300000, Discount: 10000, Charges: 20000, Due: 310000, Cash: 100000, Transfer: 50000,
			Lines: []legacy.Line{ln("SH-2X4-12", "cây", "2", 120000, 240000), ln("SH-2X4-12-MET", "mét", "1.5", 40000, 60000)}},
		{Row: 3, Code: "HD000102", At: d("20/12/2026 09:00"), CustomerCode: "KH000010", Cancelled: true, GoodsTotal: 90000, Due: 90000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "1", 90000, 90000)}},
		{Row: 4, Code: "HD000103", At: d("21/12/2026 07:00"), CustomerCode: "KH000010", Cancelled: true, GoodsTotal: 100000, Due: 100000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "1", 100000, 100000)}},
		{Row: 5, Code: "HD000103.01", At: d("21/12/2026 07:10"), CustomerCode: "KH000010", EditedFrom: "HD000103", GoodsTotal: 120000, Due: 120000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "1.2", 100000, 120000)}},
		{Row: 6, Code: "HDO1790755284619", At: d("22/12/2026 10:00"), GoodsTotal: 50003, Due: 50000, Cash: 50000,
			Lines: []legacy.Line{ln("NANO9-394", "", "0.5", 100006, 50003)}},
		{Row: 7, Code: "HD000104", At: d("22/12/2026 11:00"), CustomerCode: "KH000048", GoodsTotal: 15000, Due: 15000, Cash: 15000,
			Lines: []legacy.Line{ln("BAT-NANO-LE", "", "3", 5000, 15000)}},
		{Row: 8, Code: "HD000105", At: d("23/12/2026 16:00"), GoodsTotal: 80000, Due: 80000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "0.8", 100000, 80000)}},
		{Row: 9, Code: "HD000049.01", At: d("24/12/2026 08:00"), CustomerCode: "KH000048", GoodsTotal: 220000, Due: 220000, Cash: 280000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "2.2", 100000, 220000)}},
	}}
}

func scalar[T any](t *testing.T, tx pgx.Tx, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func TestQT11_2_NhapHoaDonCu(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	tx := fx.tx
	if _, err := legacy.Import(ctx, tx, fx.staff, fx.now, "hd.xlsx", storyFile()); !errors.As(err, new(*auth.ForbiddenError)) {
		t.Fatalf("thu ngân nhập: %v, muốn bị chặn (2.10)", err)
	}
	r, err := legacy.Import(ctx, tx, fx.owner, fx.now, "hd.xlsx", storyFile())
	if err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if r.Added != 8 || r.Same != 0 || r.Diff != 0 {
		t.Errorf("kết quả: %+v", r)
	}
	// 2.1: giữ đủ thông tin, nhãn nguồn.
	var src, cust, seller, list, note string
	var at time.Time
	var goods, disc, charges, due, cash, xfer, adj int64
	if err := tx.QueryRow(ctx, `SELECT source, created_at, customer_code, seller_name, price_list_name, note, goods_total, discount_amount,
		charges_total, amount_due, paid_cash, paid_transfer, rounding_adj FROM sale_orders WHERE code = 'HD000101'`).Scan(&src, &at, &cust,
		&seller, &list, &note, &goods, &disc, &charges, &due, &cash, &xfer, &adj); err != nil {
		t.Fatal(err)
	}
	if src != "kiotviet" || !at.Equal(d("20/12/2026 08:30")) || cust != "KH000010" || seller != "NV A" || list != "Bảng giá chung" ||
		note != "giao chiều" || goods != 300000 || disc != 10000 || charges != 20000 || due != 310000 || cash != 100000 || xfer != 50000 || adj != 0 {
		t.Errorf("đơn HD000101: %s %v %s %s %s %s %d %d %d %d %d %d %d", src, at, cust, seller, list, note, goods, disc, charges, due, cash, xfer, adj)
	}
	if got := scalar[string](t, tx, `SELECT string_agg(l.product_code||' '||l.unit_name||' '||l.qty::text||' '||l.unit_price||' '||l.amount||' '||
		l.order_discount_share||' '||coalesce(l.cost::text, '-')||' '||(l.product_unit_id IS NOT NULL), ' | ' ORDER BY l.position)
		FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id WHERE o.code = 'HD000101'`); got !=
		"SH-2X4-12 cây 2 120000 240000 8000 100000 false | SH-2X4-12 mét 1.5 40000 60000 2000 12500 true" {
		t.Errorf("dòng HD000101: %q", got)
	}
	if got := scalar[int64](t, tx, `SELECT sum(c.amount) FROM sale_charges c JOIN sale_orders o ON o.id = c.order_id WHERE o.code = 'HD000101'`); got != 20000 {
		t.Errorf("thu khác: %d", got)
	}
	// Làm tròn KiotViet: cần trả lệch tiền hàng vài đồng.
	if got := scalar[int64](t, tx, `SELECT rounding_adj FROM sale_orders WHERE code = 'HDO1790755284619'`); got != -3 {
		t.Errorf("HDO lệch làm tròn: %d, muốn -3", got)
	}
	// 2.2 (phần nợ): nợ khách = cần trả − đã trả, đơn hủy không tính, trả dư thì âm; khách lẻ còn nợ.
	debt := func(where string) int64 {
		return scalar[int64](t, tx, `SELECT coalesce(sum(b.debt), 0)::bigint FROM sale_order_balances b JOIN sale_orders o ON o.id = b.order_id WHERE `+where)
	}
	if got := debt(`o.customer_code = 'KH000010'`); got != 160000+120000 {
		t.Errorf("nợ KH000010: %d, muốn 280.000", got)
	}
	if got := debt(`o.customer_code = 'KH000048'`); got != -60000 {
		t.Errorf("nợ KH000048: %d, muốn -60.000 (trả dư)", got)
	}
	if got := debt(`o.code = 'HD000105'`); got != 80000 {
		t.Errorf("khách lẻ còn nợ: %d", got)
	}
	// 2.3: đơn hủy giữ lịch sử, không vào báo cáo.
	if got := scalar[string](t, tx, `SELECT status||' '||cancel_reason||' '||cancel_refund FROM sale_orders WHERE code = 'HD000102'`); got != "cancelled Hủy trên KiotViet 0" {
		t.Errorf("đơn hủy: %q", got)
	}
	if got := scalar[int64](t, tx, `SELECT count(*) FROM report_sales r JOIN sale_orders o ON o.id = r.order_id WHERE o.code IN ('HD000102', 'HD000103')`); got != 0 {
		t.Errorf("đơn hủy vào báo cáo: %d dòng", got)
	}
	// 2.9: báo cáo có đơn hoàn thành: doanh thu sau giảm đơn.
	if got := scalar[int64](t, tx, `SELECT sum(r.revenue) FROM report_sales r JOIN sale_orders o ON o.id = r.order_id WHERE o.code = 'HD000101'`); got != 290000 {
		t.Errorf("doanh thu báo cáo HD000101: %d, muốn 290.000", got)
	}
	// 2.4: đơn sửa nối bản gốc.
	if got := scalar[string](t, tx, `SELECT g.code FROM sale_orders o JOIN sale_orders g ON g.id = o.edited_from_id WHERE o.code = 'HD000103.01'`); got != "HD000103" {
		t.Errorf("sửa từ: %q", got)
	}
	// 2.5: món ngừng bán, mã cũ của đơn vị.
	if got := scalar[string](t, tx, `SELECT l.product_code||' '||l.unit_name FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id WHERE o.code = 'HD000104'`); got != "BAT-NANO cái" {
		t.Errorf("món ngừng bán qua mã cũ: %q", got)
	}
	// 2.8: không vào sổ quỹ, không trừ tồn (chưa kiểm kê món nào).
	if got := scalar[int64](t, tx, `SELECT count(*) FROM cash_entries WHERE code LIKE 'HD%'`); got != 0 {
		t.Errorf("sổ quỹ có %d dòng hóa đơn cũ", got)
	}
	if got := scalar[int64](t, tx, `SELECT count(*) FROM stock_moves m JOIN sale_lines l ON l.id = m.sale_line_id JOIN sale_orders o ON o.id = l.order_id WHERE o.source = 'kiotviet'`); got != 0 {
		t.Errorf("trừ tồn %d dòng khi chưa kiểm kê", got)
	}
	if got := scalar[int64](t, tx, `SELECT count(*) FROM legacy_imports WHERE orders_added = 8 AND file_name = 'hd.xlsx'`); got != 1 {
		t.Errorf("lần nhập: %d", got)
	}
}

// T9: nhập lại: đơn giống bỏ qua; khác (trạng thái, đã trả, dòng) không sửa, báo danh sách lệch.
func TestQT11_T9_NhapLai(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	if _, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd1.xlsx", storyFile()); err != nil {
		t.Fatal(err)
	}
	f := storyFile()
	f.Orders[0].Cancelled = true                        // HD000101 hủy trên KiotViet
	f.Orders[6].Cash = 80000                            // HD000105 đã trả thêm
	f.Orders[4].Lines[0].Qty = units.MustDecimal("0.6") // HDO đổi dòng
	f.Orders = append(f.Orders, legacy.Order{Row: 10, Code: "HD000106", At: d("25/12/2026 08:00"), GoodsTotal: 10000, Due: 10000, Cash: 10000,
		Lines: []legacy.Line{ln("NANO9-394", "mét", "0.1", 100000, 10000)}})
	r, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd2.xlsx", f)
	if err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập lại: %v %v", err, r.Errors)
	}
	if r.Added != 1 || r.Same != 5 || r.Diff != 3 {
		t.Errorf("kết quả: thêm %d, giống %d, khác %d; muốn 1, 5, 3", r.Added, r.Same, r.Diff)
	}
	got := scalar[string](t, fx.tx, `SELECT string_agg(o.code||' '||x.what||': '||x.old_value||' → '||x.new_value, ' | ' ORDER BY o.code, x.what)
		FROM legacy_diffs x JOIN sale_orders o ON o.id = x.order_id`)
	for _, want := range []string{"HD000101 status: Hoàn thành → Đã hủy", "HD000105 paid: đã trả 0 → đã trả 80.000", "HDO1790755284619 lines: "} {
		if !strings.Contains(got, want) {
			t.Errorf("danh sách lệch %q thiếu %q", got, want)
		}
	}
	if got := scalar[string](t, fx.tx, `SELECT status||' '||paid_cash FROM sale_orders WHERE code = 'HD000101'`); got != "completed 100000" {
		t.Errorf("đơn lệch bị sửa: %q", got)
	}
	// Lần thứ ba, file như lần hai: vẫn báo lệch (chưa ai xử), không thêm đơn.
	r, err = legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd3.xlsx", f)
	if err != nil || r.Added != 0 || r.Diff != 3 || r.Same != 6 {
		t.Errorf("lần ba: %+v %v", r, err)
	}
}

// 2.6, 2.7, 4.2 và các lỗi khác: báo từng dòng, không ghi gì.
func TestQT11_2_6_LoiKhongGhiGi(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	if err := legacy.SetCutover(ctx, fx.tx, fx.owner, fx.now, "2027-01-05"); err != nil {
		t.Fatal(err)
	}
	f := storyFile()
	f.Orders[0].Lines[1].Row = 3
	f.Orders[0].Lines[1].ProductCode = "XYZ-KHONG-CO"
	f.Orders[1].CustomerCode = "KH999999"
	f.Orders[3].EditedFrom = "HD000999"
	f.Orders[6].Lines[0].Row = 9
	f.Orders[6].Lines[0].Unit = "thùng"
	f = &legacy.File{Orders: append(f.Orders,
		legacy.Order{Row: 10, Code: "HD000107", At: d("05/01/2027 08:00"), GoodsTotal: 10000, Due: 10000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "0.1", 100000, 10000)}},
		legacy.Order{Row: 11, Code: "BH000001", At: d("02/01/2027 08:00"), GoodsTotal: 10000, Due: 10000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "0.1", 100000, 10000)}},
	)}
	f.Costs = []legacy.Cost{{Row: 2, ProductCode: "TON-DASC-DD-SLP-3D", Cost: 1000}}
	r, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "loi.xlsx", f)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range r.Errors {
		got = append(got, e.Error())
	}
	want := []string{
		"Hoa don dòng 3: không có mã khách KH999999",
		"Hoa don dòng 5: Sửa từ HD000999: không có hóa đơn này",
		"Hoa don dòng 10: thời gian 05/01/2027 08:00 từ ngày chốt 05/01/2027 trở đi (đơn từ ngày chốt nhập trên hệ thống mới)",
		`Hoa don dòng 11: mã hóa đơn "BH000001" không phải mã KiotViet (HD…, HDO…)`,
		`Dong hang dòng 3: không có mã hàng "XYZ-KHONG-CO"`,
		`Dong hang dòng 9: hàng NANO9-394 không có đơn vị "thùng"`,
		"Gia von dau ky dòng 2: TON-DASC-DD-SLP-3D là hàng chế biến: giá vốn theo nguyên liệu",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lỗi:\n%s\nmuốn:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if n := scalar[int64](t, fx.tx, `SELECT count(*) FROM sale_orders WHERE source = 'kiotviet'`); n != 0 {
		t.Errorf("có lỗi mà vẫn ghi %d đơn", n)
	}
	if n := scalar[int64](t, fx.tx, `SELECT count(*) FROM legacy_imports`); n != 0 {
		t.Errorf("có lỗi mà vẫn ghi lần nhập")
	}
}

// 2.2: so nợ từng khách với file khách KiotViet: khớp, lệch (mã, số trong file, số trên hệ thống).
func TestQT11_2_2_SoNoKhach(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	if _, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd.xlsx", storyFile()); err != nil {
		t.Fatal(err)
	}
	r, err := legacy.CompareDebts(ctx, fx.tx, map[string]int64{"KH000010": 280000, "KH000048": -50000, "KH000077": 0, "KH000078": 15000})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range r.Diffs {
		got = append(got, x.Code+" "+itoa(x.Want)+" "+itoa(x.Got))
	}
	if r.Match != 2 || strings.Join(got, ", ") != "KH000048 -50000 -60000, KH000078 15000 0" {
		t.Errorf("so nợ: khớp %d, lệch %q", r.Match, strings.Join(got, ", "))
	}
}
