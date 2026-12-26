package web

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T021 (specs/005-don-dat FR-316, research R8): hóa đơn phần in bằng trang in hóa đơn, thêm dòng đơn đặt và
// phần n, "Đã giao tới nay / Còn lại", trả trước đã trừ; bảng kê chuyến in danh sách thẻ trên xe. Không chữ
// "phí giao", "phí vận chuyển", "cước" [BH-06, HD-01, GH-02].

// sendOut tách q cây (dòng line) của đơn đặt id sang Soạn hàng, xếp một chuyến mới, soạn xong, xe đi. Trả chuyến
// và hóa đơn phần.
func sendOut(t *testing.T, s *Server, id, line int64, q int64, car, tai int64) (runID, orderID int64) {
	t.Helper()
	ctx, u, now := context.Background(), chuUser(t, s), s.Now()
	p := onlyPart(t, s, id, booking.ColOrder)
	prep, err := booking.Move(ctx, s.DB, u, now, p.ID, p.Version, booking.ColPrep, map[int64]*big.Rat{line: big.NewRat(q, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := booking.NewRun(ctx, s.DB, u, now, []booking.PartRef{{ID: prep.ID, Version: prep.Version}})
	if err == nil {
		err = booking.SetCrew(ctx, s.DB, u, now, r.ID, r.Version, delivery.AssignInput{Method: "own", VehicleID: &car, DriverID: &tai})
	}
	if err == nil {
		prep, _ = booking.GetPart(ctx, s.DB, prep.ID)
		err = booking.Ready(ctx, s.DB, u, now, prep.ID, prep.Version)
	}
	if err == nil {
		r, _ = booking.GetRun(ctx, s.DB, r.ID)
		err = booking.Go(ctx, s.DB, u, now, r.ID, r.Version)
	}
	if err != nil {
		t.Fatal(err)
	}
	prep, _ = booking.GetPart(ctx, s.DB, prep.ID)
	if prep.SaleOrderID == nil {
		t.Fatal("xe đi mà phần chưa có hóa đơn")
	}
	return r.ID, *prep.SaleOrderID
}

func noFeeWords(t *testing.T, what, body string) {
	t.Helper()
	low := strings.ToLower(body)
	for _, w := range []string{"phí giao", "phí vận chuyển", "cước"} {
		if strings.Contains(low, w) {
			t.Errorf("%s có chữ %q (FR-316)", what, w)
		}
	}
}

func TestDD8_Web_InHoaDonPhan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	car, tai, _ := setupFleet(t, s)
	// Đặt 10 cây × 120.000 = 1.200.000, trả trước 500.000.
	id := webBooking(t, s, staff, pid, "10", "500000")
	b, _ := booking.Get(ctx, s.DB, id)
	line := lineOf(t, s, id)

	// Phần 1: 4 cây = 480.000, trả trước trừ hết 480.000.
	run1, o1 := sendOut(t, s, id, line, 4, car, tai)
	code, body := get(staff, fmt.Sprintf("/sales/%d/print", o1), nil)
	if code != http.StatusOK {
		t.Fatalf("in hóa đơn phần: %d", code)
	}
	mustHave(t, "hóa đơn phần 1", body, "HÓA ĐƠN BÁN HÀNG", b.Code+"-1", "Đơn đặt <strong>"+b.Code+"</strong> · phần 1",
		"Đã giao tới nay", "Còn lại", ">4 cây<", ">6 cây<", "Trả trước đã trừ", "480.000")
	if strings.Contains(body, "Còn nợ") {
		t.Error("phần 1 trả trước đủ mà còn ghi Còn nợ")
	}
	noFeeWords(t, "hóa đơn phần 1", body)

	// Phần 2: 5 cây = 600.000; trả trước còn 20.000 trừ vào; còn nợ 580.000; giao tới nay 9, còn 1.
	_, o2 := sendOut(t, s, id, line, 5, car, tai)
	_, body = get(staff, fmt.Sprintf("/sales/%d/print", o2), nil)
	mustHave(t, "hóa đơn phần 2", body, b.Code+"-2", "· phần 2", ">9 cây<", ">1 cây<", "Trả trước đã trừ", "20.000", "Còn nợ", "580.000")
	noFeeWords(t, "hóa đơn phần 2", body)
	// In lại phần 1 sau khi có phần 2: số "tới nay" là tới phần 1, không đổi theo phần sau.
	_, body = get(staff, fmt.Sprintf("/sales/%d/print", o1), nil)
	mustHave(t, "in lại phần 1", body, ">4 cây<", ">6 cây<")

	// Hóa đơn thường không có dòng đơn đặt.
	o, err := sales.Create(ctx, s.DB, chuUser(t, s), s.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("2")}}, Cash: 240000})
	if err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, fmt.Sprintf("/sales/%d/print", o.ID), nil)
	if strings.Contains(body, "Đơn đặt") || strings.Contains(body, "Đã giao tới nay") || strings.Contains(body, "Trả trước đã trừ") {
		t.Error("hóa đơn thường có dòng của hóa đơn phần")
	}

	// Khung chuyến (cả khi xe đã đi) có nút In bảng kê chuyến.
	_, sheet := get(staff, fmt.Sprintf("/deliveries/run/%d", run1), nil)
	mustHave(t, "khung chuyến", sheet, fmt.Sprintf(`href="/print/run/%d"`, run1), "In bảng kê chuyến")
	// Bảng kê chuyến 1: mã chuyến, xe, tài xế, thẻ trên xe (hóa đơn phần, khách theo mã, địa chỉ, hàng, số).
	code, body = get(staff, fmt.Sprintf("/print/run/%d", run1), nil)
	if code != http.StatusOK {
		t.Fatalf("in bảng kê chuyến: %d", code)
	}
	mustHave(t, "bảng kê chuyến", body, "BẢNG KÊ CHUYẾN", "67C-123.45", b.Code+"-1", b.CustomerCode, "Ấp 3, gần cầu sắt",
		"SH-2X4-12", ">4 cây<")
	if strings.Contains(body, b.Code+"-2") {
		t.Error("bảng kê chuyến 1 có thẻ của chuyến 2")
	}
	noFeeWords(t, "bảng kê chuyến", body)
	if code, _ := get(staff, "/print/run/987654", nil); code != http.StatusNotFound {
		t.Errorf("chuyến không có: %d", code)
	}
}

// Review T022: hóa đơn phần không hủy ở trang đơn hàng, tab hóa đơn: không có nút Hủy đơn, có dòng chỉ cách hủy
// (Lùi chuyến, Lùi, Giao thiếu ở trang Chờ giao) [BH-06].
func TestDD8_Web_HoaDonPhanKhongNutHuy(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	car, tai, _ := setupFleet(t, s)
	id := webBooking(t, s, staff, pid, "10", "0")
	_, o := sendOut(t, s, id, lineOf(t, s, id), 4, car, tai)
	for _, path := range []string{fmt.Sprintf("/sales/%d", o), fmt.Sprintf("/sell/sale/%d", o)} {
		_, body := get(owner, path, nil, hxReq, "true")
		if strings.Contains(body, `-act="cancel"`) {
			t.Errorf("%s: hóa đơn phần có nút Hủy đơn bấm được", path)
		}
		mustHave(t, path, body, "Hóa đơn phần của đơn đặt: hủy bằng Lùi chuyến, Lùi hoặc Giao thiếu ở trang Chờ giao")
	}
}
