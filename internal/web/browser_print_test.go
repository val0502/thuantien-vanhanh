package web

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	cdpage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Tiêu chí 5.3 (contracts/phieu-in.md "Kiểm"): đơn 28 dòng in ra PDF khổ A4 và A5 (Chromium, theo
// @page của trang): khổ đúng, đủ 28 mã hàng, đầu bảng lặp lại, các trường cuối phiếu có mặt.
func TestTrinhDuyet_In(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	ctx := context.Background()
	owner := chuUser(t, b.s)
	if err := settings.Set(ctx, b.s.DB, owner, settings.KeyBankHolder, "CUA HANG THUAN TIEN"); err != nil {
		t.Fatal(err)
	}
	// In 1 liên: test này kiểm khổ giấy, đủ mã hàng, không tràn lề (5.3). Nhiều liên, chân trang, khối cuối
	// kiểm ở browser_print_copies_test.go (anh Dũng đồng ý 21/12/2026).
	if err := settings.Set(ctx, b.s.DB, owner, settings.KeyPrintCopies, "1"); err != nil {
		t.Fatal(err)
	}
	rows, err := b.s.DB.Query(ctx, `SELECT id, code FROM products WHERE status = 'active' ORDER BY code LIMIT 28`)
	if err != nil {
		t.Fatal(err)
	}
	var lines []sales.LineInput
	var codes []string
	price := int64(85000)
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, sales.LineInput{ProductID: id, Qty: units.MustDecimal("3"), Price: &price, Note: "ghi chú dòng"})
		codes = append(codes, code)
	}
	rows.Close()
	if len(lines) != 28 {
		t.Fatalf("danh mục mẫu chỉ có %d hàng", len(lines))
	}
	o, err := sales.Create(ctx, b.s.DB, owner, time.Date(2026, 12, 18, 14, 5, 0, 0, vnZone), sales.OrderInput{
		Lines: lines, Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}, Note: "giao chiều", Cash: 1000000})
	if err != nil {
		t.Fatal(err)
	}

	// Trang tự mở hộp thoại in (static/print.js); trình duyệt chạy ngầm thì ghi lại thay vì in, để
	// PrintToPDF chạy được.
	if _, err := chromedp.Call(b.ctx, cdpage.AddScriptToEvaluateOnNewDocument, cdpage.AddScriptToEvaluateOnNewDocumentParams{
		Source: `window.print = function () { window.__printed = true; };`}); err != nil {
		t.Fatal(err)
	}

	for _, paper := range []struct {
		name  string
		w, h  float64 // điểm (1/72 inch)
		inner int64   // bề rộng trong lề 10mm, px CSS (96 px/inch)
	}{{settings.PaperA4, 595.3, 841.9, 718}, {settings.PaperA5, 419.5, 595.3, 484}} {
		t.Run(paper.name, func(t *testing.T) {
			if err := settings.Set(ctx, b.s.DB, owner, settings.KeyPaper, paper.name); err != nil {
				t.Fatal(err)
			}
			b.open(fmt.Sprintf("/sales/%d/print", o.ID))
			b.waitJS("trang tự mở hộp thoại in", `window.__printed === true`)
			buf, err := chromedp.Run(b.ctx, chromedp.PrintToPDF(chromedp.PDFPreferCSSPageSize()))
			if err != nil {
				t.Fatal(err)
			}
			doc := readPDF(t, buf)
			if len(doc.Pages) == 0 {
				t.Fatal("PDF không có trang")
			}
			for i, p := range doc.Pages {
				if math.Abs(p[0]-paper.w) > 2 || math.Abs(p[1]-paper.h) > 2 {
					t.Errorf("trang %d: %.1f×%.1f, muốn khổ %s %.1f×%.1f", i+1, p[0], p[1], paper.name, paper.w, paper.h)
				}
			}
			for _, c := range codes {
				if !strings.Contains(doc.Text, c) {
					t.Errorf("PDF thiếu mã hàng %s", c)
				}
			}
			// Đầu bảng lặp lại mỗi trang có dòng hàng (trang cuối có thể chỉ có phần tổng). Chữ đầu cột có
			// thể xuống dòng ở A5 nên đếm khi đã bỏ khoảng trắng.
			if n := strings.Count(strings.Join(strings.Fields(doc.Text), ""), "Thànhtiền"); n < len(doc.Pages)-1 || n < 1 {
				t.Errorf("%d trang mà đầu bảng chỉ có %d lần", len(doc.Pages), n)
			}
			for _, w := range []string{"HÓA ĐƠN BÁN HÀNG", o.Code, "Tổng tiền hàng", "Phí giao", "Khách cần trả",
				"Tiền mặt", "Còn nợ", "giao chiều", "CUA HANG THUAN TIEN", "Nội dung: " + o.Code} {
				if !strings.Contains(doc.Text, w) {
					t.Errorf("PDF thiếu %q", w)
				}
			}
			t.Logf("khổ %s: %d trang", paper.name, len(doc.Pages))

			// Không chữ nào tràn ra ngoài lề (contracts/phieu-in.md "Kiểm"): giả lập chế độ in với bề rộng
			// bằng phần giấy trong lề, không phần tử nào vượt qua mép phải.
			if _, err := chromedp.Call(b.ctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Media: "print"}); err != nil {
				t.Fatal(err)
			}
			b.run(chromedp.EmulateViewport(paper.inner, 900))
			over := evalJS[string](b, `(function () {
				var w = document.documentElement.clientWidth, bad = [];
				document.querySelectorAll('body *').forEach(function (e) {
					var r = e.getBoundingClientRect();
					if (r.width > 0 && (r.right > w + 0.5 || r.left < -0.5)) bad.push(e.tagName + ' ' + (e.textContent || '').trim().slice(0, 30));
				});
				return bad.slice(0, 5).join(' | ');
			})()`)
			if over != "" {
				t.Errorf("khổ %s: chữ tràn lề: %s", paper.name, over)
			}
			b.run(chromedp.EmulateViewport(1280, 900))
			if _, err := chromedp.Call(b.ctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
