package web

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"

	"thuantien/internal/catalog"
	"thuantien/internal/purchasing"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// Ảnh chụp các trang nhập hàng, NCC, kiểm kho để so với bản vẽ 13 (specs/006-nhap-hang T018). Chỉ chạy khi có biến
// SHOT_DIR (thư mục ghi ảnh); không kiểm gì, chỉ chụp.
func TestTrinhDuyet_NhapHang_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	sup := b.pnSupplier("Thép Miền Tây")
	var pn *purchasing.Purchase
	var count *stockcount.Count
	b.locked(func() {
		ctx, u, now := context.Background(), chuUser(t, b.s), b.s.Now()
		sh, err := catalog.GetProductByCode(ctx, b.s.DB, "SH-2X4-12")
		if err != nil {
			t.Fatal(err)
		}
		gach, err := catalog.GetProductByCode(ctx, b.s.DB, "GACH-1580-POR")
		if err != nil {
			t.Fatal(err)
		}
		if pn, err = purchasing.CreatePurchase(ctx, b.s.DB, u, now, purchasing.Input{SupplierID: sup.ID, ReceivedOn: now, SupplierInvoice: "HD 0012",
			FreightMode: purchasing.FreightKg, FreightPerKg: 150, PayNow: 5000000, PayMethod: purchasing.MethodTransfer,
			Lines: []purchasing.LineInput{{ProductID: sh.ID, Qty: units.MustDecimal("200"), Kg: units.MustDecimal("1180"), Amount: 23576000},
				{ProductID: gach.ID, Qty: units.MustDecimal("40"), Kg: units.MustDecimal("900"), Amount: 6400000}}}); err != nil {
			t.Fatal(err)
		}
		if count, err = stockcount.Start(ctx, b.s.DB, u, now, stockcount.StartInput{CategoryID: sh.CategoryID}); err != nil {
			t.Fatal(err)
		}
		for _, l := range count.Lines {
			if l.Code == "SH-2X4-12" {
				if err := stockcount.SetLine(ctx, b.s.DB, u, count.ID, l.ID, stockcount.LineInput{Qty: units.MustDecimal("195"), Reason: stockcount.ReasonCutLoss}); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	shot := func(name string) {
		buf, err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot()) // khung màn hình (trang kiểm kho dài: chỉ phần đầu)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []struct{ path, name string }{
		{"/purchases/new", "1-phieu-nhap-moi.png"},
		{"/purchases", "2-danh-sach-phieu-nhap.png"},
		{fmt.Sprintf("/purchases/%d", pn.ID), "3-xem-phieu-nhap.png"},
		{fmt.Sprintf("/suppliers/%d", sup.ID), "4-nha-cung-cap.png"},
		{"/counts", "5-kiem-kho.png"},
		{fmt.Sprintf("/counts/%d", count.ID), "6-phieu-kiem.png"},
	} {
		b.open(p.path)
		shot(p.name)
	}
}
