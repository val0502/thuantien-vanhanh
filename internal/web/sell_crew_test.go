package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/customers"
	"thuantien/internal/delivery"
)

// Câu chuyện 7, 9 (phần thêm 2) của specs/004-giao-hang trên màn bán hàng: cột phải chia khối (bản vẽ 10 kiểu D),
// ô Giao hàng thu gọn, nhóm Người đi giao, Khách lấy · Hẹn lấy [GH-01, GH-02, GH-03].

// blocks là thứ tự các khối data-blk của cột phải.
func blocks(page string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`data-blk="(\w+)"`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

// shipBoxHTML là phần ô Giao hàng của mảnh nháp.
func shipBoxHTML(page string) string {
	i := strings.Index(page, "data-ship-form")
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], "</form>")
	return page[i : i+j]
}

func TestGH7_Web_CotPhaiChiaKhoi(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	_, page := get(staff, sellDraftPath(path), nil, hxSell...)
	if got := strings.Join(blocks(page), ","); got != "date,cust,money,pay,ship,acts" {
		t.Errorf("thứ tự khối: %s", got)
	}
	acts := page[strings.Index(page, `data-blk="acts"`):]
	for _, want := range []string{"Xóa nháp", "In tạm tính", "data-pay-btn", `class="row due duebar"`} {
		if !strings.Contains(acts, want) && !strings.Contains(page, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	// 005 tiêu chí 1.1 (thay quyết định 32 của 004): không còn nút Lưu đơn đặt mờ; Lấy ngay thì nút cuối là
	// Thanh toán, nháp có giao thì nút cuối là Lưu đơn đặt (TestDD1_Web_LuuDonDat).
	if strings.Contains(page, `class="later"`) || regexp.MustCompile(`disabled[^>]*>Lưu đơn đặt</button>`).MatchString(page) ||
		!strings.Contains(acts, "Thanh toán 120.000") {
		t.Error("nút cuối cột nháp Lấy ngay: Thanh toán, không có Lưu đơn đặt mờ")
	}
	if !strings.Contains(acts, `form="pay-`) {
		t.Error("nút Thanh toán thuộc khung trả tiền (form=)")
	}
}

func TestGH7_Web_OGiaoThuGon(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	// Thiếu số: ô mở sẵn, không có tóm tắt.
	staff.do("POST", path+"/shipping", shipForm("own", "Ấp 3, gần cầu sắt", ""), hxSell...)
	_, page := get(staff, sellDraftPath(path), nil, hxSell...)
	box := shipBoxHTML(page)
	if strings.Contains(box, "data-ship-sum") || strings.Contains(box, "data-ship-fields hidden") {
		t.Errorf("thiếu số mà thu gọn: %s", box)
	}
	staff.do("POST", path+"/shipping", shipForm("own", "Ấp 3, gần cầu sắt", "0900 000 077"), hxSell...)
	_, page = get(staff, sellDraftPath(path), nil, hxSell...)
	box = shipBoxHTML(page)
	day := s.Now().In(vnZone).Format("02/01")
	for _, want := range []string{"Giao hàng · Xe nhà", "data-ship-open", "Sửa <span class=\"hint\">(F10)</span>", "data-ship-sum",
		"Ấp 3, gần cầu sắt · 0900 000 077", "Giao hôm nay " + day, "gọi trước", "data-ship-fields hidden"} {
		if !strings.Contains(box, want) {
			t.Errorf("ô Giao hàng thu gọn thiếu %q", want)
		}
	}
	if strings.Contains(box, `name="receiver"`) {
		t.Error("còn ô Người nhận")
	}
}

func TestGH7_Web_NguoiDiGiaoLucBan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	car, tai, hau := setupFleet(t, s)
	minh, err := delivery.CreateCourier(context.Background(), s.DB, chuUser(t, s), delivery.CourierInput{Name: "Minh", Active: false})
	if err != nil {
		t.Fatal(err)
	}
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(a.ID)}}, hxSell...)
	// Khách lấy: không có nhóm người.
	_, page := get(staff, sellDraftPath(path), nil, hxSell...)
	if strings.Contains(shipBoxHTML(page), "data-ship-crew") && !strings.Contains(shipBoxHTML(page), "data-ship-crew hidden") {
		t.Error("Khách lấy mà hiện nhóm Người đi giao")
	}
	f := url.Values{"method": {"own"}, "vehicle_id": {fmt.Sprint(car)}, "driver_id": {fmt.Sprint(tai)}, "helpers": {fmt.Sprint(hau)}}
	if rec := staff.do("POST", path+"/shipping", f, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("lưu người: %d %s", rec.Code, rec.Body.String())
	}
	d := draftOf(t, s, path)
	if sh := d.Shipping; sh.Phone != "0900 000 019" || sh.VehicleID == nil || *sh.VehicleID != car || sh.DriverID == nil || *sh.DriverID != tai || len(sh.Helpers) != 1 {
		t.Errorf("nháp: %+v", sh)
	}
	_, page = get(staff, sellDraftPath(path), nil, hxSell...)
	box := shipBoxHTML(page)
	for _, want := range []string{"Người đi giao · điền sau được", fmt.Sprintf(`<option value="%d" selected>67C-123.45 Xe tải nhỏ`, car),
		fmt.Sprintf(`<option value="%d" selected>Tài`, tai), fmt.Sprintf(`name="helpers" value="%d" checked`, hau)} {
		if !strings.Contains(box, want) {
			t.Errorf("nhóm người thiếu %q", want)
		}
	}
	if strings.Contains(box, fmt.Sprintf(`value="%d"`, minh.ID)) {
		t.Error("người đã thôi dùng có trong danh sách chọn")
	}
	// Phụ trùng tài xế: báo, không lưu.
	f.Set("helpers", fmt.Sprint(tai))
	if rec := staff.do("POST", path+"/shipping", f, hxSell...); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Phụ trùng tài xế") {
		t.Errorf("phụ trùng tài xế: %d", rec.Code)
	}
	// Xe ngoài: người chở, Xe thu, phụ; không có ô Xe, Tài xế.
	staff.do("POST", path+"/shipping", url.Values{"method": {"outside"}, "address": {"Ấp 1"}, "phone": {"0900 000 019"}, "carrier": {"Chú Bảy"}}, hxSell...)
	_, page = get(staff, sellDraftPath(path), nil, hxSell...)
	box = shipBoxHTML(page)
	if !strings.Contains(box, `name="carrier" value="Chú Bảy"`) || !strings.Contains(box, `name="carrier_fee"`) ||
		!regexp.MustCompile(`data-ship-own hidden`).MatchString(box) {
		t.Errorf("Xe ngoài: người chở, Xe thu; ẩn xe, tài xế")
	}
}

func TestGH9_Web_HenLay(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	_, page := get(staff, sellDraftPath(path), nil, hxSell...)
	box := shipBoxHTML(page)
	if !strings.Contains(box, `name="later" value="0" checked`) || !strings.Contains(box, "Lấy ngay") || !strings.Contains(box, "Hẹn lấy") {
		t.Errorf("Khách lấy: Lấy ngay mặc định, có Hẹn lấy")
	}
	tomorrow := s.Now().In(vnZone).AddDate(0, 0, 1)
	if rec := staff.do("POST", path+"/shipping", url.Values{"method": {"pickup"}, "later": {"1"}, "date": {tomorrow.Format("2006-01-02")}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("hẹn lấy: %d %s", rec.Code, rec.Body.String())
	}
	if m := draftOf(t, s, path).Shipping.Method; m != "later" {
		t.Fatalf("nháp: %s, muốn later", m)
	}
	_, page = get(staff, sellDraftPath(path), nil, hxSell...)
	box = shipBoxHTML(page)
	if !strings.Contains(box, `name="later" value="1" checked`) || !strings.Contains(box, "Ngày hẹn") {
		t.Errorf("Hẹn lấy: chọn sẵn, có ô Ngày hẹn")
	}
	want := "Khách hẹn lấy ngày " + tomorrow.Format("02/01")
	pv := staff.do("POST", path+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String()
	if !strings.Contains(pv, want) || strings.Contains(pv, "Giao tới") || !strings.Contains(pv, "data-complete") {
		t.Errorf("xem trước hẹn lấy: muốn %q, không Giao tới", want)
	}
	// Từ 0.6.0 hẹn lấy là đơn đặt (005 FR-301): Lưu đơn đặt, in phiếu đơn đặt.
	staff.do("POST", path+"/book", url.Values{"cash": {"120.000"}}, hxSell...)
	d := draftOf(t, s, path)
	if d.BookingID == nil {
		t.Fatal("chưa thành đơn đặt")
	}
	_, prn := get(owner, fmt.Sprintf("/print/booking/%d", *d.BookingID), nil)
	if !strings.Contains(prn, want) || strings.Contains(prn, "Giao tới") {
		t.Errorf("phiếu đơn đặt hẹn lấy: muốn %q", want)
	}
}
