package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Câu chuyện 1 của specs/005-don-dat trên web: nháp có giao Lưu đơn đặt (T006) [BH-06, HD-01].

// acts là khối nút cuối cột phải của mảnh nháp.
func acts(page string) string {
	i := strings.Index(page, `data-blk="acts"`)
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], "</aside>")
	return page[i : i+j]
}

// bookedDraft: nháp 1 cây SH-2X4-12 (120.000) của khách mới, Xe nhà; trả đường dẫn nháp, id khách.
func bookedDraft(t *testing.T, s *Server, staff *client, pid int64) (string, int64) {
	t.Helper()
	c := newCustomer(t, s, customers.Input{Name: "Khách đặt", Phone: "0900 000 012", Address: "Ấp 1", ConfirmPhone: true})
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(c.ID)}}, hxSell...)
	if rec := staff.do("POST", path+"/shipping", shipForm("own", "Ấp 3, gần cầu sắt", "0900 000 077"), hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("ô giao: %d", rec.Code)
	}
	return path, c.ID
}

func TestDD1_Web_LuuDonDat(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	path, _ := bookedDraft(t, s, staff, pid)
	ctx := context.Background()
	// 1.1: nút cuối cột là Lưu đơn đặt (bấm được), không có nút Thanh toán; nút mờ của 0.5.0 không còn.
	_, page := get(staff, sellDraftPath(path), nil, hxSell...)
	a := acts(page)
	if !strings.Contains(a, "Lưu đơn đặt 120.000") || strings.Contains(a, "Thanh toán") || strings.Contains(a, "disabled") {
		t.Errorf("nút cuối cột nháp có giao:\n%s", a)
	}
	pv := staff.do("POST", path+"/preview", url.Values{"cash": {"50.000"}}, hxSell...).Body.String()
	for _, want := range []string{"Đơn đặt BH", "data-pv-ship", "Ấp 3, gần cầu sắt", `action="` + path + `/book"`, "data-complete", "Lưu đơn đặt (Enter)", "Trả trước", "Còn lại"} {
		if !strings.Contains(pv, want) {
			t.Errorf("xem trước đơn đặt thiếu %q", want)
		}
	}
	if strings.Contains(pv, "Hoàn thành") || strings.Contains(pv, "Còn nợ") {
		t.Error("xem trước đơn đặt: không có Hoàn thành, không ghi Còn nợ (nợ tính lúc giao)")
	}
	// Lưu: mảnh đơn đặt chỉ xem, có in phiếu đơn đặt; chưa có hóa đơn; nháp đã lưu.
	rec := staff.do("POST", path+"/book", url.Values{"cash": {"50.000"}, "revision": {fmt.Sprint(draftOf(t, s, path).Revision)}}, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `data-doc="booking"`) {
		t.Fatalf("Lưu đơn đặt: %d\n%s", rec.Code, body)
	}
	var id int64
	var code string
	if err := s.DB.QueryRow(ctx, `SELECT id, code FROM bookings`).Scan(&id, &code); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fmt.Sprintf(`data-id="%d"`, id), `data-code="` + code + `"`, "Trả trước", "50.000", "Còn lại", "70.000",
		fmt.Sprintf(`href="/print/booking/%d"`, id), "Ấp 3, gần cầu sắt"} {
		if !strings.Contains(body, want) {
			t.Errorf("mảnh đơn đặt thiếu %q", want)
		}
	}
	var orders int
	s.DB.QueryRow(ctx, `SELECT count(*) FROM sale_orders`).Scan(&orders)
	if orders != 0 || draftOf(t, s, path).Status != sales.DraftPaid {
		t.Errorf("Lưu đơn đặt: %d hóa đơn, nháp %s", orders, draftOf(t, s, path).Status)
	}
	// Bấm lại (hai máy, bấm hai lần): trả đúng đơn đặt đó; mở tab: mảnh đơn đặt; Thanh toán: không lập hóa đơn.
	if rec := staff.do("POST", path+"/book", url.Values{"cash": {"50.000"}}, hxSell...); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-code="`+code+`"`) {
		t.Errorf("bấm lại Lưu đơn đặt: %d", rec.Code)
	}
	if _, b := get(staff, sellDraftPath(path), nil, hxSell...); !strings.Contains(b, `data-doc="booking"`) {
		t.Error("mở lại tab nháp đã lưu: phải ra mảnh đơn đặt")
	}
	if code, b := get(staff, fmt.Sprintf("/sell/booking/%d", id), nil, hxSell...); code != http.StatusOK || !strings.Contains(b, `data-doc="booking"`) {
		t.Errorf("tab đơn đặt: %d", code)
	}
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code < 400 {
		t.Errorf("Thanh toán nháp đã lưu đơn đặt: %d", rec.Code)
	}
	if code, _ := get(staff, "/sell/booking/999999", nil, hxSell...); code != http.StatusNotFound {
		t.Errorf("đơn đặt không có: %d", code)
	}
	// 1.6: phiếu đơn đặt (mẫu tạm tính có chữ ĐƠN ĐẶT, trả trước, còn lại; không in Xe thu).
	pcode, prn := get(owner, fmt.Sprintf("/print/booking/%d", id), nil)
	for _, want := range []string{"PHIẾU ĐƠN ĐẶT", code, "Trả trước", "50.000", "Còn lại", "70.000", "Giao tới", "Ấp 3, gần cầu sắt", "SH-2X4-12"} {
		if !strings.Contains(prn, want) {
			t.Errorf("phiếu đơn đặt thiếu %q", want)
		}
	}
	if pcode != http.StatusOK || strings.Contains(prn, "Xe thu") || strings.Contains(prn, "TẠM TÍNH") {
		t.Errorf("phiếu đơn đặt: %d", pcode)
	}
	if code, _ := get(owner, "/print/booking/999999", nil); code != http.StatusNotFound {
		t.Errorf("in đơn đặt không có: %d", code)
	}
}

// Lấy ngay: như 0.5.0 (Thanh toán, Hoàn thành); khách lẻ trả thiếu: xem trước báo, Lưu bị từ chối; nháp người khác.
func TestDD1_Web_LayNgayKhachLe(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	p1, _ := draftWithLine(t, s, staff, pid)
	_, page := get(staff, sellDraftPath(p1), nil, hxSell...)
	if a := acts(page); !strings.Contains(a, "Thanh toán 120.000") || strings.Contains(a, "Lưu đơn đặt") {
		t.Errorf("Lấy ngay: nút Thanh toán, không có Lưu đơn đặt:\n%s", a)
	}
	if pv := staff.do("POST", p1+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String(); !strings.Contains(pv, "Hoàn thành (Enter)") || strings.Contains(pv, "/book") {
		t.Error("Lấy ngay: xem trước có Hoàn thành")
	}
	if rec := staff.do("POST", p1+"/book", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), sales.MsgNotBooking) {
		t.Errorf("Lưu đơn đặt nháp Lấy ngay: %d", rec.Code)
	}
	p2, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", p2+"/shipping", shipForm("own", "Ấp 3", "0900 000 077"), hxSell...)
	pv := staff.do("POST", p2+"/preview", url.Values{"cash": {"20.000"}}, hxSell...).Body.String()
	if !strings.Contains(pv, sales.MsgRetailPrepay) || strings.Contains(pv, "data-complete") {
		t.Error("khách lẻ trả thiếu: xem trước báo, không có nút Lưu")
	}
	if rec := staff.do("POST", p2+"/book", url.Values{"cash": {"20.000"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), sales.MsgRetailPrepay) {
		t.Errorf("khách lẻ trả thiếu: %d", rec.Code)
	}
	if rec := otherStaff(t, s).do("POST", p2+"/book", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("người khác lưu nháp: %d, muốn 403", rec.Code)
	}
	// Nháp vừa đổi sau xem trước: 409 kèm khung xem trước mới, như Hoàn thành.
	rec := staff.do("POST", p2+"/book", url.Values{"cash": {"120.000"}, "revision": {"0"}}, hxSell...)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "data-preview") {
		t.Errorf("revision cũ: %d", rec.Code)
	}
}
