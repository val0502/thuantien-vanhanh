package legacy_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/legacy"
	"thuantien/internal/reports"
	"thuantien/internal/sales"
)

// 2.1, 2.4, 2.8: hóa đơn cũ xem được như hóa đơn (nhãn nguồn, người bán chữ, bảng giá chữ, sửa từ / đã sửa thành),
// có trong danh sách đơn, tìm theo mã KiotViet, danh sách còn nợ.
func TestQT11_2_XemHoaDonCu(t *testing.T) {
	ctx := context.Background()
	fx := newImportFx(t)
	if _, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hd.xlsx", storyFile()); err != nil {
		t.Fatal(err)
	}
	id := func(code string) int64 {
		return scalar[int64](t, fx.tx, `SELECT id FROM sale_orders WHERE code = $1`, code)
	}
	o, err := sales.Get(ctx, fx.tx, id("HD000101"))
	if err != nil {
		t.Fatal(err)
	}
	if o.Source != sales.SourceKiotViet || o.Seller != "NV A" || o.SellerID != 0 || o.PriceListName != "Bảng giá chung" ||
		len(o.Lines) != 2 || o.Debt != 160000 || len(o.Charges) != 1 {
		t.Errorf("đơn cũ: nguồn %q, bán %q (%d), bảng giá %q, %d dòng, nợ %d, %d thu khác", o.Source, o.Seller, o.SellerID,
			o.PriceListName, len(o.Lines), o.Debt, len(o.Charges))
	}
	g, err := sales.Get(ctx, fx.tx, id("HD000103"))
	if err != nil || g.EditedToCode != "HD000103.01" || g.EditedFromCode != "" {
		t.Errorf("bản gốc: đã sửa thành %q, sửa từ %q (%v)", g.EditedToCode, g.EditedFromCode, err)
	}
	e, err := sales.Get(ctx, fx.tx, id("HD000103.01"))
	if err != nil || e.EditedFromCode != "HD000103" || e.EditedFromID != id("HD000103") {
		t.Errorf("đơn sửa: sửa từ %q %d (%v)", e.EditedFromCode, e.EditedFromID, err)
	}
	// Đơn app vẫn là nguồn app.
	// Danh sách đơn, tìm theo mã KiotViet.
	l, err := sales.List(ctx, fx.tx, sales.ListQuery{Code: "HD0001"})
	if err != nil || l.Total != 6 { // HD000101…HD000105, HD000103.01
		t.Errorf("danh sách đơn theo mã: %d (%v), muốn 6", l.Total, err)
	}
	for _, code := range []string{"HD000101", "hd101", "HD000049.01", "HDO1790755284619"} {
		dl, err := sales.SearchDocs(ctx, fx.tx, sales.DocQuery{Kind: sales.KindSale, Code: code}, fx.now)
		if err != nil || len(dl.Rows) != 1 {
			t.Errorf("trang Đơn hàng tìm %q: %d dòng (%v), muốn 1", code, len(dl.Rows), err)
		}
	}
	dl, err := sales.SearchDocs(ctx, fx.tx, sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeRange, Status: []string{sales.StatusCompleted},
		From: d("20/12/2026 00:00"), To: d("24/12/2026 00:00")}, fx.now)
	if err != nil || dl.Count != 6 {
		t.Errorf("trang Đơn hàng theo ngày: %d (%v), muốn 6 hoàn thành", dl.Count, err)
	}
	for _, r := range dl.Rows {
		if r.Code == "HD000101" && r.Seller != "NV A" {
			t.Errorf("người bán ở danh sách: %q", r.Seller)
		}
	}
	// Báo cáo theo người bán: hóa đơn cũ gộp một dòng.
	flt, _ := reports.ParseFilter(url.Values{"from": {"2026-12-01"}, "to": {"2026-12-31"}}, fx.now)
	by, err := reports.By(ctx, fx.tx, flt, reports.ByQuery{Dim: reports.DimSeller, Measure: reports.MRevenue})
	if err != nil {
		t.Fatalf("báo cáo theo người bán: %v", err)
	}
	if len(by.Rows) != 1 || by.Rows[0].Label != "Hóa đơn cũ KiotViet" {
		t.Errorf("báo cáo theo người bán: %+v", by.Rows)
	}
	debts, err := sales.Debts(ctx, fx.tx, sales.DebtFilter{From: time.Date(2026, 12, 1, 0, 0, 0, 0, legacy.VN)})
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, r := range debts.Rows {
		codes = append(codes, r.Code)
	}
	if len(codes) != 3 { // HD000101, HD000103.01, HD000105 (khách lẻ)
		t.Errorf("đơn còn nợ: %v", codes)
	}
}

// Mã HDO thật của KiotViet (bán khi mất mạng): HDO + 13 số + "_" + 10 số, có thể kèm .NN (file 30/12).
func TestQT11_MaHDOThat(t *testing.T) {
	fx := newImportFx(t)
	ctx := context.Background()
	const code, edit = "HDO1766540000123_1766540000", "HDO1766540000123_1766540000.01"
	f := &legacy.File{Orders: []legacy.Order{
		{Row: 2, Code: code, At: d("22/12/2026 10:00"), Cancelled: true, GoodsTotal: 90000, Due: 90000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "1", 90000, 90000)}},
		{Row: 3, Code: edit, At: d("22/12/2026 10:05"), EditedFrom: code, GoodsTotal: 90000, Due: 90000, Cash: 90000,
			Lines: []legacy.Line{ln("NANO9-394", "mét", "1", 90000, 90000)}},
	}}
	res, err := legacy.Import(ctx, fx.tx, fx.owner, fx.now, "hdo.xlsx", f)
	if err != nil || len(res.Errors) > 0 || res.Added != 2 {
		t.Fatalf("nhập mã HDO thật: %+v %v", res, err)
	}
	for _, q := range []string{code, edit, strings.ToLower(edit)} {
		dl, err := sales.SearchDocs(ctx, fx.tx, sales.DocQuery{Kind: sales.KindSale, Code: q}, fx.now)
		if err != nil || len(dl.Rows) != 1 {
			t.Errorf("tìm %q: %v (%v), muốn 1 dòng", q, dl, err)
		}
	}
}
