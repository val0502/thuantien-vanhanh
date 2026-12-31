package web

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"thuantien/internal/bankacct"
	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// cashBrowserData: một tài khoản ngân hàng, một khách thầu còn nợ một đơn (trả trước 100.000).
func cashBrowserData(t *testing.T, b *browser) *customers.Customer {
	t.Helper()
	var c *customers.Customer
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		if _, err := bankacct.Add(ctx, b.s.DB, u, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"}); err != nil {
			t.Fatal(err)
		}
		var err error
		if c, err = customers.Create(ctx, b.s.DB, u, time.Now(), customers.Input{Name: "Thầu Chín", Phone: "0900 000 209", IsContractor: true}); err != nil {
			t.Fatal(err)
		}
		due := int64(900000)
		if _, err := sales.Create(ctx, b.s.DB, u, time.Now().Add(-72*time.Hour), sales.OrderInput{CustomerID: c.ID, Cash: 100000,
			Lines: []sales.LineInput{{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1"), Price: &due}}}); err != nil {
			t.Fatal(err)
		}
	})
	return c
}

// specs/009-so-quy câu chuyện 6.1, 6.3 [TC-01]: trang Công nợ có khách còn nợ 800.000, 3 ngày; bấm "Thu nợ" mở khung
// khách có ô lập phiếu thu.
func TestTrinhDuyet_SoQuy_CongNo(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	c := cashBrowserData(t, b)
	b.open("/debts")
	row := `document.querySelector('[data-debtor="` + id64(c.ID) + `"]')`
	b.waitJS("dòng khách nợ", row+` && `+row+`.textContent.indexOf('800.000') >= 0 && `+row+`.textContent.indexOf('3 ngày') >= 0`)
	b.exec(row + `.querySelector('a[href^="/customers?xem="]').click()`)
	b.waitJS("khung khách, ô thu nợ", `!!document.querySelector('[data-receipt-form]')`)
}

// Ảnh chụp sổ quỹ, phiếu, chốt quỹ, công nợ, thiết lập để so với bản vẽ 16 (specs/009-so-quy T015). Chỉ chạy khi có
// biến SHOT_DIR; không kiểm gì, chỉ chụp.
func TestTrinhDuyet_SoQuy_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	cashBrowserData(t, b)
	shot := func(name string) {
		buf, err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []struct{ path, name string }{
		{"/settings/banks", "1-tai-khoan-ngan-hang.png"},
		{"/settings/cash", "2-thiet-lap-so-quy.png"},
		{"/cash", "3-so-quy.png"},
		{"/cash/slips/new?kind=out", "4-phieu-chi.png"},
		{"/cash/slips/new?kind=in", "5-phieu-thu-khac.png"},
		{"/cash/transfers/new", "6-chuyen-quy.png"},
		{"/cash/close", "7-chot-quy.png"},
		{"/debts", "8-cong-no-khach.png"},
		{"/debts?tab=suppliers", "9-cong-no-ncc.png"},
	} {
		b.open(p.path)
		shot(p.name)
	}
	sellDraftWithLine(t, b)
	b.exec(`document.querySelector('#work [data-paytab=transfer]').click()`)
	b.waitJS("QR", `!document.querySelector('#work [data-pay-qr]').hidden`)
	shot("10-ban-hang-qr.png")
}
