package web

import (
	"context"

	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/settings"
)

// Câu chuyện 1 của specs/004-giao-hang trên web (contracts/man-hinh.md): ô Giao hàng của nháp, khung xem trước,
// gợi ý địa chỉ cũ [GH-01, GH-08]. SH-2X4-12 giá 120.000 (draftWithPrice).

func shipForm(method, addr, phone string) url.Values {
	return url.Values{"method": {method}, "address": {addr}, "phone": {phone}, "ship_note": {"gọi trước"}}
}

func TestGH1_Web_OGiao(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	// Nháp mới: ô Giao hàng có Khách lấy chọn sẵn, phím F10, ô giờ mờ.
	_, body := get(staff, sellDraftPath(path), nil, hxSell...)
	for _, want := range []string{`data-ship-form`, `Giao hàng <span class="hint">(F10)</span>`, `value="pickup" checked`,
		`Địa chỉ giao <b class="req">*</b>`, `SĐT nhận <b class="req">*</b>`, `Ngày giao <b class="req">*</b>`, `data-ship-time disabled`} {
		if !strings.Contains(body, want) {
			t.Errorf("ô giao thiếu %q", want)
		}
	}
	f := shipForm("outside", "Ấp 3, gần cầu sắt", "0900 000 077")
	f.Set("carrier", "Anh Tám")
	f.Set("carrier_fee", "60.000")
	f.Set("date", s.Now().In(vnZone).AddDate(0, 0, 2).Format(time.DateOnly))
	if rec := staff.do("POST", path+"/shipping", f, hxSell...); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="outside" checked`) {
		t.Fatalf("lưu ô giao: %d", rec.Code)
	}
	sh := draftOf(t, s, path).Shipping
	if sh.Method != "outside" || sh.Address != "Ấp 3, gần cầu sắt" || sh.Carrier != "Anh Tám" || sh.CarrierFee == nil || *sh.CarrierFee != 60000 || sh.Date.IsZero() {
		t.Errorf("ô giao đã lưu: %+v", sh)
	}
	// Chọn lại đúng ngày bán: coi như mặc định (đổi ngày bán sau thì ngày giao theo).
	f.Set("date", s.Now().In(vnZone).Format(time.DateOnly))
	staff.do("POST", path+"/shipping", f, hxSell...)
	if d := draftOf(t, s, path).Shipping.Date; !d.IsZero() {
		t.Errorf("ngày giao bằng ngày bán mà lưu %v", d)
	}
	for name, c := range map[string]struct{ k, v, msg string }{
		"ngày sai":       {"date", "25/12", "Ngày giao không hợp lệ"},
		"trước ngày bán": {"date", s.Now().In(vnZone).AddDate(0, 0, -1).Format(time.DateOnly), "Ngày giao không được trước ngày bán"},
		"Xe thu chữ":     {"carrier_fee", "sáu chục", "Xe thu"},
		"cách giao lạ":   {"method", "bay", "Cách giao không đúng"},
	} {
		g := shipForm("own", "Ấp 3", "1")
		g.Set(c.k, c.v)
		rec := staff.do("POST", path+"/shipping", g, hxSell...)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.msg) {
			t.Errorf("%s: %d, muốn 422 %q", name, rec.Code, c.msg)
		}
	}
	// Người khác không sửa được ô giao của nháp người khác (như các ô khác).
	op := newDraftWeb(t, owner)
	if rec := staff.do("POST", op+"/shipping", shipForm("own", "x", "1"), hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên sửa ô giao nháp của chủ: %d, muốn 403", rec.Code)
	}
}

func TestGH1_Web_XemTruocGiaoToi(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/shipping", shipForm("own", "Ấp 3, gần cầu sắt", "  "), hxSell...)
	body := staff.do("POST", path+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String()
	if !strings.Contains(body, "Đơn giao cần địa chỉ và số điện thoại người nhận") || strings.Contains(body, "data-complete") {
		t.Errorf("thiếu SĐT: xem trước phải báo và không có Hoàn thành")
	}
	staff.do("POST", path+"/shipping", shipForm("own", "Ấp 3, gần cầu sắt", "0900 000 077"), hxSell...)
	body = staff.do("POST", path+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String()
	day := s.Now().In(vnZone).Format("02/01/2006")
	for _, want := range []string{"data-pv-ship", "Giao tới", "Ấp 3, gần cầu sắt", "0900 000 077", "Xe nhà", day, "data-complete"} {
		if !strings.Contains(body, want) {
			t.Errorf("xem trước thiếu %q", want)
		}
	}
	// Bán tại quầy: không có khối Giao tới.
	p2, _ := draftWithLine(t, s, staff, pid)
	if b := staff.do("POST", p2+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String(); strings.Contains(b, "data-pv-ship") {
		t.Error("bán tại quầy mà có khối Giao tới")
	}
}

func TestGH1_Web_DiaChiCu(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	staff.do("POST", path+"/shipping", shipForm("own", "Ấp 5, sau trường", "0900 000 077"), hxSell...)
	// Từ 0.6.0 đơn có giao Lưu đơn đặt (005 FR-301); địa chỉ đơn đặt là địa chỉ giao cũ.
	if rec := staff.do("POST", path+"/book", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code >= 400 {
		t.Fatalf("lưu đơn đặt: %d %s", rec.Code, rec.Body.String())
	}
	code, body := get(staff, fmt.Sprintf("/customers/%d/addresses", a.ID), nil, hxSell...)
	if code != http.StatusOK {
		t.Fatalf("địa chỉ cũ: %d", code)
	}
	i, j := strings.Index(body, "Ấp 5, sau trường"), strings.Index(body, "Ấp 1")
	if i < 0 || j < i || !strings.Contains(body, `data-p="0900 000 077"`) || !strings.Contains(body, "địa chỉ của khách") {
		t.Errorf("danh sách địa chỉ cũ sai:\n%s", body)
	}
	// Nháp mới của khách này, chọn Xe nhà: điền sẵn; ô địa chỉ là ô bấm mở khung chọn (thay danh sách thả xuống
	// trong mảnh nháp, specs/008-so-dia-chi-giao câu chuyện 1 tiêu chí 2).
	p2, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", p2+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	b := staff.do("POST", p2+"/shipping", url.Values{"method": {"own"}}, hxSell...).Body.String()
	if !strings.Contains(b, `type="hidden" name="address" value="Ấp 5, sau trường"`) || !strings.Contains(b, fmt.Sprintf(`data-addr-box data-cust="%d" data-code="%s"`, a.ID, a.Code)) {
		t.Error("nháp mới của khách: không điền sẵn hoặc không có ô bấm khung chọn")
	}
	// Khách lẻ: ô gõ thẳng nhiều dòng, không có ô bấm.
	p3, _ := draftWithLine(t, s, staff, pid)
	b3 := staff.do("POST", p3+"/shipping", url.Values{"method": {"own"}}, hxSell...).Body.String()
	if !strings.Contains(b3, `<textarea name="address"`) || strings.Contains(b3, "data-addr-box") {
		t.Error("khách lẻ: muốn ô gõ thẳng nhiều dòng")
	}
	if code, _ := get(staff, "/customers/999999/addresses", nil, hxSell...); code != http.StatusOK && code != http.StatusNotFound {
		t.Errorf("khách không có: %d", code)
	}
}

// Tiêu chí 1.7, FR-208: hóa đơn in có khối "Giao tới" (địa chỉ, người nhận, SĐT, cách giao, ngày giao); không in
// Xe thu, không chữ "phí giao", "vận chuyển", "cước". Khổ A4 và A5 dùng chung mẫu.
func TestGH1_7_InGiaoToi(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	f := shipForm("outside", "Ấp 3, gần cầu sắt", "0900 000 077")
	f.Set("carrier", "Anh Tám")
	f.Set("carrier_fee", "123.457")
	staff.do("POST", path+"/shipping", f, hxSell...)
	// Hóa đơn có giao: kiểu 0.5.0 (005 FR-317); hóa đơn phần của đơn đặt in cùng mẫu này.
	order := legacyPayWeb(t, s, path, "120.000")
	for _, paper := range []string{settings.PaperA4, settings.PaperA5} {
		if err := settings.Set(context.Background(), s.DB, chuUser(t, s), settings.KeyPaper, paper); err != nil {
			t.Fatal(err)
		}
		code, body := get(owner, fmt.Sprintf("/sales/%d/print", order), nil)
		if code != http.StatusOK {
			t.Fatalf("%s: in %d", paper, code)
		}
		for _, want := range []string{"data-print-ship", "Giao tới", "Ấp 3, gần cầu sắt", "0900 000 077", "Xe ngoài",
			s.Now().In(vnZone).Format("02/01/2006"), "gọi trước"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: bản in thiếu %q", paper, want)
			}
		}
		low := strings.ToLower(body)
		for _, bad := range []string{"123.457", "123457", "xe thu", "anh tám", "phí giao", "vận chuyển", "cước"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: bản in có %q", paper, bad)
			}
		}
	}
	// Tab hóa đơn trên màn bán hàng cũng có khối Giao tới, không có Xe thu.
	if _, body := get(staff, fmt.Sprintf("/sell/sale/%d", order), nil, hxSell...); !strings.Contains(body, "data-sale-ship") || !strings.Contains(body, "Ấp 3, gần cầu sắt") || strings.Contains(body, "123.457") {
		t.Error("tab hóa đơn: khối Giao tới sai")
	}
	// Bán tại quầy: không có khối Giao tới.
	p2, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", p2+"/pay", url.Values{"cash": {"120.000"}}, hxSell...)
	if _, body := get(owner, fmt.Sprintf("/sales/%d/print", *draftOf(t, s, p2).OrderID), nil); strings.Contains(body, "data-print-ship") {
		t.Error("hóa đơn bán tại quầy có khối Giao tới")
	}
}
