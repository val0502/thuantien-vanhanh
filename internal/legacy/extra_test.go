package legacy_test

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"thuantien/internal/legacy"
	"thuantien/internal/reports"
	"thuantien/internal/units"
)

// T6, T8: phiếu chi cũ vào báo cáo chi phí (không vào sổ quỹ); trả hàng cũ làm lịch sử (không đổi tồn, quỹ);
// giá vốn đầu kỳ đặt khi món chưa có, không ghi đè; nhập lại bỏ qua mã đã có.
func TestQT11_T6_T8_PhieuChiTraHangGiaVon(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	tx := fx.tx
	cashBefore := scalar[int64](t, tx, `SELECT count(*) FROM cash_entries`)
	movesBefore := scalar[int64](t, tx, `SELECT count(*) FROM stock_moves`)
	shBefore := scalar[string](t, tx, `SELECT trim_scale(s.qty)::text FROM product_stock s JOIN products p ON p.id = s.product_id WHERE p.code = 'SH-2X4-12'`)
	f := &legacy.File{
		Orders: []legacy.Order{{Row: 2, Code: "HD000301", At: d("10/12/2026 08:00"), GoodsTotal: 200000, Due: 200000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "2", 100000, 200000)}}},
		Expenses: []legacy.Expense{
			{Row: 2, Code: "PC000001", At: d("01/12/2026 07:00"), Category: "Xăng/Dầu", Amount: 500000, Note: "xe tải"},
			{Row: 3, Code: "PC000002", At: d("02/12/2026 07:00"), Category: "Xăng/Dầu", Amount: 300000},
			{Row: 4, Code: "PC000003", At: d("03/12/2026 07:00"), Category: "Chi phí nhân công", Amount: 2000000},
		},
		Returns: []legacy.Return{{Row: 2, Code: "TH000001", At: d("30/09/2026 10:00"), CustomerCode: "KH000010", ProductCode: "SH-2X4-12",
			Unit: "cây", Qty: units.MustDecimal("2"), Amount: 340000}},
		Costs: []legacy.Cost{{Row: 2, ProductCode: "NANO9-394", Cost: 30000}, {Row: 3, ProductCode: "SH-2X4-12", Cost: 99999}},
	}
	r, err := legacy.Import(ctx, tx, fx.owner, fx.now, "hd.xlsx", f)
	if err != nil || len(r.Errors) > 0 {
		t.Fatalf("nhập: %v %v", err, r.Errors)
	}
	if r.Expenses != 3 || r.Returns != 1 || r.Costs != 1 || strings.Join(r.CostsKept, ",") != "SH-2X4-12" {
		t.Errorf("kết quả: %+v", r)
	}
	// T8: giá vốn đầu kỳ đặt cho món chưa có; món đã có (từ phiếu nhập) giữ nguyên.
	if got := scalar[string](t, tx, `SELECT p.code||'='||trim_scale(s.avg_cost) FROM product_stock s JOIN products p ON p.id = s.product_id
		WHERE p.code IN ('NANO9-394', 'SH-2X4-12') ORDER BY p.code LIMIT 1`); got != "NANO9-394=30000" {
		t.Errorf("giá vốn NANO9-394: %q", got)
	}
	if got := scalar[string](t, tx, `SELECT trim_scale(s.avg_cost)::text FROM product_stock s JOIN products p ON p.id = s.product_id WHERE p.code = 'SH-2X4-12'`); got != "50000" {
		t.Errorf("giá vốn SH-2X4-12 bị ghi đè: %s", got)
	}
	// T12: dòng hóa đơn cũ cùng file lấy giá vốn đầu kỳ vừa đặt.
	if got := scalar[int64](t, tx, `SELECT l.cost FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id WHERE o.code = 'HD000301'`); got != 60000 {
		t.Errorf("giá vốn dòng: %d, muốn 60.000", got)
	}
	// Không vào sổ quỹ; trả hàng cũ không đổi tồn.
	if got := scalar[int64](t, tx, `SELECT count(*) FROM cash_entries`); got != cashBefore {
		t.Errorf("sổ quỹ đổi: %d → %d dòng", cashBefore, got)
	}
	if got := scalar[int64](t, tx, `SELECT count(*) FROM stock_moves`); got != movesBefore {
		t.Errorf("sổ kho đổi: %d → %d dòng", movesBefore, got)
	}
	if got := scalar[string](t, tx, `SELECT trim_scale(s.qty)::text FROM product_stock s JOIN products p ON p.id = s.product_id WHERE p.code = 'SH-2X4-12'`); got != shBefore {
		t.Errorf("tồn SH-2X4-12 đổi do trả hàng cũ: %s → %s", shBefore, got)
	}
	if got := scalar[string](t, tx, `SELECT c.code||' '||r.product_code||' '||r.unit_name||' '||trim_scale(r.qty)||' '||r.amount FROM legacy_returns r
		JOIN customers c ON c.id = r.customer_id WHERE r.code = 'TH000001'`); got != "KH000010 SH-2X4-12 cây 2 340000" {
		t.Errorf("trả hàng cũ: %q", got)
	}
	// Báo cáo chi phí tháng 12: dòng loại KiotViet.
	flt, _ := reports.ParseFilter(url.Values{"from": {"2026-12-01"}, "to": {"2026-12-31"}}, fx.now)
	rep, err := reports.Expenses(ctx, tx, flt)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, x := range rep.Rows {
		rows = append(rows, x.Name+"="+itoa(x.Amount)+"/"+itoa(int64(x.Count)))
	}
	if got := strings.Join(rows, " "); !strings.Contains(got, "Chi phí nhân công (KiotViet)=2000000/1") || !strings.Contains(got, "Xăng/Dầu (KiotViet)=800000/2") {
		t.Errorf("báo cáo chi phí: %q", got)
	}
	if rep.Total < 2800000 {
		t.Errorf("tổng chi phí %d chưa cộng phiếu chi cũ", rep.Total)
	}
	// Nhập lại: bỏ qua mã đã có; giá vốn NANO9-394 nay đã có thì giữ.
	r, err = legacy.Import(ctx, tx, fx.owner, fx.now, "hd2.xlsx", f)
	if err != nil || r.Expenses != 0 || r.Returns != 0 || r.Costs != 0 || len(r.CostsKept) != 2 {
		t.Errorf("nhập lại: %+v %v", r, err)
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
