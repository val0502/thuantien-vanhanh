package web

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/pricing"
	"thuantien/internal/purchasing"
	"thuantien/internal/sales"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 3 tiêu chí 3, 4, 5 [QT-01]: với mỗi quyền của FR-503, tài khoản thiếu
// đúng quyền đó (vai trò có mọi quyền khác) không thấy phần giao diện của nó; tài khoản có mọi quyền (không phải Giám
// đốc) thấy. Quyền chỉ chặn ở máy chủ (không có nút riêng) thì kiểm lệnh gửi thẳng.

// uiRow: page + marker: trang và đoạn HTML chỉ người có quyền thấy; call: lệnh gửi thẳng (thiếu quyền bị từ chối, đủ
// quyền làm được); pending: việc trong tasks.md sẽ làm giao diện của quyền này.
type uiRow struct {
	page, marker string
	hx           bool // mở page như htmx (khối chi tiết)
	call         func(t *testing.T, c *client) int
	pending      string
}

// roleWithout tạo vai trò có mọi quyền trừ skip (skip "" = đủ mọi quyền) và một tài khoản đăng nhập vai trò đó.
func roleWithout(t *testing.T, s *Server, name, username string, skip auth.Perm) *client {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := s.DB.QueryRow(ctx, `INSERT INTO roles (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, p := range auth.Perms {
		if p.Code == skip {
			continue
		}
		if _, err := s.DB.Exec(ctx, `INSERT INTO role_perms (role_id, perm) VALUES ($1, $2)`, id, string(p.Code)); err != nil {
			t.Fatal(err)
		}
	}
	return loginRole(t, s, username, auth.Role(name))
}

func TestQT3_GiaoDien_MoiQuyen(t *testing.T) {
	s, _, _ := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	chu := chuUser(t, s)
	pid := productID(t, s, "SH-2X4-12")
	price, floor := int64(120000), int64(100000)
	if err := pricing.Set(ctx, s.DB, pricing.Op{User: chu}, pid, []pricing.UnitPriceInput{{UnitID: 0, Price: &price, Floor: &floor}}, nil); err != nil {
		t.Fatal(err)
	}
	o := order10(t, s, 1000000)
	oldPrice := int64(100000)
	old, err := sales.Create(ctx, s.DB, chu, time.Now().AddDate(0, 0, -30), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("4"), Price: &oldPrice}}, Cash: 400000})
	if err != nil {
		t.Fatal(err)
	}
	sup, err := purchasing.CreateSupplier(ctx, s.DB, chu, time.Now(), purchasing.SupplierInput{Name: "Thép Miền Tây"})
	if err != nil {
		t.Fatal(err)
	}
	pn, err := purchasing.CreatePurchase(ctx, s.DB, chu, time.Now(), purchasing.Input{SupplierID: sup.ID, ReceivedOn: time.Now(),
		FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{{ProductID: pid, Qty: units.MustDecimal("5"), Amount: 500000}}})
	if err != nil {
		t.Fatal(err)
	}
	kk, err := stockcount.Start(ctx, s.DB, chu, time.Now(), stockcount.StartInput{ProductIDs: []int64{pid}})
	if err != nil {
		t.Fatal(err)
	}
	if err := stockcount.SetLine(ctx, s.DB, chu, kk.ID, kk.Lines[0].ID, stockcount.LineInput{Qty: big.NewRat(3, 1), Reason: "Mất"}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(ctx, s.DB, chu, time.Now(), kk.ID); err != nil {
		t.Fatal(err)
	}

	var emp int64
	if err := s.DB.QueryRow(ctx, `INSERT INTO employees (name, job_id) VALUES ('Lan', (SELECT id FROM jobs WHERE name = 'Thu ngân')) RETURNING id`).Scan(&emp); err != nil {
		t.Fatal(err)
	}
	rows := map[auth.Perm]uiRow{
		auth.PermView:             {page: "/account/password", marker: `href="/products"`},
		auth.PermEditCatalog:      {page: "/products", marker: `href="/products/new?kind=`},
		auth.PermAdmin:            {page: "/account/password", marker: `href="/settings/store"`},
		auth.PermSell:             {page: "/account/password", marker: `href="/sell"`},
		auth.PermEditPrice:        {page: fmt.Sprintf("/products/%d/row", pid), marker: `name="floor_price"`},
		auth.PermCancelSale:       {hx: true, page: fmt.Sprintf("/sales/%d", o.ID), marker: fmt.Sprintf(`action="/sales/%d/cancel"`, o.ID)},
		auth.PermManageCustomers:  {page: "/customers", marker: `href="/customers/import"`},
		auth.PermViewCost:         {page: "/products", marker: `value="cost"`}, // ô chọn cột; gửi thẳng cột: products_stock_test (FR-413)
		auth.PermPurchase:         {page: "/purchases", marker: `href="/purchases/new"`},
		auth.PermCancelPurchase:   {page: fmt.Sprintf("/purchases/%d", pn.ID), marker: "pnv-cancel"},
		auth.PermCount:            {page: "/counts", marker: "kk-new"},
		auth.PermApproveCount:     {page: fmt.Sprintf("/counts/%d", kk.ID), marker: fmt.Sprintf(`action="/counts/%d/approve"`, kk.ID)},
		auth.PermManageStaff:      {page: "/account/password", marker: `href="/settings/delivery"`},
		auth.PermManageAccess:     {page: "/account/password", marker: `href="/accounts"`},
		auth.PermViewStaffPrivate: {page: fmt.Sprintf("/staff/%d", emp), marker: `name="id_no"`},
		auth.PermViewAudit:        {page: "/account/password", marker: `href="/audit"`},
		auth.PermCashSlip:         {page: "/cash", marker: `href="/cash/slips/new?kind=out"`}, // nút lập phiếu (009 T6, 3.1)
		auth.PermManageCash:       {page: "/cash", marker: `name="from"`}, // chọn ngày, quỹ khác (009 câu chuyện 2.6)
		auth.PermViewDebts:        {page: "/sales", marker: `href="/debts"`}, // mục Công nợ (009 6.5)
		auth.PermViewReports:      {page: "/account/password", marker: `href="/reports/profit"`}, // mục Báo cáo (010 T1)
		// Bán dưới giá sàn: nháp của chính người đó có dòng 90.000 < sàn 100.000, thanh toán.
		auth.PermSellBelowFloor: {call: func(t *testing.T, c *client) int {
			d := newDraftWeb(t, c)
			c.do("POST", d+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}})
			c.do("POST", fmt.Sprintf("%s/lines/%d", d, draftOf(t, s, d).Lines[0].ID), url.Values{"qty": {"1"}, "price": {"90.000"}})
			return c.do("POST", d+"/pay", url.Values{"cash": {"90.000"}}).Code
		}},
		// Trả hàng quá hạn (đơn 30 ngày trước).
		auth.PermReturnAny: {call: func(t *testing.T, c *client) int {
			return c.do("POST", fmt.Sprintf("/sales/%d/returns", old.ID), url.Values{"line": {fmt.Sprint(old.Lines[0].ID)}, "qty": {"1"},
				"reason": {"khách xin"}, "refund_method": {"cash"}}).Code
		}},
	}
	for _, p := range auth.Perms {
		if _, ok := rows[p.Code]; !ok {
			t.Errorf("quyền %s (%s) chưa có dòng trong bảng test giao diện", p.Code, p.Name)
		}
	}
	full := roleWithout(t, s, "Đủ quyền", "du", "")
	for i, p := range auth.Perms {
		row, ok := rows[p.Code]
		if !ok {
			continue
		}
		t.Run(string(p.Code), func(t *testing.T) {
			if row.pending != "" {
				t.Skip("chưa có giao diện: " + row.pending)
			}
			lack := roleWithout(t, s, "Thiếu "+p.Name, fmt.Sprintf("thieu%d", i), p.Code)
			if row.call != nil {
				if code := row.call(t, lack); code != http.StatusForbidden && code != http.StatusUnprocessableEntity {
					t.Errorf("thiếu %s gửi thẳng: %d, muốn 403/422", p.Name, code)
				}
				if code := row.call(t, full); code >= 400 {
					t.Errorf("đủ quyền gửi thẳng: %d", code)
				}
				return
			}
			var hdr []string
			if row.hx {
				hdr = []string{"HX-Request", "true"}
			}
			code, body := get(full, row.page, nil, hdr...)
			if code != http.StatusOK || !strings.Contains(body, row.marker) {
				t.Errorf("đủ quyền mở %s: %d, phải thấy %s", row.page, code, row.marker)
			}
			code, body = get(lack, row.page, nil, hdr...)
			if code == http.StatusOK && strings.Contains(body, row.marker) {
				t.Errorf("thiếu %s mở %s vẫn thấy %s", p.Name, row.page, row.marker)
			}
		})
	}
}
