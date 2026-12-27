package web

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/delivery"
)

// Ảnh chụp ô địa chỉ giao, khung chọn địa chỉ, mục Địa chỉ giao của khách, khung Sửa ở Chờ giao để so với bản vẽ 15
// (specs/008-so-dia-chi-giao T008). Chỉ chạy khi có biến SHOT_DIR; không kiểm gì, chỉ chụp.
func TestTrinhDuyet_SoDiaChi_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	long := "Công trình nhà kho mới xây phía sau chợ, tổ 7, ấp Bình Phú, xã B (gọi trước, hẻm xe tải không vào được)"
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		for i, r := range [][3]string{{"Tổ 5, ấp Vĩnh Lợi, xã B", "0900 000 789", "BH000901"}, {long, "0900 000 456", "BH000902"}} {
			if err := delivery.Remember(ctx, b.s.DB, u.ID, fx.a.ID, r[0], r[1], time.Date(2026, 12, 10+i*10, 8, 0, 0, 0, time.Local), r[2]); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := delivery.AddAddress(ctx, b.s.DB, u, fx.a.ID, "Nhà con gái, ấp Bình Hòa", "0900 000 321"); err != nil {
			t.Fatal(err)
		}
	})
	shot := func(name string) {
		time.Sleep(300 * time.Millisecond)
		buf, err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sellDraftWithLine(t, b)
	b.exec(custJS + shipJS + addrJS)
	b.key(kb.F4)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, fx.a.Code))
	b.waitJS("danh sách khách", `K.hits('customer').length > 0`)
	b.key(kb.Enter)
	b.waitJS("thẻ khách", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	b.key(kb.F10)
	b.key(kb.ArrowRight)
	b.waitJS("điền sẵn", `P.shown().length > 0`)
	shot("1-o-dia-chi.png")
	b.run(chromedp.Click(`#work .doc:not([hidden]) [data-addr-box]`))
	b.waitJS("khung chọn", `P.rows().length === 4`)
	shot("2-khung-chon.png")
	b.run(chromedp.SendKeys(`[data-addr-pick] [data-addr-q]`, "nhà ông bảy"))
	b.waitJS("không khớp", `P.rows().length === 0 && P.text().indexOf('Không có') >= 0`)
	b.key(kb.Enter)
	shot("3-them-moi.png")
	b.key(kb.Escape)
	b.key(kb.Escape)
	b.open(fmt.Sprintf("/customers?xem=%d", fx.a.ID))
	b.waitJS("khung khách", `!!document.querySelector('[data-cust-detail] [data-sec=addrs]')`)
	b.exec(`document.querySelector('[data-sec=addrs]').scrollIntoView()`)
	shot("4-khach-hang.png")
	b.exec(`document.querySelector('[data-sec=addrs] [data-addr-edit]').click()`)
	shot("5-khach-hang-sua.png")
	trip := delivSale(t, b, fx.a.ID, 37000)
	b.open("/deliveries")
	b.exec(delivJS)
	b.exec(fmt.Sprintf(`D.card(%d).querySelector('[data-edit]').click()`, trip))
	b.waitJS("khung Sửa", `!!document.querySelector('[data-edit-form] [data-addr-box]')`)
	shot("6-cho-giao-sua.png")
	b.exec(`document.querySelector('[data-edit-form] [data-addr-box]').click()`)
	b.waitJS("khung chọn ở Chờ giao", `!!document.querySelector('[data-addr-pick]:not([hidden]) [data-addr-res] .o')`)
	shot("7-cho-giao-khung-chon.png")
}
