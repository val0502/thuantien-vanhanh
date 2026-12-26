package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	cdpage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Tiêu chí 5.5, 5.7, 6.16 trên PDF thật (FR-053, FR-055; contracts/phieu-in.md "Kiểm"; tasks.md T075).
// Mỗi phiếu in được kiểm cùng một bộ luật (checkCopies). Bắt: liên 2 nối tiếp liên 1 trên cùng trang; số
// trang đếm chung cả hai liên; dòng hàng bị cắt (ghi chú sang trang sau); khối cuối bị tách; trang sau
// thiếu dòng tên cột; chữ bị cắt mất vì vượt chiều cao trang; trang trắng cuối liên; bảng thứ hai (hàng mới
// của phiếu đổi trả) không chia trang.

var liens2 = []string{"Liên 1: Lưu", "Liên 2: Giao khách"}

func flatText(s string) string { return strings.Join(strings.Fields(s), "") }

// printedPDF mở trang in, chờ chia trang xong, kiểm không trang nào bị cắt chữ, rồi in ra PDF.
func printedPDF(t *testing.T, b *browser, path string) pdfDoc {
	t.Helper()
	b.open(path)
	b.waitJS("trang tự mở hộp thoại in", `window.__printed === true`)
	clipped := evalJS[string](b, `(function () {
		var bad = [];
		document.querySelectorAll('.page').forEach(function (p, i) {
			if (p.classList.contains('tall')) bad.push('trang ' + (i + 1) + ' giãn quá khổ');
			else if (p.scrollHeight > p.clientHeight + 1) bad.push('trang ' + (i + 1) + ': ' + p.scrollHeight + '>' + p.clientHeight);
		});
		return bad.join('; ');
	})()`)
	if clipped != "" {
		t.Errorf("%s: chữ bị cắt vì vượt trang: %s", path, clipped)
	}
	buf, err := chromedp.Run(b.ctx, chromedp.PrintToPDF(chromedp.PDFPreferCSSPageSize()))
	if err != nil {
		t.Fatal(err)
	}
	doc := readPDF(t, buf)
	if doc.PageTexts == nil {
		t.Fatal("không đọc được chữ theo trang của PDF")
	}
	return doc
}

// checkCopies kiểm doc in đủ len(liens) liên giống nhau; trả số trang mỗi liên. codes[k] và notes[k] (nếu
// có) phải cùng trang trong mỗi liên; endWords cùng trang với chữ cuối anchor.
func checkCopies(t *testing.T, doc pdfDoc, liens []string, code string, codes, notes []string, anchor string, endWords []string) int {
	t.Helper()
	if len(doc.Pages)%len(liens) != 0 {
		t.Fatalf("%s: %d trang, không chia đều %d liên", code, len(doc.Pages), len(liens))
	}
	n := len(doc.Pages) / len(liens)
	for c, lien := range liens {
		pages := doc.PageTexts[c*n : (c+1)*n]
		for i, p := range pages {
			for o, other := range liens {
				if o != c && strings.Contains(p, other) {
					t.Errorf("%s %s trang %d lẫn %s", code, lien, i+1, other)
				}
			}
			if foot := flatText(fmt.Sprintf("%s · Trang %d/%d · %s", code, i+1, n, lien)); !strings.Contains(flatText(p), foot) {
				t.Errorf("%s %s trang %d: thiếu chân trang %q (hoặc trang trắng)", code, lien, i+1, foot)
			}
		}
		all := flatText(strings.Join(pages, ""))
		for k, cd := range codes {
			if !strings.Contains(all, flatText(cd)) {
				t.Errorf("%s %s thiếu mã %s", code, lien, cd)
				continue
			}
			// Trang của dòng: trang có ghi chú riêng của dòng (mã hàng có thể nằm trong mã khác, vd PKP-1 trong
			// PKP-10, nên không dò bằng mã). Mã phải cùng trang với ghi chú, không thì dòng bị cắt.
			on := 0
			if notes != nil {
				on = -1
				for i, p := range pages {
					if strings.Contains(p, notes[k]) {
						on = i
					}
				}
				if on < 0 {
					t.Errorf("%s %s thiếu ghi chú %s", code, lien, notes[k])
					continue
				}
				if !strings.Contains(flatText(pages[on]), flatText(cd)) {
					t.Errorf("%s %s: dòng %d bị cắt (mã %s không cùng trang với ghi chú)", code, lien, k+1, cd)
				}
			} else {
				for i, p := range pages {
					if strings.Contains(flatText(p), flatText(cd)) {
						on = i
						break
					}
				}
			}
			if !strings.Contains(flatText(pages[on]), "Thànhtiền") && !strings.Contains(flatText(pages[on]), "Tiềntrả") {
				t.Errorf("%s %s trang %d có dòng hàng mà thiếu dòng tên cột", code, lien, on+1)
			}
		}
		end := -1
		for i, p := range pages {
			if strings.Contains(p, anchor) {
				end = i
			}
		}
		if end < 0 {
			t.Errorf("%s %s thiếu %q", code, lien, anchor)
			continue
		}
		for _, w := range endWords {
			if !strings.Contains(pages[end], w) {
				t.Errorf("%s %s: khối cuối bị tách, %q không cùng trang với %q", code, lien, w, anchor)
			}
		}
		if got := strings.Count(strings.Join(pages, ""), signBuyer); got != 1 {
			t.Errorf("%s %s: ô ký người mua có %d lần, muốn 1", code, lien, got)
		}
	}
	return n
}

func TestTrinhDuyet_InHaiLienSangTrang(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	ctx := context.Background()
	owner := chuUser(t, b.s)
	setBank(t, b.s)
	if _, err := chromedp.Call(b.ctx, cdpage.AddScriptToEvaluateOnNewDocument, cdpage.AddScriptToEvaluateOnNewDocumentParams{
		Source: `window.print = function () { window.__printed = true; };`}); err != nil {
		t.Fatal(err)
	}
	type prod struct {
		id   int64
		code string
	}
	var prods []prod
	rows, err := b.s.DB.Query(ctx, `SELECT id, code FROM products WHERE status = 'active' ORDER BY code LIMIT 60`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p prod
		if err := rows.Scan(&p.id, &p.code); err != nil {
			t.Fatal(err)
		}
		prods = append(prods, p)
	}
	rows.Close()
	price := int64(85000)
	cash := int64(1000000) // khách trả lúc mua; test khối cuối dài đặt 0 để có nợ
	// order n dòng, ghi chú riêng từng dòng; long: ghi chú dòng đầu rất dài (dòng cao hơn cả trang A5).
	order := func(n int, long bool) (*sales.Order, []string, []string) {
		var lines []sales.LineInput
		var codes, notes []string
		for k := 0; k < n; k++ {
			note := fmt.Sprintf("gc-dong-%02d", k+1)
			if long {
				// Ghi chú dài nhất cho phép (250 ký tự, FR-011), chữ có dấu, kết thúc bằng dấu để dò mất chữ.
				note += strings.Repeat(" cắt 3,3m × 8 tấm", 20)
				note = string([]rune(note)[:250-len(" het-ghi-chu")]) + " het-ghi-chu"
			}
			lines = append(lines, sales.LineInput{ProductID: prods[k].id, Qty: units.MustDecimal("3"), Price: &price, Note: note})
			codes = append(codes, prods[k].code)
			notes = append(notes, fmt.Sprintf("gc-dong-%02d", k+1))
		}
		o, err := sales.Create(ctx, b.s.DB, owner, time.Date(2026, 12, 18, 14, 5, 0, 0, vnZone), sales.OrderInput{
			Lines: lines, Charges: []sales.ChargeInput{{Name: "Phụ xe", Amount: 50000}}, Cash: cash})
		if err != nil {
			t.Fatal(err)
		}
		return o, codes, notes
	}
	endSale := func(o *sales.Order) []string {
		w := []string{confirmSale, signBuyer, signSeller}
		if o.Debt > 0 {
			w = append(w, "Còn nợ", "Nội dung: "+o.Code)
		}
		return w
	}

	for _, paper := range []string{settings.PaperA4, settings.PaperA5} {
		if err := settings.Set(ctx, b.s.DB, owner, settings.KeyPaper, paper); err != nil {
			t.Fatal(err)
		}
		// Nhiều độ dài để khối cuối rơi vào đủ kiểu: vừa trang, sang trang mới, trang đầy.
		for _, n := range []int{1, 12, 18, 22, 28, 45} {
			t.Run(fmt.Sprintf("%s/%d_dong", paper, n), func(t *testing.T) {
				o, codes, notes := order(n, false)
				doc := printedPDF(t, b, fmt.Sprintf("/sales/%d/print", o.ID))
				per := checkCopies(t, doc, liens2, o.Code, codes, notes, "Khách cần trả", endSale(o))
				if n >= 28 && paper == settings.PaperA4 && per < 2 {
					t.Errorf("đơn %d dòng A4: %d trang mỗi liên, muốn ≥ 2", n, per)
				}
				if n == 1 && per != 1 {
					t.Errorf("đơn 1 dòng: %d trang mỗi liên, muốn 1", per)
				}
				t.Logf("%s, %d dòng: %d trang mỗi liên", paper, n, per)
			})
		}
		// Ghi chú dài nhất cho phép (250 ký tự) trên mọi dòng: dòng cao nhất có thể; vẫn chia trang đúng luật,
		// không trang nào giãn (FR-011 giới hạn ghi chú để dòng không dài quá trang, chốt 21/12/2026).
		t.Run(paper+"/ghi_chu_dai_nhat", func(t *testing.T) {
			o, codes, notes := order(8, true)
			doc := printedPDF(t, b, fmt.Sprintf("/sales/%d/print", o.ID))
			checkCopies(t, doc, liens2, o.Code, codes, notes, "Khách cần trả", endSale(o))
			if n, want := strings.Count(doc.Text, "het-ghi-chu"), 2*len(codes); n != want {
				t.Errorf("ghi chú 250 ký tự: phần cuối có %d lần, muốn %d (mỗi dòng mỗi liên)", n, want)
			}
		})
	}

	// Khối cuối dài hơn cả trang A5 (25 phiếu thu, mỗi phiếu một dòng trong phần tổng): khối được tách theo
	// phần, câu xác nhận và ô ký vẫn liền nhau, không trang nào giãn quá khổ. Bắt: khối cuối không bao giờ
	// tách (trang giãn, số trang sai, mất chân trang).
	t.Run("A5/khoi_cuoi_dai_hon_trang", func(t *testing.T) {
		if err := settings.Set(ctx, b.s.DB, owner, settings.KeyPaper, settings.PaperA5); err != nil {
			t.Fatal(err)
		}
		cash = 0
		o, codes, notes := order(2, false)
		cash = 1000000
		for k := 0; k < 25; k++ {
			if _, err := sales.AddReceipt(ctx, b.s.DB, owner, time.Now(), o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1000}); err != nil {
				t.Fatal(err)
			}
		}
		o, _ = sales.Get(ctx, b.s.DB, o.ID)
		doc := printedPDF(t, b, fmt.Sprintf("/sales/%d/print", o.ID))
		per := checkCopies(t, doc, liens2, o.Code, codes, notes, "Người mua hàng", []string{confirmSale, signSeller})
		if per < 2 {
			t.Errorf("khối cuối dài: %d trang mỗi liên, muốn ≥ 2", per)
		}
	})

	// Phiếu đổi trả: bảng hàng trả và bảng hàng mới dài (40 dòng) đều chia trang; khối cuối liền.
	if err := settings.Set(ctx, b.s.DB, owner, settings.KeyPaper, settings.PaperA4); err != nil {
		t.Fatal(err)
	}
	src, _, _ := order(12, false)
	var back []sales.ReturnLineInput
	var backCodes []string
	for k := 0; k < 12; k++ {
		back = append(back, sales.ReturnLineInput{SaleLineID: src.Lines[k].ID, Qty: units.MustDecimal("1")})
		backCodes = append(backCodes, prods[k].code)
	}
	var fresh []sales.LineInput
	var freshCodes []string
	for k := 12; k < 52; k++ {
		fresh = append(fresh, sales.LineInput{ProductID: prods[k].id, Qty: units.MustDecimal("1"), Price: &price})
		freshCodes = append(freshCodes, prods[k].code)
	}
	// Ngày cố định một ngày sau đơn (anh Dũng đồng ý 26/12/2026): giờ thật thì từ 26/12 quá 7 ngày, đòi lý do trả.
	r, err := sales.CreateReturn(ctx, b.s.DB, owner, time.Date(2026, 12, 19, 9, 0, 0, 0, vnZone), src.ID, sales.ReturnInput{Lines: back, NewLines: fresh,
		Cash: 1000000000}) // khách lẻ trả đủ phần trả thêm (đặc tả 003 câu chuyện 10; anh Dũng đồng ý sửa test 24/12/2026)
	if err != nil {
		t.Fatal(err)
	}
	doc := printedPDF(t, b, fmt.Sprintf("/returns/%d/print", r.ID))
	per := checkCopies(t, doc, liens2, r.Code, append(backCodes, freshCodes...), nil, "Còn nợ của đơn gốc",
		[]string{"Khách hàng xác nhận đã trả lại hàng như trên", signBuyer, signSeller})
	if per < 2 {
		t.Errorf("phiếu đổi trả 12 + 40 dòng: %d trang mỗi liên, muốn ≥ 2", per)
	}
}
