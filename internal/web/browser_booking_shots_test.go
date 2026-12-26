package web

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"thuantien/internal/booking"
)

// Ảnh chụp trang Chờ giao để so với bản vẽ 12 (T022). Chỉ chạy khi có biến SHOT_DIR (thư mục ghi ảnh); không kiểm
// gì, chỉ chụp: bảng có thẻ ở Đơn đặt, khung chuyến ở Soạn hàng, một chuyến Đang giao; khung thẻ; khung chuyến.
func TestTrinhDuyet_DonDat_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	roadBooking(t, b, "3") // chuyến 1 đang giao (tạo xe, tài xế)
	a := browserBooking(t, b, "10", false, 0)
	c := browserBooking(t, b, "2", false, 300000)
	browserBooking(t, b, "5", true, 0) // hẹn lấy
	var runID int64
	b.locked(func() {
		ctx, u, now := context.Background(), chuUser(t, b.s), time.Now()
		pa, _ := booking.Parts(ctx, b.s.DB, a.ID)
		la := a.Lines[0].ID
		split, err := booking.Move(ctx, b.s.DB, u, now, pa[0].ID, pa[0].Version, booking.ColPrep, map[int64]*big.Rat{la: ratOf("4")})
		if err != nil {
			t.Fatal(err)
		}
		pc, _ := booking.Parts(ctx, b.s.DB, c.ID)
		pcm, err := booking.Move(ctx, b.s.DB, u, now, pc[0].ID, pc[0].Version, booking.ColPrep, nil)
		if err == nil {
			err = booking.Ready(ctx, b.s.DB, u, now, pcm.ID, pcm.Version)
		}
		if err != nil {
			t.Fatal(err)
		}
		split, _ = booking.GetPart(ctx, b.s.DB, split.ID)
		pcm, _ = booking.GetPart(ctx, b.s.DB, pcm.ID)
		r, err := booking.NewRun(ctx, b.s.DB, u, now, []booking.PartRef{{ID: split.ID, Version: split.Version}, {ID: pcm.ID, Version: pcm.Version}})
		if err != nil {
			t.Fatal(err)
		}
		runID = r.ID
	})
	shot := func(name string) {
		buf, err := chromedp.Run(b.ctx, chromedp.FullScreenshot(90))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b.open("/deliveries")
	b.exec(bboardJS)
	shot("1-bang.jpg")
	rest := partIn(t, b, a.ID, booking.ColOrder)
	b.run(chromedp.Click(fmt.Sprintf(`[data-part="%d"] .who`, rest.ID)))
	b.waitJS("khung thẻ", `!!P.sheet() && P.still()`)
	shot("2-khung-the.jpg")
	b.run(chromedp.Click(`[data-part-detail] [data-sheet-foot] [data-close]`))
	b.waitJS("đóng", `!P.sheet()`)
	b.run(chromedp.Click(fmt.Sprintf(`[data-run="%d"] .th`, runID)))
	b.waitJS("khung chuyến", `!!P.rsheet() && P.still()`)
	shot("3-khung-chuyen.jpg")
}
