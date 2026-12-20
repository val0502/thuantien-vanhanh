package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"thuantien/internal/pricing"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// SC-004 (contracts/man-hinh.md; R11): nhân viên gửi thẳng mọi yêu cầu ghi cần quyền chủ thì bị từ chối
// (403, hoặc 422 với đơn dưới giá sàn) và không có gì được ghi.
func TestSC004_GuiThang(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	pid := productID(t, s, "SH-2X4-12")
	price, floor := int64(120000), int64(100000)
	if err := pricing.Set(ctx, s.DB, pricing.Op{User: chuUser(t, s)}, pid,
		[]pricing.UnitPriceInput{{UnitID: 0, Price: &price, Floor: &floor}}, nil); err != nil {
		t.Fatal(err)
	}
	o := order10(t, s, 1000000)
	ownerDraft, err := sales.NewDraft(ctx, s.DB, chuUser(t, s), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Nháp của nhân viên có dòng bán dưới giá sàn (90.000 < 100.000).
	d := newDraftWeb(t, staff)
	staff.do("POST", d+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}})
	nd := draftOf(t, s, d)
	staff.do("POST", fmt.Sprintf("%s/lines/%d", d, nd.Lines[0].ID), url.Values{"qty": {"1"}, "price": {"90.000"}})

	snapshot := func() string {
		var v string
		if err := s.DB.QueryRow(ctx, `SELECT concat_ws('|',
			(SELECT count(*) FROM audit_log),
			(SELECT count(*) FROM sale_orders), (SELECT count(*) FROM sale_orders WHERE status = 'cancelled'),
			(SELECT count(*) FROM sale_returns), (SELECT count(*) FROM receipts),
			(SELECT string_agg(key || '=' || value::text, ',' ORDER BY key) FROM settings),
			(SELECT string_agg(concat_ws(':', product_id, product_unit_id, price, floor_price), ',' ORDER BY id) FROM price_list_items), (SELECT count(*) FROM products WHERE name = 'đổi tên'))`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := snapshot()

	line := fmt.Sprint(o.Lines[0].ID)
	for _, c := range []struct {
		path string
		form url.Values
		want int
	}{
		{fmt.Sprintf("/products/%d/prices", pid), url.Values{"unit": {"0"}, "price": {"1"}, "floor_price": {""}}, http.StatusForbidden},
		{"/settings/sales", url.Values{settings.KeyReturnWho: {settings.ReturnSellers}, settings.KeyStaffBelowFlr: {"true"}}, http.StatusForbidden},
		{fmt.Sprintf("/sales/%d/cancel", o.ID), url.Values{"reason": {"lập sai"}, "refund_method": {"cash"}}, http.StatusForbidden},
		{fmt.Sprintf("/sales/%d/returns", o.ID), url.Values{"line": {line}, "qty": {"1"}}, http.StatusForbidden},
		{fmt.Sprintf("/drafts/%d/lines", ownerDraft.ID), url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}}, http.StatusForbidden},
		{fmt.Sprintf("/drafts/%d/pay", ownerDraft.ID), url.Values{"cash": {"0"}}, http.StatusForbidden},
		{fmt.Sprintf("/drafts/%d/delete", ownerDraft.ID), nil, http.StatusForbidden},
		{d + "/pay", url.Values{"cash": {"90.000"}}, http.StatusUnprocessableEntity},
		{fmt.Sprintf("/products/%d", pid), url.Values{"name": {"đổi tên"}}, http.StatusForbidden},
	} {
		if rec := staff.do("POST", c.path, c.form); rec.Code != c.want {
			t.Errorf("nhân viên POST %s: %d, muốn %d", c.path, rec.Code, c.want)
		}
	}
	if after := snapshot(); after != before {
		t.Errorf("bị từ chối mà dữ liệu đổi:\ntrước %s\nsau   %s", before, after)
	}

	// Quá hạn khi thiết lập cho nhân viên trả: vẫn 403.
	if err := settings.Set(ctx, s.DB, chuUser(t, s), settings.KeyReturnWho, settings.ReturnSellers); err != nil {
		t.Fatal(err)
	}
	oldPrice := int64(100000)
	old, err := sales.Create(ctx, s.DB, chuUser(t, s), time.Now().AddDate(0, 0, -30), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("2"), Price: &oldPrice}}, Cash: 200000})
	if err != nil {
		t.Fatal(err)
	}
	before = snapshot()
	if rec := staff.do("POST", fmt.Sprintf("/sales/%d/returns", old.ID), url.Values{"line": {fmt.Sprint(old.Lines[0].ID)}, "qty": {"1"},
		"reason": {"khách xin"}}); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên trả quá hạn: %d, muốn 403", rec.Code)
	}
	if after := snapshot(); after != before {
		t.Errorf("trả quá hạn bị từ chối mà dữ liệu đổi")
	}
}
