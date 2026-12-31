package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Câu chuyện 10 của specs/003-khach-hang trên tab đổi trả (quyết định 19, 20): khung tiền có hai dòng còn thiếu;
// khách lẻ trả thiếu thì nút Lưu mờ, máy chủ chặn [KH-01].

var saveOff = regexp.MustCompile(`data-ret-save[^>]*disabled`)

// moneyRow đọc số của dòng khung tiền có nhãn label.
func moneyRow(body, label string) string {
	m := regexp.MustCompile(`<span>` + regexp.QuoteMeta(label) + `</span><b[^>]*>([^<]*)</b>`).FindStringSubmatch(body)
	if m == nil {
		return "(không có)"
	}
	return m[1]
}

func TestKH10_Web_DoiTraHaiBen(t *testing.T) {
	s, owner, _, _ := draftWithPrice(t)
	order10Clock(s)
	retail := order10(t, s, 1000000) // 10 cây × 100.000, trả đủ
	withCust := order10For(t, s, 1000000, newCustomer(t, s, customers.Input{Name: "Khách đổi hàng", Phone: "0915 000 039"}).ID)
	// Trả 2 cây (200.000), lấy 5 cây 100.000 (500.000): khách trả thêm 300.000.
	form := func(o *sales.Order, cash string) url.Values {
		return url.Values{"line": {fmt.Sprint(o.Lines[0].ID)}, "qty": {"2"}, "cash": {cash}, "new_code": {"SH-2X4-12"},
			"new_unit": {""}, "new_qty": {"5"}, "new_price": {"100.000"}}
	}
	preview := func(o *sales.Order, cash string) string {
		rec := owner.do("POST", fmt.Sprintf("/sell/return?order=%d", o.ID), form(o, cash), hxReq, "true")
		if rec.Code != http.StatusOK {
			t.Fatalf("xem trước: %d", rec.Code)
		}
		return rec.Body.String()
	}
	const msg = "Khách lẻ phải trả đủ 300.000 mới lưu được phiếu đổi trả"

	body := preview(retail, "100.000")
	if got := moneyRow(body, "Khách còn thiếu cửa hàng") + " / " + moneyRow(body, "Cửa hàng còn thiếu khách"); got != "200.000 / 0" {
		t.Errorf("khách lẻ trả 100.000: hai bên còn thiếu %s, muốn 200.000 / 0", got)
	}
	if !strings.Contains(body, msg) || !saveOff.MatchString(body) || strings.Contains(body, "ghi nợ đơn gốc") {
		t.Errorf("khách lẻ trả thiếu: thiếu lời báo / nút Lưu chưa mờ / còn gợi ý ghi nợ")
	}
	if body := preview(retail, "300.000"); strings.Contains(body, msg) || saveOff.MatchString(body) ||
		moneyRow(body, "Khách còn thiếu cửa hàng") != "0" {
		t.Errorf("khách lẻ trả đủ: vẫn bị chặn")
	}
	// Có khách: trả thiếu vẫn lưu được, gợi ý ghi nợ còn.
	body = preview(withCust, "")
	if strings.Contains(body, "Khách lẻ phải trả đủ") || saveOff.MatchString(body) || !strings.Contains(body, "ghi nợ đơn gốc") ||
		moneyRow(body, "Khách còn thiếu cửa hàng") != "300.000" {
		t.Errorf("có khách trả thiếu: bị chặn hoặc thiếu số còn thiếu")
	}
	// Chỉ trả hàng: cửa hàng còn thiếu khách số hoàn.
	rec := owner.do("POST", fmt.Sprintf("/sell/return?order=%d", retail.ID),
		url.Values{"line": {fmt.Sprint(retail.Lines[0].ID)}, "qty": {"2"}}, hxReq, "true")
	if b := rec.Body.String(); moneyRow(b, "Cửa hàng còn thiếu khách") != "200.000" || moneyRow(b, "Khách còn thiếu cửa hàng") != "0" {
		t.Errorf("chỉ trả hàng: %s / %s", moneyRow(b, "Khách còn thiếu cửa hàng"), moneyRow(b, "Cửa hàng còn thiếu khách"))
	}
	// Máy chủ chặn khi gửi thẳng (client cũ, bỏ qua nút mờ).
	rec = owner.do("POST", fmt.Sprintf("/sales/%d/returns", retail.ID), form(retail, "100.000"), hxReq, "true")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), msg) {
		t.Errorf("lưu khách lẻ trả thiếu: %d", rec.Code)
	}
	if o, _ := sales.Get(context.Background(), s.DB, retail.ID); len(o.Returns) != 0 || o.Debt != 0 {
		t.Errorf("bị chặn mà vẫn ghi: %d phiếu, nợ %d", len(o.Returns), o.Debt)
	}
}
