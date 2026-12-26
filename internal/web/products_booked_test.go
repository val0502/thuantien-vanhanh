package web

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/pricing"
)

// Câu chuyện 7 của specs/005-don-dat (T020): cột Đang đặt ở trang hàng hóa: số còn chưa giao của món trong mọi
// đơn đặt đang mở; 0 thì trống; bấm số ra danh sách đơn đặt có món đó [BH-06].

// bookedCell là chữ trong ô Đang đặt của dòng hàng pid ("" khi ô trống hay không có).
func bookedCell(t *testing.T, staff *client, pid int64) string {
	t.Helper()
	_, body := get(staff, "/products", url.Values{"q": {"SH-2X4-12"}})
	row := regexp.MustCompile(fmt.Sprintf(`(?s)<tr data-row="/products/%d/row".*?</tr>`, pid)).FindString(body)
	if row == "" {
		t.Fatalf("không có dòng hàng %d", pid)
	}
	m := regexp.MustCompile(`data-booked[^>]*>([^<]*)<`).FindStringSubmatch(row)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestDD7_Web_CotDangDat(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	if code := postPrefs(staff, url.Values{"cols": {"1"}, "col": {"name", "unit", "booked"}}); code != http.StatusNoContent {
		t.Fatalf("bật cột Đang đặt: %d", code)
	}
	_, page := get(staff, "/products", nil)
	if !strings.Contains(page, `data-col="booked"`) || !strings.Contains(page, "Đang đặt") {
		t.Fatal("bảng hàng không có cột Đang đặt")
	}
	if got := bookedCell(t, staff, pid); got != "" {
		t.Errorf("chưa đặt: %q, muốn trống", got)
	}
	a := webBooking(t, s, staff, pid, "10", "0")
	b := webBooking(t, s, staff, pid, "2,5", "0")
	if got := bookedCell(t, staff, pid); got != "12,5" {
		t.Errorf("hai đơn đặt: %q, muốn 12,5", got)
	}
	// Tách 4 cây sang Soạn hàng: vẫn 12,5; xe đi: vẫn (đang giao là chưa giao); giao xong 4: còn 8,5.
	u, now := chuUser(t, s), s.Now()
	line := lineOf(t, s, a)
	p := onlyPart(t, s, a, booking.ColOrder)
	prep, err := booking.Move(ctx, s.DB, u, now, p.ID, p.Version, booking.ColPrep, map[int64]*big.Rat{line: big.NewRat(4, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if got := bookedCell(t, staff, pid); got != "12,5" {
		t.Errorf("sau tách: %q", got)
	}
	car, tai, _ := setupFleet(t, s)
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
	if got := bookedCell(t, staff, pid); got != "12,5" {
		t.Errorf("đang giao: %q", got)
	}
	road := onlyPart(t, s, a, booking.ColRoad)
	if err := booking.Deliver(ctx, s.DB, u, now, road.ID, road.Version); err != nil {
		t.Fatal(err)
	}
	if got := bookedCell(t, staff, pid); got != "8,5" {
		t.Errorf("giao xong 4: %q, muốn 8,5", got)
	}
	// Bớt 1 cây chưa giao: 7,5.
	o := onlyPart(t, s, a, booking.ColOrder)
	if err := booking.Reduce(ctx, s.DB, u, now, o.ID, o.Version, booking.ReduceInput{Qty: map[int64]*big.Rat{line: big.NewRat(1, 1)}, Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	if got := bookedCell(t, staff, pid); got != "7,5" {
		t.Errorf("sau bớt: %q, muốn 7,5", got)
	}
	// Đặt theo đơn vị quy đổi (1 cây = 6 m): 3 m là 0,5 cây.
	var meter int64
	if err := s.DB.QueryRow(ctx, `SELECT pu.id FROM product_units pu JOIN units u ON u.id = pu.unit_id WHERE pu.product_id = $1 AND u.name = 'm'`, pid).Scan(&meter); err != nil {
		t.Fatal(err)
	}
	pm := int64(20000)
	if err := pricing.Set(ctx, s.DB, pricing.Op{User: u}, pid, []pricing.UnitPriceInput{{UnitID: 0, Price: i64(120000)}, {UnitID: meter, Price: &pm}}, nil); err != nil {
		t.Fatal(err)
	}
	m := webBookingUnit(t, s, staff, pid, meter, "3", "0")
	if got := bookedCell(t, staff, pid); got != "8" {
		t.Errorf("thêm 3 m: %q, muốn 8 (cây)", got)
	}
	// Bấm số: danh sách đơn đặt có món: mã, khách theo mã, số, cột đang ở; đơn đã giao hết phần không hiện phần đó.
	ba, _ := booking.Get(ctx, s.DB, a)
	bb, _ := booking.Get(ctx, s.DB, b)
	_, page = get(staff, "/products", url.Values{"q": {"SH-2X4-12"}})
	if !strings.Contains(page, fmt.Sprintf(`href="/products/%d/booked"`, pid)) {
		t.Error("ô Đang đặt không bấm được")
	}
	code, list := get(staff, fmt.Sprintf("/products/%d/booked", pid), nil)
	if code != http.StatusOK {
		t.Fatalf("danh sách đơn đặt: %d", code)
	}
	mustHave(t, "danh sách đơn đặt", list, ba.Code, bb.Code, ba.CustomerCode, "5 cây", "2,5 cây", "0,5 cây", "Đơn đặt", "Tổng 8 cây", "SH-2X4-12")
	if strings.Contains(list, "Giao xong") {
		t.Error("danh sách đơn đặt có phần đã giao")
	}
	// Khách không lấy cả hai đơn: trống.
	for _, id := range []int64{a, b, m} {
		bk, _ := booking.Get(ctx, s.DB, id)
		if err := booking.NoTake(ctx, s.DB, u, now, id, bk.Version, booking.NoTakeInput{Reason: "mua chỗ khác"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := bookedCell(t, staff, pid); got != "" {
		t.Errorf("hết đơn đặt: %q, muốn trống", got)
	}
	if code, _ := get(staff, "/products/987654/booked", nil); code != http.StatusNotFound {
		t.Errorf("hàng không có: %d", code)
	}
}

func i64(v int64) *int64 { return &v }
