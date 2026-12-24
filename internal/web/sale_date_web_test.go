package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/sales"
)

// Câu chuyện 9 của specs/003-khach-hang trên web: ô Ngày bán ở màn bán hàng, khung xem trước, xem đơn, lọc
// "Đơn lùi ngày" ở trang Đơn hàng, thiết lập số ngày (tiêu chí 9.1–9.7; giao-dien.md "Ô Ngày bán") [BH-01].

func TestKH9_Web_NgayBan(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	now := time.Date(2026, 12, 18, 9, 30, 0, 0, vnZone)
	s.Now = func() time.Time { return now }
	path, id := draftWithLine(t, s, staff, pid)

	// 9.1: mặc định hôm nay, màu thường, giới hạn 30 ngày.
	body := staff.do("GET", fmt.Sprintf("/sell/draft/%d", id), nil, hxSell...).Body.String()
	for _, want := range []string{`data-sale-date`, `name="day"`, `value="2026-12-18"`, `min="2026-11-18"`, `max="2026-12-18"`,
		`action="` + path + `/sale-date"`} {
		if !strings.Contains(body, want) {
			t.Errorf("ô Ngày bán thiếu %q", want)
		}
	}
	if strings.Contains(body, "sale-date back") || strings.Contains(body, "Đơn ngày") {
		t.Error("hôm nay mà ô Ngày bán đã báo lùi ngày")
	}

	// Ngoài giới hạn, sai dạng: 422, nháp không đổi.
	for day, msg := range map[string]string{"2026-12-19": "Ngày bán phải từ 18/11/2026 tới hôm nay",
		"2026-11-17": "Ngày bán phải từ 18/11/2026 tới hôm nay", "18/12": "Ngày bán không hợp lệ"} {
		rec := staff.do("POST", path+"/sale-date", url.Values{"day": {day}}, hxSell...)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), msg) {
			t.Errorf("ngày %s: %d, muốn 422 %q", day, rec.Code, msg)
		}
	}
	if d := draftOf(t, s, path); !d.SaleDate.IsZero() {
		t.Errorf("ngày sai mà nháp đổi: %v", d.SaleDate)
	}

	// 9.3: chọn 14/12: ô cam, ghi "Đơn ngày 14/12"; xem trước ghi theo.
	rec := staff.do("POST", path+"/sale-date", url.Values{"day": {"2026-12-14"}}, hxSell...)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "sale-date back") || !strings.Contains(body, `value="2026-12-14"`) ||
		!strings.Contains(body, "Đơn ngày 14/12") {
		t.Errorf("chọn 14/12: %d %s", rec.Code, body)
	}
	if d := draftOf(t, s, path); !d.SaleDate.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, vnZone)) {
		t.Errorf("nháp giữ %v", d.SaleDate)
	}
	if body := staff.do("POST", path+"/preview", url.Values{"cash": {"120.000"}}, hxSell...).Body.String(); !strings.Contains(body, "Đơn ngày 14/12") {
		t.Errorf("xem trước thiếu ngày bán: %s", body)
	}
	// Người khác (không phải người lập, không phải chủ) không đổi được ngày của nháp.
	if rec := otherStaff(t, s).do("POST", path+"/sale-date", url.Values{"day": {"2026-12-15"}}, hxSell...); rec.Code == http.StatusOK {
		t.Errorf("nhân viên khác đổi ngày nháp: %d", rec.Code)
	}

	// 9.2: thanh toán; xem đơn ghi "Bán 14/12/2026, nhập 09:30 18/12/2026 bởi thungan".
	rev := draftOf(t, s, path).Revision
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}, "revision": {fmt.Sprint(rev)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("thanh toán: %d %s", rec.Code, rec.Body.String())
	}
	o, err := sales.Get(t.Context(), s.DB, *draftOf(t, s, path).OrderID)
	if err != nil {
		t.Fatal(err)
	}
	if body := owner.do("GET", fmt.Sprintf("/sales/%d", o.ID), nil, "HX-Request", "true").Body.String(); !strings.Contains(body, "Bán 14/12/2026, nhập 09:30 18/12/2026 bởi thungan") {
		t.Errorf("xem đơn lùi ngày thiếu dòng bán/nhập: %s", body)
	}

	// 9.6: lọc Đơn lùi ngày ở trang Đơn hàng (mọi thời gian); đơn thường không ra.
	p2, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", p2+"/pay", url.Values{"cash": {"120.000"}, "revision": {fmt.Sprint(draftOf(t, s, p2).Revision)}}, hxSell...)
	normal := *draftOf(t, s, p2).OrderID
	nc, _ := sales.Get(t.Context(), s.DB, normal)
	body = owner.do("GET", "/sales?f=1&time=any&lui=1&kind=sale", nil).Body.String()
	if !strings.Contains(body, o.Code) || strings.Contains(body, nc.Code) || !strings.Contains(body, `name="lui"`) {
		t.Errorf("lọc lùi ngày: có %s %v, có %s %v", o.Code, strings.Contains(body, o.Code), nc.Code, strings.Contains(body, nc.Code))
	}
	if body := owner.do("GET", "/sales?f=1&time=any&kind=sale", nil).Body.String(); !strings.Contains(body, nc.Code) || !strings.Contains(body, o.Code) {
		t.Error("không lọc mà thiếu đơn")
	}

	// 9.7: thiết lập có số ngày được lùi; 0 thì ô chọn chỉ còn hôm nay.
	if body := owner.do("GET", "/settings/sales", nil).Body.String(); !strings.Contains(body, "Số ngày được lùi ngày bán") {
		t.Error("trang thiết lập thiếu số ngày được lùi ngày bán")
	}
	setSetting(t, s, "sales.backdate_days", "0")
	_, id3 := draftWithLine(t, s, staff, pid)
	if body := staff.do("GET", fmt.Sprintf("/sell/draft/%d", id3), nil, hxSell...).Body.String(); !strings.Contains(body, `min="2026-12-18"`) {
		t.Errorf("0 ngày: ô chọn vẫn cho lùi")
	}
}
