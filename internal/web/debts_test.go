package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// specs/009-so-quy câu chuyện 6 [TC-01]: trang Công nợ: tab Khách (mỗi khách còn nợ một dòng: mã, tên, thầu, số đơn nợ,
// tổng, đơn cũ nhất và số ngày; dòng tổng; hết nợ thì không có; tìm; sắp theo đơn cũ nhất hoặc tổng nợ; "Thu nợ" mở
// trang khách); tab Nhà cung cấp ("Trả nợ" mở trang NCC); không có quyền Xem công nợ: không có mục menu, gửi tay 403.
func TestTC9_Web_CongNo(t *testing.T) {
	f := newSupFx(t)
	ctx := context.Background()
	f.s.Now = func() time.Time { return time.Date(2026, 12, 27, 10, 0, 0, 0, vnZone) }
	chu := chuUser(t, f.s)
	cust := func(name, phone string, thau bool) *customers.Customer {
		c, err := customers.Create(ctx, f.s.DB, chu, f.s.Now(), customers.Input{Name: name, Phone: phone, IsContractor: thau})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	order := func(c *customers.Customer, at time.Time, due, cash int64) *sales.Order {
		o, err := sales.Create(ctx, f.s.DB, chu, at, sales.OrderInput{CustomerID: c.ID, Cash: cash,
			Lines: []sales.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("1"), Price: &due}}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	a, b, paid := cust("Thầu Năm", "0900 000 111", true), cust("Chủ nhà Bảy", "0900 000 222", false), cust("Khách sòng phẳng", "0900 000 333", false)
	oldA := order(a, time.Date(2026, 10, 26, 9, 0, 0, 0, vnZone), 3000000, 1000000) // nợ 2.000.000, 62 ngày
	order(a, time.Date(2026, 12, 20, 9, 0, 0, 0, vnZone), 1500000, 0)
	order(b, time.Date(2026, 12, 24, 9, 0, 0, 0, vnZone), 9000000, 0)
	order(paid, time.Date(2026, 12, 24, 9, 0, 0, 0, vnZone), 500000, 500000)

	code, body := get(f.owner, "/debts", nil)
	if code != http.StatusOK {
		t.Fatalf("/debts: %d", code)
	}
	rowA := regexp.MustCompile(`(?s)<tr data-debtor="` + id64(a.ID) + `">.*?</tr>`).FindString(body)
	mustHave(t, "dòng khách A", rowA, a.Code, "Thầu Năm", "thầu", `<td class="num">2</td>`, "3.500.000", oldA.Code, "62 ngày",
		`href="/customers?xem=`+id64(a.ID)+`"`)
	mustHave(t, "tổng", body, "Tổng", "12.500.000")
	if strings.Contains(body, paid.Code) {
		t.Error("khách hết nợ không được có dòng")
	}
	if strings.Index(body, `data-debtor="`+id64(a.ID)+`"`) > strings.Index(body, `data-debtor="`+id64(b.ID)+`"`) {
		t.Error("mặc định: đơn nợ cũ nhất trước")
	}
	_, body = get(f.owner, "/debts", url.Values{"sort": {"total"}})
	if strings.Index(body, `data-debtor="`+id64(b.ID)+`"`) > strings.Index(body, `data-debtor="`+id64(a.ID)+`"`) {
		t.Error("sắp theo tổng nợ: lớn trước")
	}
	for _, q := range []string{"bảy", "000 222", b.Code} {
		_, body = get(f.owner, "/debts", url.Values{"q": {q}})
		if !strings.Contains(body, `data-debtor="`+id64(b.ID)+`"`) || strings.Contains(body, `data-debtor="`+id64(a.ID)+`"`) {
			t.Errorf("tìm %q", q)
		}
	}
	// Số khớp với trang Khách; "Thu nợ" mở khung khách có ô thu nợ.
	_, page := get(f.owner, "/customers/"+id64(a.ID), nil, "HX-Request", "true")
	mustHave(t, "khung khách", page, "3.500.000", `data-receipt-form`)

	code, body = get(f.owner, "/debts", url.Values{"tab": {"suppliers"}})
	if code != http.StatusOK {
		t.Fatalf("tab NCC: %d", code)
	}
	rowS := regexp.MustCompile(`(?s)<tr data-supplier-debt="` + id64(f.sup.ID) + `">.*?</tr>`).FindString(body)
	mustHave(t, "dòng NCC", rowS, f.sup.Code, "Thép Miền Tây", `<td class="num">2</td>`, "2.600.000", f.pn1.Code, `href="`+supPath(f.sup)+`"`, "Trả nợ")
	if strings.Contains(body, `data-supplier-debt="`+id64(f.gach.ID)+`"`) {
		t.Error("NCC không nợ không được có dòng")
	}

	_, body = get(f.owner, "/sales", nil)
	mustHave(t, "menu Công nợ", body, `href="/debts"`)
	thungan := loginRole(t, f.s, "thungan_no", "Thu ngân")
	_, body = get(thungan, "/sales", nil)
	if strings.Contains(body, `href="/debts"`) {
		t.Error("thu ngân (không có Xem công nợ) có mục Công nợ")
	}
	if code, _ := get(thungan, "/debts", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân mở /debts: %d", code)
	}
	if code, _ := get(f.manager, "/debts", nil); code != http.StatusOK {
		t.Errorf("quản lý mở /debts: %d", code)
	}
}
