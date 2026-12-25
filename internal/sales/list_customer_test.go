package sales_test

import (
	"strings"
	"testing"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 4 tiêu chí 6 của specs/003-khach-hang: trang Đơn hàng có ô Khách, cột Khách (đặc tả 002 tiêu chí
// 9.12 hết ẩn). Ô Khách tìm theo mã, tên (không dấu), số điện thoại trên bản chép của đơn (lúc bán) [KH-01].

func TestKH4_6_LocTheoKhach(t *testing.T) {
	f := newFx(t)
	a, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", ConfirmPhone: true})
	if err != nil {
		t.Fatal(err)
	}
	b := f.cust("Chủ tiệm Bê", false)
	sell := func(cust int64) *sales.Order {
		price := int64(209000)
		return f.mustCreate(f.staff, sales.OrderInput{CustomerID: cust, Cash: price,
			Lines: []sales.LineInput{{ProductID: f.product("SH-3X6-12").ID, Qty: units.MustDecimal("1"), Price: &price}}})
	}
	oa, ob, ol := sell(a.ID), sell(b.ID), sell(0)
	// Đổi tên A sau khi bán: tìm theo tên lúc bán, không theo tên mới.
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, a.ID, customers.Input{Name: "Anh Tư", Phone: "0900 000 019"}); err != nil {
		t.Fatal(err)
	}
	all := sales.DocQuery{Kind: sales.KindAll, Time: sales.TimeAny}
	for _, c := range []struct{ q, want string }{
		{"chu nha", oa.Code},
		{"CHỦ NHÀ a", oa.Code},
		{"0900000019", oa.Code},
		{"0900 000 019", oa.Code},
		{a.Code, oa.Code},
		{strings.ToLower(b.Code), ob.Code},
		{"tiem", ob.Code},
		{"anh tu", ""}, // tên mới không có trên đơn đã bán
		{"chu", ob.Code + "," + oa.Code},
	} {
		q := all
		q.Cust = c.q
		if got := f.docCodes(q); got != c.want {
			t.Errorf("Khách %q: %q, muốn %q", c.q, got, c.want)
		}
	}
	// Không lọc: có cả đơn khách lẻ; dòng ghi mã, tên khách lúc bán; khách lẻ trống.
	l, err := sales.SearchDocs(f.ctx, f.tx, all, f.now)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]sales.DocRow{}
	for _, r := range l.Rows {
		seen[r.Code] = r
	}
	if r := seen[oa.Code]; r.CustomerCode != a.Code || r.CustomerName != "Chủ nhà A" {
		t.Errorf("dòng %s: khách %q %q", oa.Code, r.CustomerCode, r.CustomerName)
	}
	if r, ok := seen[ol.Code]; !ok || r.CustomerCode != "" || r.CustomerName != "" {
		t.Errorf("dòng khách lẻ %s: %+v", ol.Code, r)
	}
}
