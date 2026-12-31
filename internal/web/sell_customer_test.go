package web

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

func ratOf(s string) *big.Rat { return units.MustDecimal(s) }

// otherStaff: nhân viên thứ hai (không phải người lập nháp, không phải chủ), đã đăng nhập.
func otherStaff(t *testing.T, s *Server) *client {
	t.Helper()
	if _, err := auth.CreateUser(context.Background(), s.DB, "nv_khac", "mat-khau-nv-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, srv: s}
	c.login("nv_khac", "mat-khau-nv-2")
	return c
}

// Câu chuyện 2, 3 của specs/003-khach-hang trên web: ô Khách, ô Thầu, khung Khách mới, khung xem trước
// (contracts/man-hinh.md của 003). SH-2X4-12 giá lẻ 120.000 (draftWithPrice).

// seqPhone: số giả khác nhau cho các khách tạo nhiều lần trong một test (011: một số một khách).
var phoneSeq int

func seqPhone() string {
	phoneSeq++
	return fmt.Sprintf("0921 %03d %03d", phoneSeq/1000, phoneSeq%1000)
}

func newCustomer(t *testing.T, s *Server, in customers.Input) *customers.Customer {
	t.Helper()
	c, err := customers.Create(context.Background(), s.DB, chuUser(t, s), time.Now(), in)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// draftWithLine: nháp của staff có 1 cây SH-2X4-12 (120.000); trả đường dẫn /drafts/{id} và id.
func draftWithLine(t *testing.T, s *Server, staff *client, pid int64) (string, int64) {
	t.Helper()
	path := newDraftWeb(t, staff)
	if rec := staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thêm dòng: %d", rec.Code)
	}
	return path, draftOf(t, s, path).ID
}

func TestKH2_Web_TimKhachThau(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	th := newCustomer(t, s, customers.Input{Name: "Chủ thầu Ba", IsContractor: true, Phone: "0915 000 041"})
	code, body := get(staff, "/customers/search", url.Values{"q": {"chu"}}, hxSell...)
	if code != http.StatusOK {
		t.Fatalf("tìm khách: %d", code)
	}
	for _, want := range []string{fmt.Sprintf(`data-cpick-id="%d"`, a.ID), a.Code, "Chủ nhà A", "0900 000 019", "Ấp 1",
		fmt.Sprintf(`data-cpick-id="%d"`, th.ID), `data-cpick-new`, `+ Khách mới "chu"`} {
		if !strings.Contains(body, want) {
			t.Errorf("danh sách chọn khách thiếu %q", want)
		}
	}
	// Ô Thầu: chỉ người là thầu; dòng cuối "+ Thầu mới".
	_, body = get(staff, "/customers/search", url.Values{"q": {"chu"}, "thau": {"1"}}, hxSell...)
	if strings.Contains(body, fmt.Sprintf(`data-cpick-id="%d"`, a.ID)) || !strings.Contains(body, fmt.Sprintf(`data-cpick-id="%d"`, th.ID)) ||
		!strings.Contains(body, `+ Thầu mới "chu"`) {
		t.Errorf("tìm thầu: %s", body)
	}
	// Chữ gõ có ký tự HTML: thoát chữ, không chèn được thẻ.
	_, body = get(staff, "/customers/search", url.Values{"q": {`<b>x`}}, hxSell...)
	if strings.Contains(body, "<b>x") {
		t.Error("chữ gõ không được thoát HTML")
	}
	// Chữ trống: không có dòng nào.
	if _, body = get(staff, "/customers/search", url.Values{"q": {"  "}}, hxSell...); strings.Contains(body, "data-cpick") {
		t.Errorf("chữ trống vẫn có dòng: %s", body)
	}
}

func TestKH2_Web_KhungKhachMoi(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	// 2.4: chữ đã gõ vào Tên; là số từ 6 chữ số thì vào Điện thoại; ô Thầu thì tick sẵn "là thầu".
	_, body := get(staff, "/customers/new", url.Values{"ten": {"Chủ nhà Z"}}, hxSell...)
	if !strings.Contains(body, `name="name" value="Chủ nhà Z"`) || strings.Contains(body, `name="is_contractor" value="1" checked`) {
		t.Errorf("khung khách mới từ tên: %s", body)
	}
	_, body = get(staff, "/customers/new", url.Values{"ten": {"0900 123 456"}, "thau": {"1"}}, hxSell...)
	if !strings.Contains(body, `name="phone" value="0900 123 456"`) || !strings.Contains(body, `name="name" value=""`) ||
		!strings.Contains(body, `name="is_contractor" value="1" checked`) || !strings.Contains(body, "Thầu mới") {
		t.Errorf("khung thầu mới từ số: %s", body)
	}
	if _, body = get(staff, "/customers/new", url.Values{"ten": {"12345"}}, hxSell...); !strings.Contains(body, `name="name" value="12345"`) {
		t.Error("5 chữ số phải vào ô Tên")
	}

	// Lưu: tên trống 422; trùng số 422 kèm nút "Chọn <mã>", không lưu được (011 tiêu chí 1.4); số khác thì 201.
	rec := staff.do("POST", "/customers", url.Values{"name": {" "}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Nhập tên khách") ||
		!strings.Contains(rec.Body.String(), `action="/customers"`) {
		t.Errorf("tên trống: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", "/customers", url.Values{"name": {"Không số"}, "phone": {" "}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), customers.MsgPhoneRequired) {
		t.Errorf("không số: %d %s", rec.Code, rec.Body.String())
	}
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900000019"})
	form := url.Values{"name": {"Chủ nhà B"}, "phone": {"0900 000 019"}, "address": {"Ấp 2"}}
	for _, confirm := range []bool{false, true} {
		if confirm {
			form.Set("confirm_phone", "1") // ô xác nhận cũ (003) không còn tác dụng
		}
		rec = staff.do("POST", "/customers", form, hxSell...)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số này là của "+a.Code+" Chủ nhà A") ||
			!strings.Contains(rec.Body.String(), fmt.Sprintf(`data-dup-pick="%d"`, a.ID)) || !strings.Contains(rec.Body.String(), `value="Ấp 2"`) ||
			strings.Contains(rec.Body.String(), "Vẫn lưu") {
			t.Errorf("trùng số (confirm=%v): %d %s", confirm, rec.Code, rec.Body.String())
		}
	}
	form.Del("confirm_phone")
	form.Set("phone", "0900 000 020")
	form.Set("is_contractor", "1")
	rec = staff.do("POST", "/customers", form, hxSell...)
	if rec.Code != http.StatusCreated {
		t.Fatalf("số khác: %d %s", rec.Code, rec.Body.String())
	}
	got, _ := customers.Search(context.Background(), s.DB, customers.SearchQuery{Text: "chu nha b"})
	if len(got) != 1 || !got[0].IsContractor || got[0].Address != "Ấp 2" ||
		!strings.Contains(rec.Body.String(), fmt.Sprintf(`data-created="%d"`, got[0].ID)) {
		t.Errorf("khách vừa tạo: %+v; trả %s", got, rec.Body.String())
	}
	// Chưa đăng nhập: không tạo được.
	if rec := (&client{t: t, srv: s}).do("POST", "/customers", url.Values{"name": {"X"}}); rec.Code == http.StatusCreated {
		t.Error("chưa đăng nhập tạo được khách")
	}
}

func TestKH2_Web_DatKhachThauChoNhap(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900000019", Address: "Ấp 1"})
	th := newCustomer(t, s, customers.Input{Name: "Thầu Ba", IsContractor: true, Phone: "0915 000 042"})
	k := newCustomer(t, s, customers.Input{Name: "Khách thường", Phone: "0915 000 043"})
	// A đã có hóa đơn ghi thầu Ba, còn nợ 20.000.
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Now(), sales.OrderInput{CustomerID: a.ID, ContractorID: th.ID,
		Lines: []sales.LineInput{{ProductID: pid, Qty: ratOf("1")}}, Cash: 100000})
	if err != nil {
		t.Fatal(err)
	}
	path, _ := draftWithLine(t, s, staff, pid)

	rec := staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("đặt khách: %d %s", rec.Code, body)
	}
	for _, want := range []string{a.Code, "Chủ nhà A", "0900000019", "Ấp 1", "Còn nợ 20.000 (1 đơn)", "Thầu Ba",
		"Tự điền theo đơn gần nhất " + o.Code + "; sửa được", `data-name="Chủ nhà A"`} {
		if !strings.Contains(body, want) {
			t.Errorf("mảnh nháp sau khi chọn khách thiếu %q", want)
		}
	}
	for _, tc := range []struct {
		path, field, val, want string
	}{
		{"/customer", "customer", "abc", "Chưa chọn khách"},
		{"/customer", "customer", "999999", "Không có khách này"},
		{"/contractor", "contractor", fmt.Sprint(k.ID), k.Code + " không phải thầu"},
	} {
		rec := staff.do("POST", path+tc.path, url.Values{tc.field: {tc.val}}, hxSell...)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s=%s: %d, muốn 422 %q", tc.field, tc.val, rec.Code, tc.want)
		}
	}
	// Thầu đứng tên khách của đơn: không được làm thầu luôn.
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(th.ID)}}, hxSell...)
	if rec := staff.do("POST", path+"/contractor", url.Values{"contractor": {fmt.Sprint(th.ID)}}, hxSell...); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Thầu trùng khách của đơn") {
		t.Errorf("thầu trùng khách: %d", rec.Code)
	}
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	// Bỏ thầu, bỏ khách: về khách lẻ.
	if rec := staff.do("POST", path+"/contractor", url.Values{"contractor": {""}}, hxSell...); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "Thầu Ba") {
		t.Errorf("bỏ thầu: %d", rec.Code)
	}
	rec = staff.do("POST", path+"/customer", url.Values{"customer": {""}}, hxSell...)
	if d := draftOf(t, s, path); rec.Code != http.StatusOK || d.Customer != nil || strings.Contains(rec.Body.String(), "data-name=") {
		t.Errorf("bỏ khách: %d, khách %v", rec.Code, d.Customer)
	}
	// Nhân viên khác (không phải người lập, không phải chủ): 403. Chủ: được.
	other := otherStaff(t, s)
	if rec := other.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên khác đặt khách: %d, muốn 403", rec.Code)
	}
	if rec := owner.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("chủ đặt khách: %d", rec.Code)
	}
}

func TestKH3_Web_XemTruocVaHoanThanh(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	setBank(t, s)
	path, _ := draftWithLine(t, s, staff, pid)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0915 000 044"})
	other := otherStaff(t, s)

	// Khách lẻ trả thiếu: khung có lời báo, không có nút Hoàn thành; gửi thẳng /pay thì 422.
	rec := staff.do("POST", path+"/preview", url.Values{"cash": {"100.000"}}, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "data-preview") || !strings.Contains(body, sales.MsgRetailDebt) ||
		strings.Contains(body, "data-complete") || !strings.Contains(body, "BH000001") {
		t.Errorf("xem trước khách lẻ thiếu: %d %s", rec.Code, body)
	}
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"100.000"}, "revision": {fmt.Sprint(draftOf(t, s, path).Revision)}}, hxSell...); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), sales.MsgRetailDebt) {
		t.Errorf("thanh toán khách lẻ thiếu: %d", rec.Code)
	}
	// Có khách, chuyển khoản 50.000: QR theo 50.000, nội dung mã hóa đơn; có Hoàn thành, revision.
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	rec = staff.do("POST", path+"/preview", url.Values{"cash": {"20.000"}, "transfer": {"50.000"}}, hxSell...)
	body = rec.Body.String()
	rev := draftOf(t, s, path).Revision
	for _, want := range []string{"BH000001", "Chủ nhà A", "120.000", "20.000", "50.000", "Còn nợ", "50.000", "<svg",
		`data-complete`, fmt.Sprintf(`name="revision" value="%d"`, rev), `action="` + path + `/pay"`} {
		if !strings.Contains(body, want) {
			t.Errorf("khung xem trước thiếu %q", want)
		}
	}
	if !strings.Contains(body, `data-qr-amount="50000"`) {
		t.Errorf("QR không theo số chuyển khoản: %s", body)
	}
	// Chưa có số tài khoản: không QR, có lời nhắc.
	clearBank(t, s)
	_, body = func() (int, string) {
		r := staff.do("POST", path+"/preview", url.Values{"transfer": {"50.000"}}, hxSell...)
		return r.Code, r.Body.String()
	}()
	if strings.Contains(body, "<svg") || !strings.Contains(body, "Chưa có thông tin tài khoản để tạo mã QR") {
		t.Errorf("thiếu số tài khoản: %s", body)
	}
	setBank(t, s)
	// Nháp đổi giữa chừng: revision cũ → 409 kèm khung vẽ lại, lời báo.
	staff.do("POST", path+"/customer", url.Values{"customer": {""}}, hxSell...)
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	rec = staff.do("POST", path+"/pay", url.Values{"cash": {"20.000"}, "transfer": {"50.000"}, "revision": {fmt.Sprint(rev)}}, hxSell...)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Nháp vừa đổi, xem lại") ||
		!strings.Contains(rec.Body.String(), "data-preview") {
		t.Errorf("revision cũ: %d %s", rec.Code, rec.Body.String())
	}
	if d := draftOf(t, s, path); d.Status != sales.DraftOpen {
		t.Errorf("nháp đổi mà vẫn thanh toán: %s", d.Status)
	}
	// revision không phải số: 422.
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"20.000"}, "revision": {"x"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("revision sai: %d", rec.Code)
	}
	// Đúng revision: hóa đơn mang mã đã giữ.
	cur := draftOf(t, s, path).Revision
	rec = staff.do("POST", path+"/pay", url.Values{"cash": {"20.000"}, "transfer": {"50.000"}, "revision": {fmt.Sprint(cur)}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-code="BH000001"`) {
		t.Errorf("Hoàn thành: %d %s", rec.Code, rec.Body.String())
	}
	// Xem trước nháp đã thanh toán: mảnh hóa đơn đã có.
	if rec := staff.do("POST", path+"/preview", url.Values{}, hxSell...); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-doc="sale"`) {
		t.Errorf("xem trước nháp đã thanh toán: %d", rec.Code)
	}
	// Nhân viên khác xem trước nháp của người khác: 403.
	p2, _ := draftWithLine(t, s, staff, pid)
	if rec := other.do("POST", p2+"/preview", url.Values{}, hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên khác xem trước: %d", rec.Code)
	}
}

// 3.10: khung xem trước gửi kèm ngày bán, số khách cần trả; khác lúc Hoàn thành thì 409 như nháp vừa đổi.
func TestKH3_10_Web_KhacKhung(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t) // giá 120.000
	path, _ := draftWithLine(t, s, staff, pid)
	day := s.Now().In(vnZone).Format(time.DateOnly)
	body := staff.do("POST", path+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String()
	for _, want := range []string{`name="pv_day" value="` + day + `"`, `name="pv_due" value="120000"`} {
		if !strings.Contains(body, want) {
			t.Errorf("khung xem trước thiếu %q", want)
		}
	}
	rev := fmt.Sprint(draftOf(t, s, path).Revision)
	for _, f := range []url.Values{
		{"cash": {"120.000"}, "revision": {rev}, "pv_day": {"2026-01-01"}, "pv_due": {"120000"}},
		{"cash": {"120.000"}, "revision": {rev}, "pv_day": {day}, "pv_due": {"119000"}},
	} {
		rec := staff.do("POST", path+"/pay", f, hxSell...)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Nháp vừa đổi, xem lại") {
			t.Errorf("khác khung %v: %d", f, rec.Code)
		}
	}
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}, "revision": {rev}, "pv_due": {"x"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("pv_due sai: %d", rec.Code)
	}
	if d := draftOf(t, s, path); d.Status != sales.DraftOpen {
		t.Fatalf("khác khung mà vẫn thanh toán: %s", d.Status)
	}
	rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}, "revision": {rev}, "pv_day": {day}, "pv_due": {"120000"}}, hxSell...)
	if rec.Code != http.StatusOK && rec.Code != http.StatusSeeOther {
		t.Errorf("khớp khung: %d %s", rec.Code, rec.Body.String())
	}
	if d := draftOf(t, s, path); d.Status != sales.DraftPaid {
		t.Errorf("khớp khung mà chưa thanh toán: %s", d.Status)
	}
}
