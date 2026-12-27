package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/bankacct"
	"thuantien/internal/sales"
	"thuantien/internal/units"
	"thuantien/internal/vietqr"
)

// acctOf đọc cột tài khoản của một chứng từ.
func acctOf(t *testing.T, s *Server, sql string, id int64) int64 {
	t.Helper()
	var v *int64
	if err := s.DB.QueryRow(context.Background(), sql, id).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if v == nil {
		return 0
	}
	return *v
}

var acctBlock = regexp.MustCompile(`(?s)<span class="acct-pick"[^>]*>.*?</span>`)

// specs/009-so-quy câu chuyện 1.6, 1.7 [TC-01]: ô trả tiền: chưa có tài khoản thì nhắc (chủ thấy liên kết Thiết lập);
// một tài khoản thì hiện tên, không ô chọn; từ hai thì ô "Vào tài khoản" chọn sẵn mặc định; tài khoản thôi dùng không có.
func TestTC9_Web_OChonTaiKhoan(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	_, id := draftWithLine(t, s, staff, pid)
	box := func(c *client) string {
		t.Helper()
		code, body := get(c, fmt.Sprintf("/sell/draft/%d", id), nil, hxSell...)
		pay := regexp.MustCompile(`(?s)<form class="s pay".*?</form>`).FindString(body)
		if code != http.StatusOK || pay == "" {
			t.Fatalf("nháp: %d", code)
		}
		return acctBlock.FindString(pay)
	}
	if b := box(staff); !strings.Contains(b, "Chưa có tài khoản ngân hàng") || strings.Contains(b, "/settings/banks") {
		t.Errorf("chưa có tài khoản, thu ngân:\n%s", b)
	}
	if b := box(owner); !strings.Contains(b, `href="/settings/banks"`) {
		t.Errorf("chưa có tài khoản, chủ phải thấy liên kết:\n%s", b)
	}
	a := addBank(t, s, "VCB", "000011112222", "")
	b1 := box(staff)
	if !strings.Contains(b1, "Vietcombank · 0000 1111 2222") || !strings.Contains(b1, fmt.Sprintf(`name="bank_account" value="%d"`, a.ID)) || strings.Contains(b1, "<select") {
		t.Errorf("một tài khoản: hiện tên, không ô chọn:\n%s", b1)
	}
	b := addBank(t, s, "VBA", "000033334444", "Agribank chợ")
	c := addBank(t, s, "ACB", "000055556666", "")
	if err := bankacct.Deactivate(context.Background(), s.DB, chuUser(t, s), c.ID); err != nil {
		t.Fatal(err)
	}
	b2 := box(staff)
	for _, want := range []string{`<select name="bank_account"`, "Vào tài khoản", fmt.Sprintf(`<option value="%d" selected>Vietcombank · 0000 1111 2222`, a.ID),
		fmt.Sprintf(`<option value="%d">Agribank chợ`, b.ID)} {
		if !strings.Contains(b2, want) {
			t.Errorf("hai tài khoản thiếu %q:\n%s", want, b2)
		}
	}
	if strings.Contains(b2, "5555") {
		t.Error("tài khoản thôi dùng không được có trong ô chọn")
	}
}

// 1.8, 1.9: thanh toán, phiếu thu, hủy đơn hoàn, đổi trả hoàn chuyển khoản ghi tài khoản gửi lên; tài khoản không có thì 422.
func TestTC9_Web_ThuVaoTaiKhoan(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	addBank(t, s, "VCB", "000011112222", "")
	b := addBank(t, s, "VBA", "000033334444", "")
	bid := fmt.Sprint(b.ID)

	path, _ := draftWithLine(t, s, staff, pid)
	if rec := staff.do("POST", path+"/pay", url.Values{"transfer": {"120.000"}, "bank_account": {"999999"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "không có hoặc đã thôi dùng") {
		t.Errorf("tài khoản không có: %d %s", rec.Code, rec.Body.String())
	}
	rec := staff.do("POST", path+"/pay", url.Values{"transfer": {"120.000"}, "bank_account": {bid}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("thanh toán: %d %s", rec.Code, rec.Body.String())
	}
	sold := *draftOf(t, s, path).OrderID
	if got := acctOf(t, s, `SELECT bank_account_id FROM sale_orders WHERE id = $1`, sold); got != b.ID {
		t.Errorf("đơn bán: tài khoản %d, muốn %d", got, b.ID)
	}

	o := debtOrder(t, s, time.Now(), 500000, 0)
	if rec := staff.do("POST", fmt.Sprintf("/sales/%d/receipts", o.ID), url.Values{"method": {"transfer"}, "amount": {"100.000"}, "bank_account": {bid}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("phiếu thu: %d %s", rec.Code, rec.Body.String())
	}
	got, _ := sales.Get(context.Background(), s.DB, o.ID)
	if a := acctOf(t, s, `SELECT bank_account_id FROM receipts WHERE id = $1`, got.Receipts[0].ID); a != b.ID {
		t.Errorf("phiếu thu: tài khoản %d", a)
	}
	if rec := owner.do("POST", fmt.Sprintf("/sales/%d/cancel", o.ID), url.Values{"reason": {"ghi nhầm"}, "refund_method": {"transfer"}, "bank_account": {bid}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("hủy: %d %s", rec.Code, rec.Body.String())
	}
	if a := acctOf(t, s, `SELECT cancel_refund_account_id FROM sale_orders WHERE id = $1`, o.ID); a != b.ID {
		t.Errorf("hủy đơn hoàn: tài khoản %d", a)
	}

	due := int64(300000)
	paid, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("2"), Price: &due}}, Transfer: 600000})
	if err != nil {
		t.Fatal(err)
	}
	rec = owner.do("POST", fmt.Sprintf("/sales/%d/returns", paid.ID), url.Values{"line": {fmt.Sprint(paid.Lines[0].ID)}, "qty": {"1"}, "refund_transfer": {"300.000"}, "bank_account": {bid}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("đổi trả: %d %s", rec.Code, rec.Body.String())
	}
	var rid int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM sale_returns WHERE order_id = $1`, paid.ID).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if a := acctOf(t, s, `SELECT bank_account_id FROM sale_returns WHERE id = $1`, rid); a != b.ID {
		t.Errorf("đổi trả hoàn chuyển khoản: tài khoản %d", a)
	}
}

// 1.8: phiếu chi trả nhà cung cấp, trả ngay, tiền xe lúc nhập ghi tài khoản gửi lên; trang có ô chọn.
func TestTC9_Web_ChiTuTaiKhoan(t *testing.T) {
	f := newSupFx(t)
	a := addBank(t, f.s, "VCB", "000011112222", "")
	b := addBank(t, f.s, "VBA", "000033334444", "")
	bid := fmt.Sprint(b.ID)
	if _, body := get(f.staff, supPath(f.sup), nil); !strings.Contains(body, `<select name="bank_account"`) {
		t.Error("trang nhà cung cấp thiếu ô chọn tài khoản")
	}
	if rec := f.staff.do("POST", supPath(f.sup)+"/payouts", url.Values{"amount": {"100.000"}, "purchase": {"0"}, "method": {"transfer"}, "bank_account": {bid}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("phiếu chi: %d %s", rec.Code, rec.Body.String())
	}
	var po int64
	if err := f.s.DB.QueryRow(context.Background(), `SELECT max(id) FROM payouts WHERE kind = 'supplier'`).Scan(&po); err != nil {
		t.Fatal(err)
	}
	if got := acctOf(t, f.s, `SELECT bank_account_id FROM payouts WHERE id = $1`, po); got != b.ID {
		t.Errorf("phiếu chi trả NCC: tài khoản %d", got)
	}

	if _, body := get(f.staff, "/purchases/new", nil); !strings.Contains(body, `<select name="pay_account"`) {
		t.Error("phiếu nhập thiếu ô chọn tài khoản trả ngay")
	}
	v := f.form("kg", "150", "", pnLine{id64(f.sh), "0", "200", "", "23.576.000"})
	v.Set("pay_now", "3.576.000")
	v.Set("pay_method", "transfer")
	v.Set("pay_account", bid)
	v.Set("freight_paid", "1")
	v.Set("freight_method", "transfer")
	v.Set("freight_account", fmt.Sprint(a.ID))
	if rec := f.staff.do("POST", "/purchases", v); rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu phiếu nhập: %d %s", rec.Code, rec.Body.String())
	}
	var pay, freight int64
	if err := f.s.DB.QueryRow(context.Background(), `SELECT
			(SELECT bank_account_id FROM payouts WHERE kind = 'supplier' ORDER BY id DESC LIMIT 1),
			(SELECT bank_account_id FROM payouts WHERE kind = 'freight' ORDER BY id DESC LIMIT 1)`).Scan(&pay, &freight); err != nil {
		t.Fatal(err)
	}
	if pay != b.ID || freight != a.ID {
		t.Errorf("trả ngay %d (muốn %d), tiền xe %d (muốn %d)", pay, b.ID, freight, a.ID)
	}
}

// 1.6, 1.10: QR ngay ở ô trả tiền theo tài khoản và số chuyển; xem trước F9 theo tài khoản đã chọn (giữ khi Hoàn thành);
// hóa đơn in theo tài khoản của đơn, đơn không chuyển khoản thì tài khoản mặc định.
func TestTC9_Web_QRTheoTaiKhoan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := addBank(t, s, "VCB", "000011112222", "")
	b := addBank(t, s, "VBA", "000033334444", "")
	path, id := draftWithLine(t, s, staff, pid)
	qr := func(q url.Values) string {
		t.Helper()
		code, body := get(staff, fmt.Sprintf("/drafts/%d/qr", id), q, hxSell...)
		if code != http.StatusOK {
			t.Fatalf("qr: %d %s", code, body)
		}
		return body
	}
	if body := qr(url.Values{"account": {fmt.Sprint(b.ID)}, "amount": {"50.000"}}); !strings.Contains(body,
		`data-payload="`+vietqr.Payload(b.Bank.BIN, "000033334444", 50000, "BH000001")+`"`) || !strings.Contains(body, "0000 3333 4444") {
		t.Errorf("QR tài khoản b, 50.000:\n%s", body)
	}
	if body := qr(url.Values{"amount": {"120.000"}}); !strings.Contains(body, `data-payload="`+vietqr.Payload(a.Bank.BIN, "000011112222", 120000, "BH000001")+`"`) {
		t.Errorf("QR không chọn tài khoản: phải là mặc định:\n%s", body)
	}
	if body := qr(url.Values{"amount": {""}}); strings.Contains(body, "<svg") {
		t.Errorf("chưa có số chuyển: không vẽ QR:\n%s", body)
	}
	if body := qr(url.Values{"account": {"999999"}, "amount": {"1.000"}}); strings.Contains(body, "<svg") || !strings.Contains(body, "không có hoặc đã thôi dùng") {
		t.Errorf("tài khoản không có:\n%s", body)
	}

	rec := staff.do("POST", path+"/preview", url.Values{"transfer": {"120.000"}, "bank_account": {fmt.Sprint(b.ID)}}, hxSell...)
	body := rec.Body.String()
	if !strings.Contains(body, `data-payload="`+vietqr.Payload(b.Bank.BIN, "000033334444", 120000, "BH000001")+`"`) ||
		!strings.Contains(body, fmt.Sprintf(`name="bank_account" value="%d"`, b.ID)) {
		t.Errorf("xem trước theo tài khoản b:\n%s", body)
	}

	due := int64(500000)
	mk := func(transfer int64, acct *int64) *sales.Order {
		o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Now(), sales.OrderInput{
			Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("1"), Price: &due}}, Transfer: transfer, BankAccountID: acct})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	ob := mk(100000, &b.ID)
	if _, body := get(staff, fmt.Sprintf("/sales/%d/print", ob.ID), nil); !strings.Contains(body, `data-payload="`+vietqr.Payload(b.Bank.BIN, "000033334444", 400000, ob.Code)+`"`) {
		t.Errorf("hóa đơn in: QR theo tài khoản của đơn (b)")
	}
	oc := mk(0, nil)
	if _, body := get(staff, fmt.Sprintf("/sales/%d/print", oc.ID), nil); !strings.Contains(body, `data-payload="`+vietqr.Payload(a.Bank.BIN, "000011112222", 500000, oc.Code)+`"`) {
		t.Errorf("hóa đơn in đơn tiền mặt còn nợ: QR theo tài khoản mặc định")
	}
}

// specs/009-so-quy, trường hợp biên "hủy đơn hoàn chuyển khoản" [TC-01]: khung hủy đơn (màn bán hàng, Danh sách đơn)
// chọn sẵn tài khoản đơn đã thu, không phải tài khoản mặc định.
func TestTC9_Web_HuyDonChonTaiKhoanDaThu(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	a := addBank(t, s, "VCB", "000011112222", "")
	b := addBank(t, s, "VBA", "000033334444", "Agribank chợ")
	path, _ := draftWithLine(t, s, staff, pid)
	if rec := staff.do("POST", path+"/pay", url.Values{"transfer": {"120.000"}, "bank_account": {fmt.Sprint(b.ID)}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thanh toán: %d %s", rec.Code, rec.Body.String())
	}
	sold := *draftOf(t, s, path).OrderID
	cancelForm := regexp.MustCompile(`(?s)<form[^>]*action="/sales/\d+/cancel".*?</form>`)
	for _, p := range []string{fmt.Sprintf("/sell/sale/%d", sold), fmt.Sprintf("/sales/%d", sold)} {
		_, body := get(owner, p, nil, hxReq, "true")
		f := cancelForm.FindString(body)
		if f == "" {
			t.Fatalf("%s: không có khung hủy", p)
		}
		if !strings.Contains(f, fmt.Sprintf(`<option value="%d" selected>`, b.ID)) || strings.Contains(f, fmt.Sprintf(`<option value="%d" selected>`, a.ID)) {
			t.Errorf("%s: khung hủy phải chọn sẵn tài khoản đơn đã thu (Agribank):\n%s", p, acctBlock.FindString(f))
		}
	}
}

// specs/009-so-quy T10 [TC-01]: tài khoản ở ngân hàng không tạo được QR: ô trả tiền báo "Ngân hàng này không tạo
// được mã QR" và hiện ngân hàng, số tài khoản, chủ để khách chuyển tay; không vẽ QR.
func TestTC9_Web_KhongTaoDuocQR(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	c := addBank(t, s, "CUBHCM", "000077778888", "")
	_, id := draftWithLine(t, s, staff, pid)
	code, body := get(staff, fmt.Sprintf("/drafts/%d/qr", id), url.Values{"account": {fmt.Sprint(c.ID)}, "amount": {"50.000"}}, hxSell...)
	if code != http.StatusOK || strings.Contains(body, "<svg") {
		t.Fatalf("qr: %d, không được vẽ QR:\n%s", code, body)
	}
	mustHave(t, "chuyển tay", body, "Ngân hàng này không tạo được mã QR", "0000 7777 8888", "CUA HANG THUAN TIEN", "50.000")
}

// Ô trả tiền hỏi QR chậm, tới sau khi nháp đã thanh toán (hoặc thành đơn đặt): không lỗi 500, không vẽ QR.
func TestTC9_Web_QRSauKhiThanhToan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	addBank(t, s, "VCB", "000011112222", "")
	path, id := draftWithLine(t, s, staff, pid)
	if rec := staff.do("POST", path+"/pay", url.Values{"transfer": {"120.000"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thanh toán: %d %s", rec.Code, rec.Body.String())
	}
	code, body := get(staff, fmt.Sprintf("/drafts/%d/qr", id), url.Values{"amount": {"50.000"}}, hxSell...)
	if code != http.StatusOK || strings.Contains(body, "<svg") {
		t.Errorf("QR sau khi thanh toán: %d\n%s", code, body)
	}
}
