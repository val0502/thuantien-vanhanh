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

// Câu chuyện 7 của specs/003-khach-hang: hóa đơn, phiếu đổi trả in có dòng khách (mã, tên, số điện thoại, địa
// chỉ lúc bán), không in thầu; khách lẻ "Khách lẻ"; sửa khách rồi in lại vẫn thông tin cũ (quyết định 13) [KH-01].

func TestKH7_InDongKhach(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1, Bình Mỹ"})
	th := newCustomer(t, s, customers.Input{Name: "Chủ thầu Ba", IsContractor: true, Phone: "0915 000 037"})
	price := int64(120000)
	sell := func(cust, thau int64) *sales.Order {
		o, err := sales.Create(ctx, s.DB, chuUser(t, s), time.Now(), sales.OrderInput{CustomerID: cust, ContractorID: thau, Cash: 2 * price,
			Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("2"), Price: &price}}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	o := sell(a.ID, th.ID)
	line := "Khách: " + a.Code + " Chủ nhà A · 0900 000 019 · Ấp 1, Bình Mỹ"
	_, body := get(staff, fmt.Sprintf("/sales/%d/print", o.ID), nil)
	if !strings.Contains(body, line) {
		t.Errorf("hóa đơn thiếu dòng khách %q", line)
	}
	if strings.Contains(body, "Chủ thầu Ba") || strings.Contains(body, th.Code) || strings.Contains(body, "Khách lẻ") {
		t.Error("hóa đơn in thầu, hoặc ghi khách lẻ cho đơn có khách")
	}
	// Sửa khách: in lại vẫn bản chép lúc bán.
	if _, err := customers.Update(ctx, s.DB, chuUser(t, s), time.Now(), a.ID, customers.Input{Name: "Anh Tư", Phone: "0911 111 111", Address: "Ấp 2"}); err != nil {
		t.Fatal(err)
	}
	if _, body := get(staff, fmt.Sprintf("/sales/%d/print?reprint=1", o.ID), nil); !strings.Contains(body, line) || strings.Contains(body, "Anh Tư") {
		t.Error("in lại sau khi sửa khách phải giữ thông tin lúc bán")
	}
	// Phiếu đổi trả của đơn có khách: cùng dòng khách lúc bán.
	r, err := sales.CreateReturn(ctx, s.DB, chuUser(t, s), time.Now(), o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}, RefundCash: price})
	if err != nil {
		t.Fatal(err)
	}
	if _, body := get(staff, fmt.Sprintf("/returns/%d/print", r.ID), nil); !strings.Contains(body, line) || strings.Contains(body, "Chủ thầu Ba") {
		t.Errorf("phiếu đổi trả thiếu dòng khách lúc bán")
	}
	// Khách lẻ: hóa đơn và phiếu đổi trả ghi "Khách lẻ".
	ol := sell(0, 0)
	if _, body := get(staff, fmt.Sprintf("/sales/%d/print", ol.ID), nil); !strings.Contains(body, "Khách: Khách lẻ") {
		t.Error("hóa đơn khách lẻ phải ghi Khách: Khách lẻ")
	}
	rl, err := sales.CreateReturn(ctx, s.DB, chuUser(t, s), time.Now(), ol.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: ol.Lines[0].ID, Qty: units.MustDecimal("1")}}, RefundCash: price})
	if err != nil {
		t.Fatal(err)
	}
	if _, body := get(staff, fmt.Sprintf("/returns/%d/print", rl.ID), nil); !strings.Contains(body, "Khách: Khách lẻ") {
		t.Error("phiếu đổi trả khách lẻ phải ghi Khách: Khách lẻ")
	}
}
