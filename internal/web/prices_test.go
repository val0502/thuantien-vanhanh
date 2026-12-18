package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/pricing"
)

// Câu chuyện 1 trên web (specs/002-ban-hang-tai-quay contracts/man-hinh.md "POST /products/{id}/prices",
// tab "Giá" trong dòng mở chi tiết).

func meterUnit(t *testing.T, s *Server, productID int64) int64 {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT pu.id FROM product_units pu JOIN units u ON u.id = pu.unit_id
		WHERE pu.product_id = $1 ORDER BY pu.position LIMIT 1`, productID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func priceForm(base, m int64, basePrice, baseFloor, mPrice, mFloor, allow string) url.Values {
	return url.Values{
		"unit":              {"0", strconv.FormatInt(m, 10)},
		"price":             {basePrice, mPrice},
		"floor_price":       {baseFloor, mFloor},
		"allow_below_floor": {allow},
	}
}

// Tiêu chí 1.3, 1.6: chủ sửa giá trong tab Giá; mọi người xem được tab, chỉ chủ thấy biểu mẫu.
func TestUS1_TabGia(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	m := meterUnit(t, s, id)
	path := fmt.Sprintf("/products/%d/prices", id)

	rec := owner.do("POST", path, priceForm(id, m, "209.000", "", "41000", "40.000", "1"))
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusOK {
		t.Fatalf("chủ sửa giá: %d %s", rec.Code, rec.Body.String())
	}
	ps, err := pricing.Get(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	if p := ps.Units[0].Price; p == nil || *p != 209000 || ps.Units[0].Floor != nil {
		t.Errorf("giá cây: %+v", ps.Units[0])
	}
	if u := ps.Units[1]; u.Price == nil || *u.Price != 41000 || u.Floor == nil || *u.Floor != 40000 {
		t.Errorf("giá m: %+v", u)
	}
	if !ps.AllowBelowFloor {
		t.Error("dấu cho bán dưới giá sàn chưa bật")
	}
	rows, err := audit.List(context.Background(), s.DB, audit.ProductUnitPrice, id)
	if err != nil || len(rows) != 3 {
		t.Errorf("nhật ký giá: %d dòng (%v), muốn 3 (giá cây, giá m, giá sàn m)", len(rows), err)
	}

	row := fmt.Sprintf("/products/%d/row", id)
	for name, c := range map[string]*client{"chủ": owner, "nhân viên": staff} {
		code, body := get(c, row, nil, hx...)
		if code != http.StatusOK {
			t.Fatalf("%s mở chi tiết: %d", name, code)
		}
		for _, want := range []string{`data-tab="prices"`, "209.000", "41.000", "40.000"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: tab Giá thiếu %q", name, want)
			}
		}
		form := strings.Contains(body, `hx-post="`+path+`"`)
		if form != (c == owner) {
			t.Errorf("%s: có biểu mẫu sửa giá = %v", name, form)
		}
	}
}

// Tiêu chí 1.4: nhân viên gửi thẳng địa chỉ sửa giá bị từ chối ở máy chủ.
func TestUS1_AC4_NhanVienGuiThangSuaGia(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	m := meterUnit(t, s, id)
	path := fmt.Sprintf("/products/%d/prices", id)
	for _, h := range [][]string{nil, hx} {
		if rec := staff.do("POST", path, priceForm(id, m, "1", "", "", "", "0"), h...); rec.Code != http.StatusForbidden {
			t.Errorf("nhân viên sửa giá (htmx %v): %d", h != nil, rec.Code)
		}
	}
	ps, _ := pricing.Get(context.Background(), s.DB, id)
	if ps.Units[0].Price != nil {
		t.Error("giá bị đổi")
	}
}

// Tiêu chí 1.5: giá sàn lớn hơn giá lẻ: báo lỗi nêu hai số, không ghi gì, giữ chữ đã gõ.
func TestUS1_AC5_GiaSanLonHonGiaLeTrenWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	m := meterUnit(t, s, id)
	rec := owner.do("POST", fmt.Sprintf("/products/%d/prices", id), priceForm(id, m, "209.000", "210.000", "", "", "0"), hx...)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "210.000") || !strings.Contains(body, "209.000") {
		t.Fatalf("giá sàn > giá lẻ: %d %s", rec.Code, body)
	}
	for _, bad := range []url.Values{
		priceForm(id, m, "1500,5", "", "", "", "0"),
		priceForm(id, m, "-1", "", "", "", "0"),
		priceForm(id, m, "abc", "", "", "", "0"),
	} {
		if rec := owner.do("POST", fmt.Sprintf("/products/%d/prices", id), bad, hx...); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("giá %q: %d", bad.Get("price"), rec.Code)
		}
	}
	ps, _ := pricing.Get(context.Background(), s.DB, id)
	if ps.Units[0].Price != nil {
		t.Error("giá bị ghi dù có lỗi")
	}
}
