package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// cashFx: máy chủ với giờ cố định 20/12/2026 18:00, một tài khoản VCB, một đơn tiền mặt và một đơn chuyển khoản hôm đó.
type cashFx struct {
	s              *Server
	owner, cashier *client
	acct           int64
	cashSale       *sales.Order
	now            time.Time
}

func newCashFx(t *testing.T) *cashFx {
	t.Helper()
	s, owner, cashier := newTestServer(t)
	loadSmall(t, s)
	now := time.Date(2026, 12, 20, 18, 0, 0, 0, vnZone)
	s.Now = func() time.Time { return now }
	a := addBank(t, s, "VCB", "000011112222", "VCB cửa hàng")
	pid := productID(t, s, "SH-2X4-12")
	sell := func(at time.Time, cash, transfer int64) *sales.Order {
		due := cash + transfer
		o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), at, sales.OrderInput{
			Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("1"), Price: &due}}, Cash: cash, Transfer: transfer})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	f := &cashFx{s: s, owner: owner, cashier: cashier, acct: a.ID, now: now}
	sell(time.Date(2026, 12, 19, 9, 0, 0, 0, vnZone), 200000, 0)
	f.cashSale = sell(time.Date(2026, 12, 20, 9, 0, 0, 0, vnZone), 1250000, 0)
	sell(time.Date(2026, 12, 20, 10, 0, 0, 0, vnZone), 0, 700000)
	return f
}

// specs/009-so-quy câu chuyện 2.1, 2.2, 2.5 [TC-01]: trang Sổ quỹ: thẻ mỗi quỹ và tổng; bảng tồn đầu, mỗi khoản (mã bấm
// được, loại, người, thu, chi, tồn sau), cộng, tồn cuối; bấm thẻ xem quỹ đó; lọc loại; ngày sai thì báo.
func TestTC9_Web_SoQuy(t *testing.T) {
	f := newCashFx(t)
	code, body := get(f.owner, "/cash", nil)
	if code != http.StatusOK {
		t.Fatalf("/cash: %d", code)
	}
	mustHave(t, "sổ tiền mặt hôm nay", body, `data-fund="cash"`, fmt.Sprintf(`data-fund="%d"`, f.acct), "VCB cửa hàng", "Tổng các quỹ",
		"1.450.000", "700.000", "2.150.000", // tồn tiền mặt, VCB, tổng
		"Tồn đầu", "200.000", fmt.Sprintf(`href="/sales/%d"`, f.cashSale.ID), f.cashSale.Code, "Bán hàng", "chu", "1.250.000", "Tồn cuối",
		"chưa có số dư đầu")
	if strings.Contains(body, "BH000003") {
		t.Error("sổ tiền mặt không được có đơn chuyển khoản")
	}
	_, body = get(f.owner, "/cash", url.Values{"fund": {fmt.Sprint(f.acct)}, "from": {"2026-12-20"}, "to": {"2026-12-20"}})
	if !strings.Contains(body, "BH000003") || strings.Contains(body, f.cashSale.Code+"<") {
		t.Errorf("sổ VCB:\n%s", body)
	}
	_, body = get(f.owner, "/cash", url.Values{"from": {"2026-12-19"}, "to": {"2026-12-20"}, "kind": {"sale"}})
	if !strings.Contains(body, "BH000001") || !strings.Contains(body, f.cashSale.Code) {
		t.Errorf("hai ngày, lọc bán hàng:\n%s", body)
	}
	for _, q := range []url.Values{{"from": {"2026-12-21"}, "to": {"2026-12-20"}}, {"from": {"2026-01-01"}, "to": {"2026-12-20"}}, {"from": {"abc"}}} {
		if code, body := get(f.owner, "/cash", q); code != http.StatusUnprocessableEntity || !strings.Contains(body, `role="alert"`) {
			t.Errorf("ngày sai %v: %d", q, code)
		}
	}
}

// 2.6, FR-913: thu ngân chỉ xem két tiền mặt hôm nay (không thẻ tài khoản, không chọn ngày); gửi tay quỹ khác, ngày khác:
// 403; người không có quyền Lập phiếu thu chi: không có mục Sổ quỹ, 403.
func TestTC9_Web_SoQuyQuyen(t *testing.T) {
	f := newCashFx(t)
	code, body := get(f.cashier, "/cash", nil)
	if code != http.StatusOK || !strings.Contains(body, f.cashSale.Code) || strings.Contains(body, fmt.Sprintf(`data-fund="%d"`, f.acct)) ||
		strings.Contains(body, `name="from"`) || strings.Contains(body, "Tổng các quỹ") {
		t.Errorf("thu ngân: %d\n%s", code, body)
	}
	if !strings.Contains(body, `href="/cash"`) {
		t.Error("thu ngân phải có mục Sổ quỹ ở thanh trên")
	}
	for _, q := range []url.Values{{"fund": {fmt.Sprint(f.acct)}}, {"from": {"2026-12-19"}, "to": {"2026-12-19"}}} {
		if code, _ := get(f.cashier, "/cash", q); code != http.StatusForbidden {
			t.Errorf("thu ngân xem %v: %d, muốn 403", q, code)
		}
	}
	kho := loginRole(t, f.s, "thukho_quy", auth.RoleStorekeeper)
	if code, _ := get(kho, "/cash", nil); code != http.StatusForbidden {
		t.Errorf("thủ kho: %d, muốn 403", code)
	}
	if _, body := get(kho, "/account/password", nil); strings.Contains(body, `href="/cash"`) {
		t.Error("thủ kho không được có mục Sổ quỹ")
	}
}

// 2.7, T4: Thiết lập, tab Sổ quỹ: chủ nhập, sửa số dư đầu mỗi quỹ (số tiền, tính từ ngày); thu ngân không nhập được.
func TestTC9_Web_SoDuDau(t *testing.T) {
	f := newCashFx(t)
	_, body := get(f.owner, "/settings/cash", nil)
	mustHave(t, "tab Sổ quỹ", body, `href="/settings/cash"`, "Số dư đầu", "Tiền mặt", "VCB cửa hàng", `action="/settings/cash/opening"`)
	rec := f.owner.do("POST", "/settings/cash/opening", url.Values{"fund": {"cash"}, "amount": {"10.000.000"}, "as_of": {"2026-12-20"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("nhập số dư đầu: %d %s", rec.Code, rec.Body.String())
	}
	list, err := cashbook.Openings(context.Background(), f.s.DB)
	if err != nil || len(list) != 1 || list[0].Amount != 10000000 || !list[0].AsOf.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, vnZone)) {
		t.Errorf("số dư đầu đã lưu: %+v %v", list, err)
	}
	if _, body := get(f.owner, "/cash", nil); !strings.Contains(body, "10.000.000") || strings.Contains(body, "data-no-opening") ||
		!strings.Contains(body, "11.250.000") {
		t.Errorf("sổ sau số dư đầu:\n%s", body)
	}
	if rec := f.owner.do("POST", "/settings/cash/opening", url.Values{"fund": {"cash"}, "amount": {"-5"}, "as_of": {"2026-12-20"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Số dư đầu") {
		t.Errorf("số âm: %d", rec.Code)
	}
	if rec := f.cashier.do("POST", "/settings/cash/opening", url.Values{"fund": {"cash"}, "amount": {"1"}, "as_of": {"2026-12-20"}}); rec.Code != http.StatusForbidden {
		t.Errorf("thu ngân nhập số dư đầu: %d", rec.Code)
	}
}
