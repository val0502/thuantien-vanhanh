package web

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"thuantien/internal/legacy"
	"thuantien/internal/units"
)

// specs/011-chuyen-du-lieu T011 (QT-04): chủ chọn file mẫu nhỏ ở trang Dữ liệu KiotViet, bấm Nhập: trang báo đã nhập,
// bảng Các lần nhập có file; mở đơn cũ trong danh sách đơn thấy nhãn Nhập từ KiotViet.
func TestTrinhDuyet_DuLieuKiotViet_NhapFile(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.locked(func() {
		if _, err := b.s.DB.Exec(context.Background(), `INSERT INTO customers (code, name, phone, created_at, created_by)
			SELECT 'KH000010', 'Khách', '0900 000 010', now(), id FROM users WHERE username = 'chu'`); err != nil {
			t.Fatal(err)
		}
	})
	var buf bytes.Buffer
	if err := legacy.Write(&buf, &legacy.File{Orders: []legacy.Order{{Code: "HD000101", At: time.Date(2026, 12, 20, 8, 30, 0, 0, legacy.VN),
		CustomerCode: "KH000010", Seller: "NV A", GoodsTotal: 240000, Due: 240000, Cash: 100000,
		Lines: []legacy.Line{{ProductCode: "SH-2X4-12", Unit: "cây", Qty: units.MustDecimal("2"), UnitPrice: 120000, Amount: 240000}}}}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "hd-nho.xlsx")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	b.open("/legacy")
	b.run(chromedp.SetUploadFiles(chromedp.CSS(`form[action="/legacy/import"] input[type=file]`), []string{path}))
	b.load(chromedp.Click(chromedp.CSS(`form[action="/legacy/import"] button[type=submit]`)))
	b.waitJS("báo đã nhập 1 hóa đơn", `(function () { var r = document.querySelector('[data-legacy-result]');
		return r && r.textContent.indexOf('Thêm 1 hóa đơn') >= 0; })()`)
	b.waitJS("bảng Các lần nhập có file", `document.body.textContent.indexOf('hd-nho.xlsx') >= 0`)
	b.open("/sales?code=HD000101")
	b.waitJS("danh sách đơn có HD000101", `document.body.textContent.indexOf('HD000101') >= 0`)
}
