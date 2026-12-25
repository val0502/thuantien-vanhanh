package web

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/sales"
)

// T006: Lưu đơn đặt trên màn bán hàng trong trình duyệt (specs/005-don-dat câu chuyện 1; phím cũ vẫn chạy, FR-320)
// [BH-06, HD-01].
func TestTrinhDuyet_DonDat_Luu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	draftCustomer(t, b, id)
	b.locked(func() {
		if err := sales.SetDraftShipping(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id,
			sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077"}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`document.querySelector('[data-tab]').click()`)
	b.waitJS("nút cuối là Lưu đơn đặt", `/^Lưu đơn đặt 74\.000/.test(document.querySelector('#work .doc:not([hidden]) [data-pay-btn]').textContent.trim())`)
	b.exec(sellJS + custJS)
	if got := evalJS[string](b, `S.steps()`); got != fmt.Sprintf("Nháp %d (đang lập) → Hóa đơn khi thanh toán · Đơn đặt khi có giao", id) {
		t.Errorf("thanh bước nháp: %q", got)
	}
	// F9 mở khung xem trước đơn đặt; Enter lưu (như Hoàn thành).
	b.key(kb.F9)
	b.waitJS("xem trước đơn đặt", `!!K.pv() && K.pvText().indexOf('Đơn đặt BH') === 0 && K.pv().querySelector('[data-complete]').textContent.indexOf('Lưu đơn đặt') === 0`)
	b.complete()
	b.waitJS("tab thành đơn đặt", `S.doc().indexOf('booking:') === 0 && S.tabs().indexOf(':Đơn đặt:BH') > 0`)
	var bid int64
	var code string
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `SELECT id, code FROM bookings`).Scan(&bid, &code); err != nil {
			t.Fatal(err)
		}
	})
	if got := evalJS[string](b, `S.doc()`); got != fmt.Sprintf("booking:%d", bid) {
		t.Errorf("tab: %q", got)
	}
	if got := evalJS[string](b, `S.steps()`); got != fmt.Sprintf("Nháp %d ✓ → Đơn đặt %s → hóa đơn khi giao", id, code) {
		t.Errorf("thanh bước đơn đặt: %q", got)
	}
	// Tải lại trang: tab đơn đặt vẫn mở đúng mảnh.
	b.sellOpen()
	b.waitJS("tải lại: tab đơn đặt", `S.doc() === 'booking:`+fmt.Sprint(bid)+`' && !!document.querySelector('#work .doc:not([hidden]) [data-print-booking]')`)
}
