package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T016, T017 (specs/003-khach-hang câu chuyện 2, 3): ô Khách, ô Thầu, khung Khách mới, khung xem trước trên
// màn hình bán hàng [KH-01].

// Đoạn JS đọc ô Khách, ô Thầu, khung xem trước.
const custJS = `
window.K = {
  q: function (k) { return document.querySelector('#work .doc:not([hidden]) [data-cpick=' + k + '] [data-cpick-q]'); },
  hits: function (k) { var b = document.querySelector('#work .doc:not([hidden]) [data-cpick=' + k + '] [data-cpick-hits]'); return b && !b.hidden ? [].map.call(b.querySelectorAll('.o'), function (o) { return (o.classList.contains('on') ? '>' : '') + o.textContent.replace(/\s+/g, ' ').trim(); }) : []; },
  card: function (k) { var c = document.querySelector('#work .doc:not([hidden]) [data-' + k + '-card]'); return c ? c.textContent.replace(/\s+/g, ' ').trim() : ''; },
  box: function () { return document.querySelector('#work .doc:not([hidden]) [data-cust-box]').textContent.replace(/\s+/g, ' ').trim(); },
  form: function () { return document.querySelector('[data-cust-form]'); },
  pv: function () { return document.querySelector('[data-preview]'); },
  pvText: function () { var p = K.pv(); return p ? p.textContent.replace(/\s+/g, ' ').trim() : ''; }
};`

// custFx: Chủ nhà A (đã mua một đơn có thầu Ba, còn nợ 20.000), thầu Ba, khách C "Chủ tiệm Lan" (cùng chữ đầu với A).
type custFx struct{ a, ba, c *customers.Customer }

func newCustFx(t *testing.T, b *browser) custFx {
	t.Helper()
	var fx custFx
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		mk := func(in customers.Input) *customers.Customer {
			c, err := customers.Create(ctx, b.s.DB, u, time.Now(), in)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		fx.a = mk(customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
		fx.ba = mk(customers.Input{Name: "Thầu Ba", Phone: "0900 000 003", IsContractor: true})
		fx.c = mk(customers.Input{Name: "Chủ tiệm Lan", Phone: "0900 000 033"})
		if _, err := sales.Create(ctx, b.s.DB, u, time.Now(), sales.OrderInput{CustomerID: fx.a.ID, ContractorID: fx.ba.ID,
			Lines: []sales.LineInput{{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")}}, Cash: 17000}); err != nil { // A còn nợ 20.000
			t.Fatal(err)
		}
	})
	return fx
}

func draftCust(t *testing.T, b *browser, id int64) (cust, thau string) {
	t.Helper()
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil {
			t.Fatal(err)
		}
		if d.Customer != nil {
			cust = d.Customer.Code
		}
		if d.Contractor != nil {
			thau = d.Contractor.Code
		}
	})
	return
}

// 2.1–2.3, 2.5, 2.7, 2.8, plan: F4 tới ô Khách; gõ → danh sách; ↑↓ Enter lấy; Esc đóng; ô Thầu tự điền theo đơn
// gần nhất; ✕ bỏ; tên tab theo khách; giữ khi đổi tab, tải lại trang.
func TestTrinhDuyet_Khach_ChonKhach(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	id := sellDraftWithLine(t, b)
	b.exec(custJS)
	key := fmt.Sprintf("draft:%d", id)

	b.run(chromedp.Focus(`#work .doc:not([hidden]) [data-find]`))
	b.key(kb.F4)
	b.waitJS("F4: con trỏ ở ô Khách", `document.activeElement === K.q('customer')`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, "chu"))
	b.waitJS("danh sách khách", `K.hits('customer').length === 3`)
	hits := evalJS[[]string](b, `K.hits('customer')`)
	if !strings.Contains(hits[0], fx.a.Code) || !strings.Contains(hits[0], "0900 000 019 · Ấp 1") || !strings.HasPrefix(hits[0], ">") ||
		hits[2] != `+ Khách mới "chu"` {
		t.Errorf("danh sách = %q; muốn A đầu (đang chọn), dòng cuối + Khách mới", hits)
	}
	// Esc đóng danh sách, chữ còn nguyên; gõ tiếp mở lại.
	b.key(kb.Escape)
	b.waitJS("Esc đóng danh sách", `K.hits('customer').length === 0 && K.q('customer').value === 'chu'`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, " "))
	b.waitJS("mở lại", `K.hits('customer').length === 3`)
	// ↓ sang C, ↑ về A, Enter lấy A.
	b.key(kb.ArrowDown)
	b.waitJS("↓", `K.hits('customer')[1].indexOf('>') === 0`)
	b.key(kb.ArrowUp)
	b.key(kb.Enter)
	b.waitJS("thẻ khách A", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	if got := evalJS[string](b, `K.card('cust')`); !strings.Contains(got, "Chủ nhà A") || !strings.Contains(got, "Còn nợ 20.000 (1 đơn)") {
		t.Errorf("thẻ khách = %q", got)
	}
	// 2.5: ô Thầu tự điền thầu Ba của đơn gần nhất, kèm dòng nhắc.
	if got := evalJS[string](b, `K.box()`); !strings.Contains(got, fx.ba.Code) || !strings.Contains(got, "Tự điền theo đơn gần nhất BH") {
		t.Errorf("ô Thầu = %q; muốn tự điền %s", got, fx.ba.Code)
	}
	if c, th := draftCust(t, b, id); c != fx.a.Code || th != fx.ba.Code {
		t.Errorf("nháp lưu khách %q thầu %q", c, th)
	}
	// Tên tab theo khách.
	b.waitJS("tên tab theo khách", `S.tabs().indexOf('`+key+`:Nháp:Chủ nhà A') >= 0`)
	// Giữ khi tải lại trang.
	b.sellOpen()
	b.exec(custJS)
	b.clickTab(key)
	b.waitJS("tải lại: vẫn khách A, tên tab", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0 && S.tabs().indexOf('`+key+`:Nháp:Chủ nhà A') >= 0`)

	// ✕ thầu: bỏ thầu, khách giữ. ✕ khách: về khách lẻ, tên tab "Nháp <số>".
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-thau-card] .x').click()`)
	b.waitJS("bỏ thầu", `!document.querySelector('#work .doc:not([hidden]) [data-thau-card]') && !!K.q('contractor')`)
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cust-card] .x').click()`)
	b.waitJS("bỏ khách", `!!K.q('customer') && S.tabs().indexOf('`+key+fmt.Sprintf(`:Nháp:Nháp %d`, id)+`') >= 0`)
	if c, th := draftCust(t, b, id); c != "" || th != "" {
		t.Errorf("sau ✕: khách %q thầu %q, muốn trống", c, th)
	}
	// Ô Thầu: chỉ người là thầu, chọn bằng chuột.
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=contractor] [data-cpick-q]`, "0900"))
	b.waitJS("danh sách thầu", `K.hits('contractor').length === 2`)
	if got := evalJS[[]string](b, `K.hits('contractor')`); !strings.Contains(got[0], fx.ba.Code) || got[1] != `+ Thầu mới "0900"` {
		t.Errorf("danh sách thầu = %q", got)
	}
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cpick=contractor] [data-cpick-id]').click()`)
	b.waitJS("thầu Ba", `K.card('thau').indexOf('`+fx.ba.Code+`') >= 0`)
}

// 2.4: "+ Khách mới" điền chữ đã gõ vào Tên, hoặc Điện thoại khi là số từ 6 chữ số; lưu xong thì chọn luôn.
// Ô Thầu: khung "Thầu mới" tick sẵn là thầu. 011: gõ số ra khách, số mới thì thêm, trùng số thì chọn khách đó.
func TestTrinhDuyet_Khach_KhachMoi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	id := sellDraftWithLine(t, b)
	b.exec(custJS)
	q := `#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`

	// 011 tiêu chí 1.1: gõ đủ số của A: A đứng đầu, không có dòng khách mới (số đã có chủ); Enter lấy A.
	b.run(chromedp.SendKeys(q, "0900 000 019"))
	b.waitJS("danh sách", `K.hits('customer').length === 1`)
	if got := evalJS[[]string](b, `K.hits('customer')`); !strings.Contains(got[0], fx.a.Code) {
		t.Errorf("gõ số A: %q", got)
	}
	b.key(kb.Enter)
	b.waitJS("chọn A bằng số", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cust-card] .x').click()`)
	b.waitJS("bỏ khách", `!!K.q('customer')`)
	// 1.2: số chưa ai có: "+ Thêm khách mới với số này", khung có sẵn số.
	b.run(chromedp.SendKeys(q, "0900 000 555"))
	b.waitJS("danh sách số mới", `K.hits('customer').length === 1 && K.hits('customer')[0].indexOf('+ Thêm khách mới với số này') >= 0`)
	b.key(kb.Enter)
	b.waitJS("khung Khách mới", `!!K.form() && document.activeElement === K.form().querySelector('[name=name]')`)
	if got := evalJS[string](b, `K.form().querySelector('[name=phone]').value + '|' + K.form().querySelector('[name=name]').value`); got != "0900 000 555|" {
		t.Errorf("khung Khách mới từ số: %q, muốn số vào Điện thoại, Tên trống", got)
	}
	// Enter với tên trống: báo, khung còn.
	b.key(kb.Enter)
	b.waitJS("báo nhập tên", `!!K.form() && K.form().textContent.indexOf('Nhập tên khách') >= 0`)
	b.run(chromedp.SendKeys(`[data-cust-form] [name=name]`, "Chủ nhà Mới"+kb.Enter))
	b.waitJS("khách mới được chọn", `!K.form() && K.card('cust').indexOf('Chủ nhà Mới') >= 0`)
	if c, _ := draftCust(t, b, id); c == "" || c == fx.a.Code {
		t.Errorf("nháp lưu khách %q, muốn khách mới", c)
	}
	// 1.4: khung Khách mới gõ số của A: báo của ai, nút "Chọn <mã A>" lấy A, không tạo khách.
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cust-card] .x').click()`)
	b.waitJS("bỏ khách", `!!K.q('customer')`)
	b.run(chromedp.SendKeys(q, "Chủ nhà Trùng"))
	b.waitJS("danh sách", `K.hits('customer').length >= 1`)
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-new]').click()`)
	b.waitJS("khung", `!!K.form()`)
	b.run(chromedp.SendKeys(`[data-cust-form] [name=phone]`, "0900.000.019"+kb.Enter))
	b.waitJS("báo trùng số", `!!K.form() && K.form().textContent.indexOf('Số này là của `+fx.a.Code+`') >= 0 && !!K.form().querySelector('[data-dup-pick]')`)
	b.exec(`K.form().querySelector('[data-dup-pick]').click()`)
	b.waitJS("chọn A thay vì tạo", `!K.form() && K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	b.locked(func() {
		var n int
		if err := b.s.DB.QueryRow(context.Background(), `SELECT count(*) FROM customers WHERE name = 'Chủ nhà Trùng'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("đã tạo khách trùng số: %d %v", n, err)
		}
	})
	// Esc đóng khung, không tạo.
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cust-card] .x').click()`)
	b.waitJS("bỏ khách", `!!K.q('customer')`)
	b.run(chromedp.SendKeys(q, "Chú Tư"))
	b.waitJS("danh sách", `K.hits('customer').length === 1`)
	b.key(kb.Enter) // chỉ có dòng "+ Khách mới"
	b.waitJS("khung có tên", `!!K.form() && K.form().querySelector('[name=name]').value === 'Chú Tư'`)
	b.key(kb.Escape)
	b.waitJS("Esc đóng khung", `!K.form()`)
	b.locked(func() {
		if got, _ := customers.Search(context.Background(), b.s.DB, customers.SearchQuery{Text: "chu tu"}); len(got) != 0 {
			t.Errorf("Esc mà vẫn tạo khách: %v", got)
		}
	})
	// Thầu mới: tick sẵn "là thầu".
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=contractor] [data-cpick-q]`, "Thầu Năm"))
	b.waitJS("danh sách thầu", `K.hits('contractor').length === 1`)
	b.key(kb.Enter)
	b.waitJS("khung Thầu mới", `!!K.form() && K.form().querySelector('h2').textContent === 'Thầu mới' && K.form().querySelector('[name=is_contractor]').checked`)
	b.run(chromedp.SendKeys(`[data-cust-form] [name=phone]`, "0900 000 556")) // 011: khách, thầu mới phải có số
	b.key(kb.Enter)
	b.waitJS("thầu mới được chọn", `!K.form() && K.card('thau').indexOf('Thầu Năm') >= 0`)
}

// Biên: gõ nhanh rồi Enter trước khi danh sách về thì lấy đúng kết quả của chữ đã gõ; chọn khách lúc mất mạng
// thì lưu khi có mạng lại.
func TestTrinhDuyet_Khach_GoNhanhMatMang(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b)
	id := sellDraftWithLine(t, b)
	b.exec(custJS)
	// Tìm chậm 600 ms: gõ "chu tiem" rồi Enter ngay; danh sách cũ ("chu": A đứng đầu) không được dùng.
	b.exec(`S.fetch = S.fetch || window.fetch; window.fetch = function (u, o) { var p = S.fetch.call(window, u, o); if (/\/customers\/search/.test(u)) return p.then(function (r) { return new Promise(function (ok) { setTimeout(function () { ok(r); }, 600); }); }); return p; }`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, "chu"))
	time.Sleep(150 * time.Millisecond)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, " tiem"+kb.Enter))
	b.waitJS("chọn khách C", `K.card('cust').indexOf('`+fx.c.Code+`') >= 0`)
	if c, _ := draftCust(t, b, id); c != fx.c.Code {
		t.Errorf("gõ nhanh Enter: nháp lưu %q, muốn %s", c, fx.c.Code)
	}
	b.exec(`window.fetch = S.fetch`)
	b.exec(`document.querySelector('#work .doc:not([hidden]) [data-cust-card] .x').click()`)
	b.waitJS("bỏ khách", `!!K.q('customer')`)

	// Mất mạng (POST hỏng), chọn A: báo chưa lưu; có mạng lại thì nháp có A.
	b.exec(`S.off = true; window.fetch = function (u, o) { return S.off && o && o.method === 'POST' ? Promise.reject(new TypeError('Failed to fetch')) : S.fetch.call(window, u, o); }`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, fx.a.Code))
	b.waitJS("danh sách", `K.hits('customer').length === 2`)
	b.key(kb.Enter)
	b.waitJS("báo chưa lưu", `document.querySelector('[data-steps] .save-err')`)
	b.exec(`S.off = false`)
	b.waitJS("lưu khi có mạng", `K.card('cust').indexOf('`+fx.a.Code+`') >= 0`)
	if c, _ := draftCust(t, b, id); c != fx.a.Code {
		t.Errorf("có mạng lại: nháp lưu %q, muốn %s", c, fx.a.Code)
	}
}

// 3.1–3.5, 3.8, SC-102: F9 mở khung (mã, số tiền, QR); Esc, bấm ra ngoài: đóng, ô giữ nguyên, con trỏ về ô tiền;
// mở lại cùng mã; Enter Hoàn thành; nháp đổi ở máy khác thì báo, vẽ lại.
func TestTrinhDuyet_BanHang_XemTruoc(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.locked(func() { setBank(t, b.s) })
	id := sellDraftWithLine(t, b)
	draftCustomer(t, b, id)
	b.exec(payJS + custJS)
	b.exec(`P.d().querySelector('[data-paytab=both]').click()`)
	b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, "20000")
	b.typeIn(`#work .doc:not([hidden]) input[name=transfer]`, "30000")
	b.key(kb.F9)
	b.waitJS("khung xem trước", `!!K.pv()`)
	got := evalJS[string](b, `K.pvText()`)
	code := ""
	if i := strings.Index(got, "BH"); i >= 0 && len(got) >= i+8 {
		code = got[i : i+8]
	}
	for _, want := range []string{"Khách nợ", "74.000", "20.000", "30.000", "Còn nợ", "24.000", "nội dung " + code} {
		if !strings.Contains(got, want) {
			t.Errorf("khung xem trước thiếu %q: %q", want, got)
		}
	}
	if !b.truthy(`!!K.pv().querySelector('svg') && K.pv().dataset.qrAmount === '30000'`) {
		t.Error("QR phải theo số chuyển khoản 30.000")
	}
	if orderCount(t, b) != 0 {
		t.Fatal("mở khung xem trước đã lưu hóa đơn")
	}
	// Esc: đóng, ô giữ nguyên, con trỏ về ô tiền.
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!K.pv() && document.activeElement.name === 'cash'`)
	if got := evalJS[string](b, `P.d().querySelector('input[name=cash]').value + '|' + P.d().querySelector('input[name=transfer]').value`); got != "20000|30000" {
		t.Errorf("sau Esc ô tiền = %q", got)
	}
	// Bấm ra ngoài khung: đóng. Mở lại: cùng mã.
	b.key(kb.F9)
	b.waitJS("mở lại", `!!K.pv()`)
	if !strings.Contains(evalJS[string](b, `K.pvText()`), code) {
		t.Errorf("mở lại khác mã %s: %q", code, evalJS[string](b, `K.pvText()`))
	}
	b.run(chromedp.MouseClickXY(5, 5))
	b.waitJS("bấm ngoài đóng", `!K.pv()`)

	// Nháp đổi ở máy khác lúc khung mở: Hoàn thành báo, vẽ lại theo số mới; Hoàn thành lần nữa thì lưu.
	b.key(kb.F9)
	b.waitJS("mở lần ba", `!!K.pv() && !!K.pv().querySelector('[data-complete]')`)
	b.locked(func() {
		if _, err := sales.AddDraftLine(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), id, sales.DraftLineAdd{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1")}); err != nil {
			t.Fatal(err)
		}
	})
	b.key(kb.Enter)
	b.waitJS("báo nháp vừa đổi, vẽ lại", `!!K.pv() && K.pvText().indexOf('Nháp vừa đổi, xem lại') >= 0 && K.pvText().indexOf('111.000') >= 0`)
	if orderCount(t, b) != 0 {
		t.Fatal("nháp đổi mà vẫn lưu theo số cũ")
	}
	t0 := time.Now()
	b.key(kb.Enter)
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0 && !K.pv()`)
	if d := time.Since(t0); d > 1500*time.Millisecond {
		t.Errorf("Hoàn thành mất %v", d)
	}
	var sid int64
	fmt.Sscan(strings.TrimPrefix(evalJS[string](b, `S.doc()`), "sale:"), &sid)
	b.locked(func() {
		o, err := sales.Get(context.Background(), b.s.DB, sid)
		if err != nil || o.Code != code || o.AmountDue != 111000 || o.PaidTransfer != 30000 || o.Debt != 61000 {
			t.Errorf("hóa đơn: %+v %v; muốn mã %s, cần trả 111.000, chuyển khoản 30.000, nợ 61.000", o, err, code)
		}
	})
}

// SC-102: bán tiền mặt bằng bàn phím F9, F9: hóa đơn về dưới 1,5 giây (0.2.0 một lần F9; thêm khung không quá 1 giây).
func TestTrinhDuyet_BanHang_XemTruocNhanh(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	sellDraftWithLine(t, b)
	b.exec(custJS)
	b.typeIn(`#work .doc:not([hidden]) input[name=cash]`, "74000")
	t0 := time.Now()
	b.key(kb.F9)
	b.complete()
	b.waitJS("thành hóa đơn", `S.doc().indexOf('sale:') === 0 && !K.pv()`)
	if d := time.Since(t0); d > 1500*time.Millisecond {
		t.Errorf("F9, F9 mất %v, muốn dưới 1,5 giây", d)
	}
}

// T022 (003 tiêu chí 4.2–4.5): trang Khách hàng: bấm dòng mở khung chi tiết; gõ số tiền thấy "Sẽ trừ", tick đơn
// đổi theo; Lập phiếu thu; Esc đóng; "+ Khách mới" lưu xong mở khung khách vừa tạo.
func TestTrinhDuyet_KhachHang_ThuNo(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b) // A còn nợ 20.000 (một đơn)
	var o2 *sales.Order
	b.locked(func() {
		price := int64(50000)
		var err error
		o2, err = sales.Create(context.Background(), b.s.DB, chuUser(t, b.s), time.Now().Add(time.Minute), sales.OrderInput{CustomerID: fx.a.ID,
			Lines: []sales.LineInput{{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1"), Price: &price}}})
		if err != nil {
			t.Fatal(err)
		}
	})
	b.open("/customers")
	sheet := `document.querySelector('[data-cust-sheet]')`
	b.exec(`document.querySelector('[data-detail="/customers/` + fmt.Sprint(fx.a.ID) + `"]').click()`)
	b.waitJS("khung chi tiết A", `!`+sheet+`.hidden && `+sheet+`.textContent.indexOf('`+fx.a.Code+`') >= 0`)
	b.run(chromedp.SendKeys(`[data-cust-sheet] [name=amount]`, "30000"))
	b.waitJS("Sẽ trừ", sheet+`.querySelector('[data-plan]').textContent.indexOf('Sẽ trừ: BH') === 0 && `+sheet+`.querySelector('[data-plan]').textContent.indexOf('· `+o2.Code+` 10.000') > 0`)
	b.exec(`document.querySelector('[data-cust-sheet] [name=order][value="` + fmt.Sprint(o2.ID) + `"]').click()`)
	b.waitJS("tick đơn 2: chỉ trừ đơn 2", sheet+`.querySelector('[data-plan]').textContent === 'Sẽ trừ: `+o2.Code+` 30.000'`)
	b.exec(`document.querySelector('[data-cust-sheet] [data-receipt-form] button[type=submit]').click()`)
	b.waitJS("đã lập phiếu", sheet+`.textContent.indexOf('Đã lập 1 phiếu thu') >= 0`)
	b.locked(func() {
		if o, _ := sales.Get(context.Background(), b.s.DB, o2.ID); o.Debt != 20000 {
			t.Errorf("đơn 2 còn nợ %d, muốn 20.000", o.Debt)
		}
	})
	b.key(kb.Escape)
	b.waitJS("Esc đóng", sheet+`.hidden`)

	b.exec(`document.querySelector('[data-cust-new]').click()`)
	b.waitJS("khung khách mới", `!!document.querySelector('[data-cust-sheet] [data-cust-form]') && document.activeElement.name === 'name'`)
	b.run(chromedp.SendKeys(`[data-cust-sheet] [name=phone]`, "0900 000 557")) // 011: khách mới phải có số
	b.run(chromedp.SendKeys(`[data-cust-sheet] [name=name]`, "Chủ nhà Mới"+kb.Enter))
	b.waitJS("mở khung khách vừa tạo, bảng có khách mới", sheet+`.querySelector('h2') && `+sheet+`.querySelector('h2').textContent.indexOf('Chủ nhà Mới') >= 0 && document.querySelector('#cust-rows').textContent.indexOf('Chủ nhà Mới') >= 0`)
}

// 4.7: người khác vừa thu nợ trong lúc khung mở: lưu báo "Nợ của khách vừa đổi", hiện lại Sẽ trừ, lưu lần nữa được.
func TestTrinhDuyet_KhachHang_ThuNoVuaDoi(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	fx := newCustFx(t, b) // A còn nợ 20.000 (một đơn)
	var debt sales.DebtOrder
	b.locked(func() {
		ds, err := sales.CustomerDebtOrders(context.Background(), b.s.DB, fx.a.ID)
		if err != nil || len(ds) != 1 {
			t.Fatalf("đơn nợ của A: %v %v", ds, err)
		}
		debt = ds[0]
	})
	b.open("/customers")
	sheet := `document.querySelector('[data-cust-sheet]')`
	b.exec(`document.querySelector('[data-detail="/customers/` + fmt.Sprint(fx.a.ID) + `"]').click()`)
	b.waitJS("khung chi tiết A", `!`+sheet+`.hidden && `+sheet+`.textContent.indexOf('`+fx.a.Code+`') >= 0`)
	b.run(chromedp.SendKeys(`[data-cust-sheet] [name=amount]`, "15000"))
	b.waitJS("Sẽ trừ 15.000", sheet+`.querySelector('[data-plan]').textContent === 'Sẽ trừ: `+debt.Code+` 15.000'`)
	b.locked(func() {
		if _, err := sales.AddReceipt(context.Background(), b.s.DB, chuUser(t, b.s), time.Now(), debt.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 10000}); err != nil {
			t.Fatal(err)
		}
	})
	b.exec(`document.querySelector('[data-cust-sheet] [data-receipt-form] button[type=submit]').click()`)
	b.waitJS("báo nợ vừa đổi, hiện lại Sẽ trừ", sheet+`.textContent.indexOf('Nợ của khách vừa đổi, xem lại') >= 0 && `+sheet+`.querySelector('[data-plan]').textContent.indexOf('lớn hơn số còn nợ 10.000') >= 0`)
	b.exec(`var a = document.querySelector('[data-cust-sheet] [name=amount]'); a.value = '10000'; a.dispatchEvent(new Event('input', {bubbles: true}))`)
	b.waitJS("Sẽ trừ 10.000", sheet+`.querySelector('[data-plan]').textContent === 'Sẽ trừ: `+debt.Code+` 10.000'`)
	b.exec(`document.querySelector('[data-cust-sheet] [data-receipt-form] button[type=submit]').click()`)
	b.waitJS("đã lập phiếu", sheet+`.textContent.indexOf('Đã lập 1 phiếu thu') >= 0`)
}

// Câu chuyện 9 (tiêu chí 9.1, 9.3): ô Ngày bán mặc định hôm nay; chọn hôm qua thì ô cam, ghi "Đơn ngày …",
// lưu vào nháp; F9 khung xem trước ghi cùng ngày; chọn lại hôm nay thì về thường.
func TestTrinhDuyet_BanHang_NgayBan(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	id := sellDraftWithLine(t, b)
	b.exec(payJS + custJS + `;window.SD = function () { return P.d().querySelector('[data-sale-date]'); };
		window.setDay = function (v) { var i = SD().querySelector('input[name=day]'); i.value = v; i.dispatchEvent(new Event('change', {bubbles: true})); };`)
	today := evalJS[string](b, `SD().querySelector('input[name=day]').max`)
	if got := evalJS[string](b, `SD().querySelector('input[name=day]').value`); got != today || b.truthy(`SD().classList.contains('back')`) {
		t.Fatalf("mặc định %q (hôm nay %q), cam %v", got, today, b.truthy(`SD().classList.contains('back')`))
	}
	tt, err := time.ParseInLocation(time.DateOnly, today, vnZone)
	if err != nil {
		t.Fatal(err)
	}
	yday := tt.AddDate(0, 0, -1)
	b.exec(`setDay('` + yday.Format(time.DateOnly) + `')`)
	b.waitJS("ô cam, ghi ngày", `SD().classList.contains('back') && SD().textContent.indexOf('Đơn ngày `+yday.Format("02/01")+`') >= 0`)
	var saved time.Time
	b.locked(func() {
		d, err := sales.GetDraft(context.Background(), b.s.DB, id)
		if err != nil {
			t.Fatal(err)
		}
		saved = d.SaleDate
	})
	if !saved.Equal(yday) {
		t.Errorf("nháp lưu ngày %v, muốn %v", saved, yday)
	}
	b.key(kb.F9)
	b.waitJS("khung xem trước", `!!K.pv()`)
	if got := evalJS[string](b, `K.pvText()`); !strings.Contains(got, "Đơn ngày "+yday.Format("02/01")) {
		t.Errorf("xem trước thiếu ngày bán: %q", got)
	}
	b.key(kb.Escape)
	b.waitJS("Esc đóng", `!K.pv()`)
	b.exec(`setDay('` + today + `')`)
	b.waitJS("về hôm nay", `!SD().classList.contains('back') && SD().textContent.indexOf('Đơn ngày') < 0`)
}

// Biên (CI 24/12/2026): Enter mở khung Khách mới mà phím chưa nhả (giữ Enter, hoặc ký tự Enter tới sau khi khung
// đã mở) thì không lưu khách; nhả phím rồi Enter mới lưu.
func TestTrinhDuyet_Khach_EnterMoKhungKhongLuu(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	newCustFx(t, b)
	sellDraftWithLine(t, b)
	b.exec(custJS)
	q := `#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`
	b.run(chromedp.SendKeys(q, "Chú Tư"))
	b.waitJS("danh sách", `K.hits('customer').length === 1`)
	ev := kb.Encode('\r') // nhấn xuống, ký tự, nhả ra
	if len(ev) != 3 {
		t.Fatalf("Enter mã hóa %d sự kiện, muốn 3", len(ev))
	}
	send := func(p *input.DispatchKeyEventParams) {
		b.run(chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
			_, err := cdp.Call(ctx, t, input.DispatchKeyEvent, *p)
			return err
		}))
	}
	send(ev[0])
	b.waitJS("khung có tên", `!!K.form() && K.form().querySelector('[name=name]').value === 'Chú Tư'`)
	send(ev[1]) // ký tự Enter tới khi khung đã mở
	send(ev[0]) // giữ phím: lặp
	send(ev[1])
	time.Sleep(700 * time.Millisecond)
	b.locked(func() {
		if got, _ := customers.Search(context.Background(), b.s.DB, customers.SearchQuery{Text: "chu tu"}); len(got) != 0 {
			t.Errorf("Enter chưa nhả mà đã lưu khách: %v", got)
		}
	})
	if !evalJS[bool](b, `!!K.form()`) {
		t.Fatal("khung Khách mới đóng mất")
	}
	send(ev[2])
	b.run(chromedp.SendKeys(`[data-cust-form] [name=phone]`, "0900 000 558")) // 011: khách mới phải có số
	b.run(chromedp.Focus(`[data-cust-form] [name=name]`))
	b.key(kb.Enter)
	b.waitJS("khách mới được chọn", `!K.form() && K.card('cust').indexOf('Chú Tư') >= 0`)
}

// 011 tiêu chí 1.6: chọn khách cũ không số: thẻ khách nhắc xin số; gõ số, Enter lưu, hết nhắc.
func TestTrinhDuyet_Khach_XinSo(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	var cid int64
	b.locked(func() {
		if err := b.s.DB.QueryRow(context.Background(), `INSERT INTO customers (code, name, phone, created_at, created_by)
			VALUES ('KH000048', 'Khách cũ', '', now(), (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id`).Scan(&cid); err != nil {
			t.Fatal(err)
		}
	})
	id := sellDraftWithLine(t, b)
	b.exec(custJS)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-cpick=customer] [data-cpick-q]`, "KH000048"))
	b.waitJS("danh sách", `K.hits('customer').length >= 1`)
	b.key(kb.Enter)
	b.waitJS("nhắc xin số", `K.card('cust').indexOf('Khách chưa có số – xin số') >= 0`)
	b.run(chromedp.SendKeys(`#work .doc:not([hidden]) [data-ask-phone] [name=phone]`, "0900 000 048"+kb.Enter))
	b.waitJS("đã lưu số", `K.card('cust').indexOf('0900 000 048') >= 0 && K.card('cust').indexOf('xin số') < 0`)
	b.locked(func() {
		c, err := customers.Get(context.Background(), b.s.DB, cid)
		if err != nil || c.Phone != "0900 000 048" {
			t.Errorf("số lưu: %+v %v", c, err)
		}
	})
	if c, _ := draftCust(t, b, id); c != "KH000048" {
		t.Errorf("nháp lưu khách %q", c)
	}
}
