package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 4 tiêu chí 6 của specs/003-khach-hang trên web: trang Đơn hàng có ô Khách (khung ☰), cột Khách;
// khung chi tiết đơn ghi khách, thầu (đặc tả 002 tiêu chí 9.12 hết ẩn) [KH-01].

func TestKH4_6_Web_DonHangCoKhach(t *testing.T) {
	s, owner, _, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	th := newCustomer(t, s, customers.Input{Name: "Chủ thầu Ba", IsContractor: true, Phone: "0915 000 040"})
	sell := func(cust, thau int64) *sales.Order {
		price := int64(120000)
		o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Now(), sales.OrderInput{CustomerID: cust, ContractorID: thau,
			Cash: price, Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("1"), Price: &price}}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	oa, ol := sell(a.ID, th.ID), sell(0, 0)

	body := owner.do("GET", "/sales?f=1&time=any&kind=sale", nil).Body.String()
	for _, want := range []string{"<th>Khách</th>", a.Code + "</span> Chủ nhà A", "Khách lẻ", `name="cust"`} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Đơn hàng thiếu %q", want)
		}
	}
	// Ô Khách: tìm theo tên không dấu, số điện thoại; có nhãn để bỏ.
	for _, q := range []string{"chu+nha", "0900000019"} {
		body = owner.do("GET", "/sales?f=1&time=any&kind=sale&cust="+q, nil).Body.String()
		if !strings.Contains(body, oa.Code) || strings.Contains(body, ol.Code) || !strings.Contains(body, `data-chip-x="cust"`) {
			t.Errorf("lọc khách %q: có %s %v, có %s %v", q, oa.Code, strings.Contains(body, oa.Code), ol.Code, strings.Contains(body, ol.Code))
		}
	}
	// Khung chi tiết: khách lúc bán (mã, tên, số, địa chỉ), thầu; khách lẻ ghi "Khách lẻ".
	body = owner.do("GET", fmt.Sprintf("/sales/%d", oa.ID), nil, hxSell...).Body.String()
	if !strings.Contains(body, "Khách: <b>"+a.Code+"</b> Chủ nhà A · 0900 000 019 · Ấp 1 · Thầu: <b>"+th.Code+"</b> Chủ thầu Ba") {
		t.Errorf("khung chi tiết thiếu khách, thầu: %s", body)
	}
	if body := owner.do("GET", fmt.Sprintf("/sales/%d", ol.ID), nil, hxSell...).Body.String(); !strings.Contains(body, "Khách: Khách lẻ") {
		t.Error("khung chi tiết khách lẻ phải ghi Khách lẻ")
	}
	// Link "các đơn khác" ở khung chi tiết khách mở đúng bộ lọc.
	if body := owner.do("GET", fmt.Sprintf("/customers/%d", a.ID), nil, hxSell...).Body.String(); !strings.Contains(body, "/sales?cust="+a.Code) {
		t.Error("khung chi tiết khách thiếu link sang trang Đơn hàng lọc theo khách")
	}
}
