package legacy_test

import (
	"context"
	"testing"
	"time"

	"thuantien/internal/legacy"
	"thuantien/internal/sales"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// Câu chuyện 3: món đã kiểm kê thì hóa đơn cũ sau giờ kiểm trừ tồn; trước hoặc đúng giờ kiểm, món chưa kiểm: không.
// X = NANO9-394 (chưa kiểm), Y = SH-2X4-12 (kiểm 10 cây). Giờ kiểm = giờ của giao dịch test (now() của sổ kho).
func TestQT11_3_TruTonSauKiemKe(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	tx := fx.tx
	var y int64
	var countAt time.Time
	if err := tx.QueryRow(ctx, `SELECT id, now() FROM products WHERE code = 'SH-2X4-12'`).Scan(&y, &countAt); err != nil {
		t.Fatal(err)
	}
	c, err := stockcount.Start(ctx, tx, fx.owner, fx.now, stockcount.StartInput{ProductIDs: []int64{y}})
	if err != nil {
		t.Fatal(err)
	}
	if c, err = stockcount.Get(ctx, tx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.SetLine(ctx, tx, fx.owner, c.ID, c.Lines[0].ID, stockcount.LineInput{Qty: units.MustDecimal("10"), Reason: stockcount.ReasonUnknown}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(ctx, tx, fx.owner, fx.now, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Approve(ctx, tx, fx.owner, fx.now, c.ID); err != nil {
		t.Fatal(err)
	}
	qty := func(code string) string {
		return scalar[string](t, tx, `SELECT coalesce((SELECT trim_scale(s.qty)::text FROM product_stock s JOIN products p ON p.id = s.product_id WHERE p.code = $1), '-')`, code)
	}
	xBefore := qty("NANO9-394")
	f := &legacy.File{Orders: []legacy.Order{
		{Row: 2, Code: "HD000201", At: countAt.Add(-time.Hour), GoodsTotal: 120000, Due: 120000,
			Lines: []legacy.Line{ln("SH-2X4-12", "cây", "1", 120000, 120000)}},
		{Row: 3, Code: "HD000202", At: countAt.Add(time.Hour), GoodsTotal: 560000, Due: 560000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "2", 100000, 200000), ln("SH-2X4-12", "cây", "3", 120000, 360000)}},
		{Row: 4, Code: "HD000203", At: countAt, GoodsTotal: 120000, Due: 120000,
			Lines: []legacy.Line{ln("SH-2X4-12", "cây", "1", 120000, 120000)}},
		{Row: 5, Code: "HD000204", At: countAt.Add(2 * time.Hour), Cancelled: true, GoodsTotal: 120000, Due: 120000,
			Lines: []legacy.Line{ln("SH-2X4-12", "cây", "1", 120000, 120000)}},
	}}
	if r, err := legacy.Import(ctx, tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if got := qty("SH-2X4-12"); got != "7" {
		t.Errorf("tồn Y = %s, muốn 7 (chỉ đơn sau giờ kiểm, hoàn thành)", got)
	}
	if got := qty("NANO9-394"); got != xBefore {
		t.Errorf("tồn X = %s, muốn giữ %s (chưa kiểm)", got, xBefore)
	}
	// 3.2: giá vốn dòng trừ tồn lấy giá vốn lúc đó; sổ kho nối dòng hóa đơn.
	if got := scalar[int64](t, tx, `SELECT count(*) FROM stock_moves m JOIN sale_lines l ON l.id = m.sale_line_id
		JOIN sale_orders o ON o.id = l.order_id WHERE m.kind = 'sale' AND o.code = 'HD000202'`); got != 1 {
		t.Errorf("sổ kho HD000202: %d dòng, muốn 1 (chỉ Y)", got)
	}
	// 3.4: KiotViet hủy đơn đã trừ: báo lệch, không tự cộng lại tồn.
	f.Orders[1].Cancelled = true
	r, err := legacy.Import(ctx, tx, fx.owner, fx.now, "hd2.xlsx", f)
	if err != nil || r.Diff != 1 {
		t.Fatalf("nhập lại: %+v %v", r, err)
	}
	if got := qty("SH-2X4-12"); got != "7" {
		t.Errorf("sau khi KiotViet hủy: tồn Y = %s, muốn giữ 7", got)
	}
}

// countY mở phiếu kiểm SH-2X4-12, ghi số đếm qty (giờ kiểm = now() của giao dịch); approve: gửi và duyệt.
func countY(t *testing.T, fx *importFx, qty string, approve bool) (int64, time.Time) {
	t.Helper()
	ctx := context.Background()
	var y int64
	var at time.Time
	if err := fx.tx.QueryRow(ctx, `SELECT id, now() FROM products WHERE code = 'SH-2X4-12'`).Scan(&y, &at); err != nil {
		t.Fatal(err)
	}
	c, err := stockcount.Start(ctx, fx.tx, fx.owner, fx.now, stockcount.StartInput{ProductIDs: []int64{y}})
	if err != nil {
		t.Fatal(err)
	}
	if c, err = stockcount.Get(ctx, fx.tx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.SetLine(ctx, fx.tx, fx.owner, c.ID, c.Lines[0].ID, stockcount.LineInput{Qty: units.MustDecimal(qty), Reason: stockcount.ReasonUnknown}); err != nil {
		t.Fatal(err)
	}
	if approve {
		if err := stockcount.Send(ctx, fx.tx, fx.owner, fx.now, c.ID); err != nil {
			t.Fatal(err)
		}
		if err := stockcount.Approve(ctx, fx.tx, fx.owner, fx.now, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	return c.ID, at
}

func yStock(t *testing.T, fx *importFx) string {
	t.Helper()
	return scalar[string](t, fx.tx, `SELECT coalesce((SELECT trim_scale(s.qty)::text FROM product_stock s JOIN products p ON p.id = s.product_id WHERE p.code = 'SH-2X4-12'), '0')`)
}

// 3.2: đếm khớp tồn máy (duyệt không ghi sổ kho) vẫn là đã kiểm: đơn sau giờ kiểm trừ tồn.
func TestQT11_3_KiemKhopVanLaDaKiem(t *testing.T) {
	fx := newImportFx(t)
	_, at := countY(t, fx, yStock(t, fx), true)
	f := &legacy.File{Orders: []legacy.Order{{Row: 2, Code: "HD000211", At: at.Add(time.Hour), GoodsTotal: 120000, Due: 120000,
		Lines: []legacy.Line{ln("SH-2X4-12", "cây", "1", 120000, 120000)}}}}
	if r, err := legacy.Import(context.Background(), fx.tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if got := yStock(t, fx); got != "-1" {
		t.Errorf("tồn Y = %s, muốn -1 (đếm khớp 0 rồi bán 1)", got)
	}
}

// 3.2: đã đếm, chưa duyệt: đơn sau giờ đếm vẫn trừ; duyệt sau đó cộng (đếm − tồn máy lúc đếm) nên tồn = đếm − bán.
func TestQT11_3_DemChuaDuyet(t *testing.T) {
	fx := newImportFx(t)
	id, at := countY(t, fx, "10", false)
	f := &legacy.File{Orders: []legacy.Order{{Row: 2, Code: "HD000212", At: at.Add(time.Hour), GoodsTotal: 360000, Due: 360000,
		Lines: []legacy.Line{ln("SH-2X4-12", "cây", "3", 120000, 360000)}}}}
	if r, err := legacy.Import(context.Background(), fx.tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if err := stockcount.Send(context.Background(), fx.tx, fx.owner, fx.now, id); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Approve(context.Background(), fx.tx, fx.owner, fx.now, id); err != nil {
		t.Fatal(err)
	}
	if got := yStock(t, fx); got != "7" {
		t.Errorf("tồn Y sau duyệt = %s, muốn 7", got)
	}
}

// 3.4 (nửa sau), FR-1107: chủ hủy hóa đơn cũ trên hệ thống mới: cộng lại tồn; tiền đã trả lúc bán (thời KiotViet)
// không vào sổ quỹ nên không phải hoàn, sổ quỹ không đổi.
func TestQT11_3_4_HuyDonCuKhongHoanTienCu(t *testing.T) {
	fx := newImportFx(t)
	ctx := context.Background()
	_, at := countY(t, fx, "10", true)
	f := &legacy.File{Orders: []legacy.Order{{Row: 2, Code: "HD000221", At: at.Add(time.Hour), GoodsTotal: 240000, Due: 240000,
		Cash: 140000, Transfer: 100000, Lines: []legacy.Line{ln("SH-2X4-12", "cây", "2", 120000, 240000)}}}}
	if r, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	id := scalar[int64](t, fx.tx, `SELECT id FROM sale_orders WHERE code = 'HD000221'`)
	before := scalar[int64](t, fx.tx, `SELECT count(*) FROM cash_entries`)
	o, err := sales.Cancel(ctx, fx.tx, fx.owner, fx.now, id, sales.CancelInput{Reason: "KiotViet đã hủy"})
	if err != nil {
		t.Fatalf("hủy đơn cũ không chọn cách hoàn: %v", err)
	}
	if o.CancelRefund != 0 {
		t.Errorf("phải hoàn %d, muốn 0", o.CancelRefund)
	}
	if got := scalar[int64](t, fx.tx, `SELECT count(*) FROM cash_entries`); got != before {
		t.Errorf("sổ quỹ đổi: %d → %d dòng", before, got)
	}
	if got := yStock(t, fx); got != "10" {
		t.Errorf("tồn Y sau hủy = %s, muốn 10", got)
	}
	if got, err := sales.Get(ctx, fx.tx, id); err != nil || got.Refundable != 0 {
		t.Errorf("số phải hoàn khi hủy (màn hình): %v %v", got, err)
	}
}

// Trả hàng trên hệ thống mới của dòng hóa đơn cũ không trừ tồn (bán trước giờ kiểm): hàng về kho vẫn cộng tồn.
func TestQT11_3_TraHangDonCuCongTon(t *testing.T) {
	fx := newImportFx(t)
	ctx := context.Background()
	_, at := countY(t, fx, "10", true)
	f := &legacy.File{Orders: []legacy.Order{{Row: 2, Code: "HD000231", At: at.Add(-time.Hour), CustomerCode: "KH000010",
		GoodsTotal: 240000, Due: 240000, Cash: 240000, Lines: []legacy.Line{ln("SH-2X4-12", "cây", "2", 120000, 240000)}}}}
	if r, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if got := yStock(t, fx); got != "10" {
		t.Fatalf("đơn trước giờ kiểm không trừ: tồn %s", got)
	}
	id := scalar[int64](t, fx.tx, `SELECT id FROM sale_orders WHERE code = 'HD000231'`)
	line := scalar[int64](t, fx.tx, `SELECT id FROM sale_lines WHERE order_id = $1`, id)
	if _, err := sales.CreateReturn(ctx, fx.tx, fx.owner, fx.now, id, sales.ReturnInput{Reason: "khách trả",
		Lines: []sales.ReturnLineInput{{SaleLineID: line, Qty: units.MustDecimal("1")}}}); err != nil {
		t.Fatal(err)
	}
	if got := yStock(t, fx); got != "11" {
		t.Errorf("tồn Y sau khi khách trả 1 = %s, muốn 11", got)
	}
}

// 3.2 (review 01/01/2027): hàng chế biến (tôn sóng) không có tồn riêng, kiểm kho theo nguyên liệu (cuộn phẳng).
// Đơn cũ bán tôn sóng sau giờ kiểm cuộn thì trừ cuộn theo hệ số; trước giờ kiểm thì không.
func TestQT11_3_HangCheBienTruNguyenLieu(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	tx := fx.tx
	var sv, flat int64
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT r.product_id, r.material_id, now() FROM product_recipes r
		JOIN products p ON p.id = r.product_id WHERE p.code = 'TON-HS-SV-4D'`).Scan(&sv, &flat, &at); err != nil {
		t.Fatalf("mẫu thiếu TON-HS-SV-4D chế biến: %v", err)
	}
	c, err := stockcount.Start(ctx, tx, fx.owner, fx.now, stockcount.StartInput{ProductIDs: []int64{flat}})
	if err != nil {
		t.Fatal(err)
	}
	if c, err = stockcount.Get(ctx, tx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.SetLine(ctx, tx, fx.owner, c.ID, c.Lines[0].ID, stockcount.LineInput{Qty: units.MustDecimal("100"), Reason: stockcount.ReasonUnknown}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(ctx, tx, fx.owner, fx.now, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Approve(ctx, tx, fx.owner, fx.now, c.ID); err != nil {
		t.Fatal(err)
	}
	f := &legacy.File{Orders: []legacy.Order{
		{Row: 2, Code: "HD000221", At: at.Add(-time.Hour), GoodsTotal: 200000, Due: 200000,
			Lines: []legacy.Line{ln("TON-HS-SV-4D", "mét", "2", 100000, 200000)}},
		{Row: 3, Code: "HD000222", At: at.Add(time.Hour), GoodsTotal: 500000, Due: 500000,
			Lines: []legacy.Line{ln("TON-HS-SV-4D", "mét", "5", 100000, 500000)}},
	}}
	if r, err := legacy.Import(ctx, tx, fx.owner, fx.now, "hd.xlsx", f); err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	want := scalar[string](t, tx, `SELECT trim_scale(100 - 5 * material_qty)::text FROM product_recipes WHERE product_id = $1`, sv)
	if got := scalar[string](t, tx, `SELECT trim_scale(qty)::text FROM product_stock WHERE product_id = $1`, flat); got != want {
		t.Errorf("tồn cuộn phẳng = %s, muốn %s (chỉ đơn sau giờ kiểm cuộn trừ)", got, want)
	}
}
