package web

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Trang Khách hàng, Thầu (specs/003-khach-hang câu chuyện 4, 5, 8; contracts/man-hinh.md của 003) [KH-01].

// custPageFx: A còn nợ 2 đơn (200.000 rồi 120.000) có thầu Ba dẫn; B chưa mua; thầu Ba tự nợ 1 đơn.
type custPageFx struct {
	a, b, ba *customers.Customer
	o1, o2   *sales.Order
}

func newCustPageFx(t *testing.T, s *Server, pid int64) custPageFx {
	t.Helper()
	var fx custPageFx
	fx.a = newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	fx.b = newCustomer(t, s, customers.Input{Name: "Chủ nhà B", Phone: "0915 000 034"})
	fx.ba = newCustomer(t, s, customers.Input{Name: "Thầu Ba", Phone: "0900 000 003", IsContractor: true})
	sell := func(cust, thau int64, at time.Time, price int64) *sales.Order {
		o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), at, sales.OrderInput{CustomerID: cust, ContractorID: thau,
			Lines: []sales.LineInput{{ProductID: pid, Qty: ratOf("1"), Price: &price}}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	d0 := time.Date(2026, 12, 20, 9, 0, 0, 0, vnZone)
	fx.o1 = sell(fx.a.ID, fx.ba.ID, d0, 200000)
	fx.o2 = sell(fx.a.ID, fx.ba.ID, d0.Add(time.Hour), 120000)
	sell(fx.ba.ID, 0, d0.Add(2*time.Hour), 50000)
	return fx
}

func TestKH4_Web_DanhSach(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	fx := newCustPageFx(t, s, pid)
	code, body := get(staff, "/customers", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /customers: %d", code)
	}
	for _, want := range []string{"Khách hàng", fx.a.Code, "Chủ nhà A", "0900 000 019", "Ấp 1", "320.000", fx.b.Code, fx.ba.Code,
		`name="no"`, `name="q"`, "+ Khách mới", fmt.Sprintf(`data-detail="/customers/%d"`, fx.a.ID)} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Khách hàng thiếu %q", want)
		}
	}
	// Mới mua gần nhất trước: Ba (tự mua lúc 11 giờ) rồi A, B chưa mua.
	if ia, ib, iba := strings.Index(body, fx.a.Code), strings.Index(body, fx.b.Code), strings.Index(body, fx.ba.Code); !(iba < ia && ia < ib) {
		t.Errorf("thứ tự: Ba %d, A %d, B %d; muốn Ba, A, B", iba, ia, ib)
	}
	// Lọc Còn nợ, tìm: htmx chỉ lấy phần bảng.
	_, body = get(staff, "/customers", url.Values{"no": {"1"}, "q": {"chu nha"}}, hxReq, "true")
	if !strings.Contains(body, fx.a.Code) || strings.Contains(body, fx.b.Code) || strings.Contains(body, fx.ba.Code) || strings.Contains(body, "<html") {
		t.Errorf("lọc còn nợ + chu nha: %s", body)
	}
	// Trang sai: về trang 1, không lỗi.
	if code, _ := get(staff, "/customers", url.Values{"page": {"abc"}}); code != http.StatusOK {
		t.Errorf("page=abc: %d", code)
	}
	// Thanh menu: Khách hàng, Thầu sau Đơn hàng.
	_, body = get(staff, "/customers", nil)
	if i, j, k := strings.Index(body, `href="/sales"`), strings.Index(body, `href="/customers"`), strings.Index(body, `href="/contractors"`); !(i >= 0 && i < j && j < k) {
		t.Errorf("menu: /sales %d, /customers %d, /contractors %d", i, j, k)
	}
}

func TestKH4_Web_ChiTietThuNo(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	fx := newCustPageFx(t, s, pid)
	path := fmt.Sprintf("/customers/%d", fx.a.ID)
	// Không htmx: về trang danh sách mở khung.
	rec := staff.do("GET", path, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != fmt.Sprintf("/customers?xem=%d", fx.a.ID) {
		t.Errorf("GET chi tiết không htmx: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if code, body := get(staff, fmt.Sprintf("/customers?xem=%d", fx.a.ID), nil); code != http.StatusOK || !strings.Contains(body, `data-open-detail="`+path+`"`) {
		t.Errorf("?xem=: %d", code)
	}
	_, body := get(staff, path, nil, hxReq, "true")
	for _, want := range []string{fx.a.Code, "Chủ nhà A", "0900 000 019", "Ấp 1", fx.o1.Code, fx.o2.Code, "200.000", "120.000", "320.000",
		fmt.Sprintf(`name="order" value="%d"`, fx.o1.ID), `action="` + path + `/receipts"`, "/sales?cust=" + fx.a.Code, "Sửa thông tin", "Nhật ký"} {
		if !strings.Contains(body, want) {
			t.Errorf("khung chi tiết thiếu %q", want)
		}
	}
	// Nhân viên không thấy nút Xóa; chủ thấy nút Xóa mờ (khách đã có đơn).
	if strings.Contains(body, "data-delete") {
		t.Error("nhân viên thấy nút Xóa")
	}
	if _, ob := get(owner, path, nil, hxReq, "true"); !strings.Contains(ob, `data-delete disabled`) {
		t.Error("chủ: khách có đơn phải có nút Xóa mờ")
	}
	if _, ob := get(owner, fmt.Sprintf("/customers/%d", fx.b.ID), nil, hxReq, "true"); !strings.Contains(ob, `data-delete>`) {
		t.Error("chủ: khách chưa có đơn phải có nút Xóa bấm được")
	}

	// 4.3: Sẽ trừ.
	rec = staff.do("POST", path+"/receipts/plan", url.Values{"amount": {"250.000"}}, hxReq, "true")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sẽ trừ: "+fx.o1.Code+" 200.000 · "+fx.o2.Code+" 50.000") {
		t.Errorf("Sẽ trừ: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", path+"/receipts/plan", url.Values{"amount": {"100.000"}, "order": {fmt.Sprint(fx.o2.ID)}}, hxReq, "true")
	if !strings.Contains(rec.Body.String(), "Sẽ trừ: "+fx.o2.Code+" 100.000") {
		t.Errorf("Sẽ trừ (tick): %s", rec.Body.String())
	}
	// 4.4: quá nợ: báo, không lưu; số trống: lời nhắc mặc định.
	rec = staff.do("POST", path+"/receipts/plan", url.Values{"amount": {"400.000"}}, hxReq, "true")
	if !strings.Contains(rec.Body.String(), "lớn hơn số còn nợ 320.000") {
		t.Errorf("Sẽ trừ quá nợ: %s", rec.Body.String())
	}
	if rec := staff.do("POST", path+"/receipts/plan", url.Values{"amount": {""}}, hxReq, "true"); !strings.Contains(rec.Body.String(), "Không tick đơn nào") {
		t.Errorf("số trống: %s", rec.Body.String())
	}
	rec = staff.do("POST", path+"/receipts", url.Values{"amount": {"400.000"}, "method": {"cash"}}, hxReq, "true")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "lớn hơn số còn nợ 320.000") {
		t.Errorf("thu quá nợ: %d", rec.Code)
	}
	// 4.5: lập 2 phiếu.
	rec = staff.do("POST", path+"/receipts", url.Values{"amount": {"250.000"}, "method": {"transfer"}}, hxReq, "true")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đã lập 2 phiếu thu") || !strings.Contains(rec.Body.String(), "70.000") {
		t.Errorf("thu nợ: %d %s", rec.Code, rec.Body.String())
	}
	if o, _ := sales.Get(context.Background(), s.DB, fx.o2.ID); o.Debt != 70000 || o.Receipts[0].Method != sales.MethodTransfer {
		t.Errorf("đơn 2 sau thu: nợ %d", o.Debt)
	}
	// Không có khách: 404.
	if code, _ := get(staff, "/customers/999999", nil, hxReq, "true"); code != http.StatusNotFound {
		t.Errorf("khách không có: %d", code)
	}
}

func TestKH8_Web_SuaXoa(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	fx := newCustPageFx(t, s, pid)
	path := fmt.Sprintf("/customers/%d", fx.b.ID)
	_, body := get(staff, path, url.Values{"sua": {"1"}}, hxReq, "true")
	if !strings.Contains(body, `action="`+path+`"`) || !strings.Contains(body, `name="name" value="Chủ nhà B"`) {
		t.Errorf("khung sửa: %s", body)
	}
	// Sửa sang số của khách khác: chặn (011 tiêu chí 1.4), trang khách không có nút "Chọn"; số khác thì lưu.
	rec := staff.do("POST", path, url.Values{"name": {"Chủ nhà Bê"}, "phone": {"0900000019"}}, hxReq, "true")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số này là của "+fx.a.Code) ||
		strings.Contains(rec.Body.String(), "data-dup-pick") {
		t.Errorf("sửa trùng số: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", path, url.Values{"name": {"Chủ nhà Bê"}, "phone": {"0900000029"}}, hxReq, "true")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Chủ nhà Bê") || !strings.Contains(rec.Body.String(), "Nhật ký") {
		t.Errorf("sửa: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Chủ nhà B") || !strings.Contains(rec.Body.String(), "thungan") {
		t.Errorf("nhật ký phải ghi tên cũ và người sửa: %s", rec.Body.String())
	}
	// Xóa: nhân viên 403; chủ, khách có đơn 422; chủ, khách chưa có đơn: xóa.
	if rec := staff.do("POST", path+"/delete", nil, hxReq, "true"); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên xóa: %d", rec.Code)
	}
	if rec := owner.do("POST", fmt.Sprintf("/customers/%d/delete", fx.a.ID), nil, hxReq, "true"); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Khách đã có đơn, không xóa được") {
		t.Errorf("xóa khách có đơn: %d", rec.Code)
	}
	rec = owner.do("POST", path+"/delete", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/customers" {
		t.Errorf("xóa: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if _, err := customers.Get(context.Background(), s.DB, fx.b.ID); err == nil {
		t.Error("xóa xong vẫn còn khách")
	}
}

func TestKH5_Web_Thau(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	fx := newCustPageFx(t, s, pid)
	code, body := get(staff, "/contractors", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /contractors: %d", code)
	}
	// Ba: 2 đơn đã dẫn, nợ của khách đã dẫn 320.000, tự nợ 50.000; A không phải thầu.
	for _, want := range []string{fx.ba.Code, "Thầu Ba", "0900 000 003", ">2<", "320.000", "50.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Thầu thiếu %q", want)
		}
	}
	if strings.Contains(body, fx.a.Code) {
		t.Error("trang Thầu có khách không phải thầu")
	}
	_, body = get(staff, fmt.Sprintf("/customers/%d", fx.ba.ID), nil, hxReq, "true")
	for _, want := range []string{"Đơn đã dẫn khách còn nợ", fx.o1.Code, fx.a.Code, "200.000", "120.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("chi tiết thầu thiếu %q", want)
		}
	}
	// Đơn hủy: không tính vào nợ của khách đã dẫn.
	if _, err := sales.Cancel(context.Background(), s.DB, chuUser(t, s), time.Now(), fx.o1.ID, sales.CancelInput{Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, "/contractors", nil)
	if !strings.Contains(body, "120.000") || strings.Contains(body, "320.000") {
		t.Errorf("sau khi hủy đơn: %s", body)
	}
}

// Link "Mở trang Đơn hàng lọc theo khách" phải ra cả đơn cũ hơn tháng này (review 003).
func TestKH4_Web_LinkDonCuaKhach(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà Cũ", Phone: "0915 000 035"})
	price := int64(90000)
	old, err := sales.Create(context.Background(), s.DB, chuUser(t, s), s.Now().AddDate(0, -3, 0),
		sales.OrderInput{CustomerID: a.ID, Lines: []sales.LineInput{{ProductID: pid, Qty: ratOf("1"), Price: &price}}})
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, fmt.Sprintf("/customers/%d", a.ID), nil, hxReq, "true")
	m := regexp.MustCompile(`href="(/sales\?cust=[^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("khung chi tiết không có link đơn hàng của khách")
	}
	link := html.UnescapeString(m[1])
	if code, page := get(staff, link, nil); code != http.StatusOK || !strings.Contains(page, old.Code) {
		t.Errorf("link %s: %d, không thấy đơn %s bán 3 tháng trước", link, code, old.Code)
	}
}

// 4.7: lưu kèm cách chia đã hiện; người khác vừa thu thì 409, hiện lại "Sẽ trừ…" theo số mới (quyết định 21).
func TestKH4_7_Web_CachChiaVuaDoi(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	fx := newCustPageFx(t, s, pid) // o1 nợ 200.000, o2 nợ 120.000
	path := fmt.Sprintf("/customers/%d", fx.a.ID)
	keyRe := regexp.MustCompile(`name="plan" value="([^"]*)"`)
	rec := staff.do("POST", path+"/receipts/plan", url.Values{"amount": {"150.000"}, "method": {"cash"}}, hxReq, "true")
	m := keyRe.FindStringSubmatch(rec.Body.String())
	if m == nil || m[1] != fmt.Sprintf("%d:150000", fx.o1.ID) {
		t.Fatalf("dòng Sẽ trừ thiếu cách chia: %s", rec.Body.String())
	}
	if _, err := sales.AddReceipt(context.Background(), s.DB, chuUser(t, s), s.Now(), fx.o1.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	rec = staff.do("POST", path+"/receipts", url.Values{"amount": {"150.000"}, "method": {"cash"}, "plan": {m[1]}}, hxReq, "true")
	body := rec.Body.String()
	fresh := keyRe.FindStringSubmatch(body)
	if rec.Code != http.StatusConflict || !strings.Contains(body, "Nợ của khách vừa đổi, xem lại") ||
		!strings.Contains(body, "Sẽ trừ: "+fx.o1.Code+" 100.000 · "+fx.o2.Code+" 50.000") || fresh == nil ||
		fresh[1] != fmt.Sprintf("%d:100000,%d:50000", fx.o1.ID, fx.o2.ID) || !strings.Contains(body, `value="150.000"`) {
		t.Fatalf("cách chia đổi: %d %s", rec.Code, body)
	}
	if o, _ := sales.Get(context.Background(), s.DB, fx.o2.ID); o.Debt != 120000 {
		t.Errorf("bị chặn mà vẫn trừ đơn 2: nợ %d", o.Debt)
	}
	rec = staff.do("POST", path+"/receipts", url.Values{"amount": {"150.000"}, "method": {"cash"}, "plan": {fresh[1]}}, hxReq, "true")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đã lập 2 phiếu thu") {
		t.Errorf("lưu lại theo cách chia mới: %d", rec.Code)
	}
}
