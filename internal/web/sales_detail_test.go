package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// T105: khung chi tiết đơn trên trang Đơn hàng (tiêu chí 9.13, 9.14) và địa chỉ trang tạm cũ chuyển về màn
// hình mới (FR-087, sửa 23/12/2026) [BH-02].

const hxReq = "HX-Request"

// detailOrder: đơn 2 dòng (một dòng có ghi chú, giảm giá), trả tiền mặt và chuyển khoản, còn nợ 100.000.
func detailOrder(t *testing.T, s *Server) *sales.Order {
	t.Helper()
	p1 := int64(200000)
	disc := int64(10000)
	// Giá lẻ 150.000 cho TON-HS-PHANG-4D (danh mục nhỏ chưa có giá) để dòng 2 giảm 10.000 trên giá lẻ.
	if _, err := s.DB.Exec(context.Background(), `INSERT INTO price_list_items (price_list_id, product_id, price)
		SELECT id, $1, 150000 FROM price_lists WHERE code = 'retail'
		ON CONFLICT (price_list_id, product_id, COALESCE(product_unit_id, 0)) DO UPDATE SET price = 150000`, productID(t, s, "TON-HS-PHANG-4D")); err != nil {
		t.Fatal(err)
	}
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Date(2026, 12, 16, 9, 5, 0, 0, vnZone), sales.OrderInput{
		Lines: []sales.LineInput{
			{ProductID: productID(t, s, "SH-2X4-12"), Qty: units.MustDecimal("2"), Price: &p1, Note: "cắt đôi"},
			{ProductID: productID(t, s, "TON-HS-PHANG-4D"), Qty: units.MustDecimal("1"), Disc: &disc}},
		Cash: 300000, Transfer: 100000})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestUS9_KhungChiTietDon(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	o := detailOrder(t, s)
	path := fmt.Sprintf("/sales/%d", o.ID)
	// Thu nợ một phần, lập phiếu đổi trả 1 cây SH-2X4-12 (trừ nợ).
	if rec := staff.do("POST", path+"/receipts", url.Values{"method": {"transfer"}, "amount": {"40.000"}, "back": {"orders"}}, hxReq, "true"); rec.Code != http.StatusOK {
		t.Fatalf("thu nợ từ khung: %d %s", rec.Code, rec.Body.String())
	}
	ret, err := sales.CreateReturn(context.Background(), s.DB, chuUser(t, s), time.Date(2026, 12, 17, 10, 0, 0, 0, vnZone), o.ID,
		sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}, Reason: "dư hàng"})
	if err != nil {
		t.Fatal(err)
	}

	// 9.13: mảnh khung đủ các phần.
	code, body := get(owner, path, nil, hxReq, "true")
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("GET %s (HX): %d, muốn 200 và chỉ mảnh", path, code)
	}
	for _, want := range []string{`data-detail="sale-` + fmt.Sprint(o.ID) + `"`, o.Code, "16/12/2026 09:05", "chu", "Hoàn thành",
		"SH-2X4-12", "TON-HS-PHANG-4D", "cắt đôi", "200.000", "400.000", "10.000", money.Format(o.Lines[1].Amount), "đã trả 1",
		"Khách cần trả", money.Format(o.AmountDue), "Tiền mặt", "300.000", "Chuyển khoản", "100.000",
		"TN000001", "40.000", ret.Code, "17/12/2026 10:00", "Nhật ký"} {
		if !strings.Contains(body, want) {
			t.Errorf("khung chi tiết thiếu %q", want)
		}
	}
	got, _ := sales.Get(context.Background(), s.DB, o.ID)
	if !strings.Contains(body, "Còn nợ") || !strings.Contains(body, money.Format(got.Debt)) {
		t.Errorf("khung thiếu Còn nợ %s", money.Format(got.Debt))
	}
	if !strings.Contains(body, fmt.Sprintf(`data-xem="return-%d"`, ret.ID)) {
		t.Error("phiếu đổi trả trong khung không bấm sang khung phiếu được")
	}

	// 9.14: nút theo quyền. Chủ: In lại, Đổi trả mở tab mới, Hủy mờ (đã có phiếu đổi trả). Phiếu đổi trả đã
	// trừ hết nợ: không có Thu nợ.
	if got.Debt != 0 || strings.Contains(body, `data-detail-act="debt"`) {
		t.Errorf("đơn hết nợ (nợ %d) mà có Thu nợ, hoặc dữ liệu thử sai", got.Debt)
	}
	for _, want := range []string{`href="` + path + `/print?reprint=1"`,
		`href="/sell?mo=return-` + fmt.Sprint(o.ID) + `" target="_blank"`, `title="Đơn đã có phiếu đổi trả: không hủy được"`} {
		if !strings.Contains(body, want) {
			t.Errorf("khung (chủ) thiếu %q", want)
		}
	}
	if strings.Contains(body, `data-detail-act="cancel"`) {
		t.Error("đơn đã có phiếu đổi trả mà Hủy bấm được")
	}
	if strings.Contains(body, "Sửa đơn") {
		t.Error(`"Sửa đơn" chưa có ở bản này`)
	}
	_, body = get(staff, path, nil, hxReq, "true")
	if strings.Contains(body, "Hủy đơn") {
		t.Error("nhân viên thấy nút Hủy đơn")
	}

	// Đơn hết nợ, chưa đổi trả: không có Thu nợ, chủ có Hủy bấm được.
	owe := debtOrder(t, s, time.Date(2026, 12, 18, 7, 0, 0, 0, vnZone), 500000, 100000)
	if _, body := get(staff, fmt.Sprintf("/sales/%d", owe.ID), nil, hxReq, "true"); !strings.Contains(body, `data-detail-act="debt"`) || !strings.Contains(body, `data-detail-form="debt"`) {
		t.Error("đơn còn nợ: thiếu Thu nợ")
	}
	paid := debtOrder(t, s, time.Date(2026, 12, 18, 8, 0, 0, 0, vnZone), 200000, 200000)
	_, body = get(owner, fmt.Sprintf("/sales/%d", paid.ID), nil, hxReq, "true")
	if strings.Contains(body, `data-detail-act="debt"`) || !strings.Contains(body, `data-detail-act="cancel"`) {
		t.Errorf("đơn hết nợ: Thu nợ phải ẩn, Hủy phải bấm được")
	}

	// Không HX: chuyển về trang Đơn hàng mở sẵn khung; mã không có: 404.
	if rec := owner.do("GET", path, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != fmt.Sprintf("/sales?xem=sale-%d", o.ID) {
		t.Errorf("GET %s không HX: %d %s", path, rec.Code, rec.Header().Get("Location"))
	}
	for _, p := range []string{"/sales/987654321", "/returns/987654321", "/sales/abc"} {
		if code, _ := get(owner, p, nil, hxReq, "true"); code != http.StatusNotFound {
			t.Errorf("GET %s (HX): %d, muốn 404", p, code)
		}
		if rec := owner.do("GET", p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, muốn 404 (không chuyển tới khung không có)", p, rec.Code)
		}
	}

	// Khung phiếu đổi trả: dòng trả, tiền, trừ nợ, lý do, đơn gốc bấm được; nút In.
	rp := fmt.Sprintf("/returns/%d", ret.ID)
	code, body = get(staff, rp, nil, hxReq, "true")
	if code != http.StatusOK {
		t.Fatalf("GET %s (HX): %d", rp, code)
	}
	for _, want := range []string{`data-detail="return-` + fmt.Sprint(ret.ID) + `"`, ret.Code, "17/12/2026 10:00", "SH-2X4-12",
		money.Format(ret.RefundTotal), "Trừ nợ", money.Format(ret.AppliedToDebt), "dư hàng",
		fmt.Sprintf(`data-xem="sale-%d"`, o.ID), `href="` + rp + `/print"`} {
		if !strings.Contains(body, want) {
			t.Errorf("khung phiếu đổi trả thiếu %q", want)
		}
	}
	if rec := staff.do("GET", rp, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != fmt.Sprintf("/sales?xem=return-%d", ret.ID) {
		t.Errorf("GET %s không HX: %d %s", rp, rec.Code, rec.Header().Get("Location"))
	}

	// Trang Đơn hàng có xem=: mở sẵn khung đó (mảnh khung có trong trang).
	code, body = get(staff, "/sales", url.Values{"xem": {fmt.Sprintf("sale-%d", o.ID)}})
	if code != http.StatusOK || !strings.Contains(body, `data-detail="sale-`+fmt.Sprint(o.ID)+`"`) {
		t.Errorf("/sales?xem=: %d, khung chưa mở sẵn", code)
	}
	for _, x := range []string{"sale-987654321", "abc", "sale-", "draft-1"} {
		if code, body := get(staff, "/sales", url.Values{"xem": {x}}); code != http.StatusOK || strings.Contains(body, `data-detail="`) {
			t.Errorf("/sales?xem=%s: %d; phải mở trang bình thường, không khung", x, code)
		}
	}
}

// 9.14: Thu nợ, Hủy từ khung (back=orders): lưu xong trả lại mảnh khung có lời báo; lỗi nhập 422 trên mảnh
// khung kèm lời báo, không ghi gì.
func TestUS9_KhungChiTiet_ThuNoHuy(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	path := fmt.Sprintf("/sales/%d", o.ID)
	orders := url.Values{"back": {"orders"}}
	with := func(v url.Values) url.Values {
		out := url.Values{}
		for k, x := range orders {
			out[k] = x
		}
		for k, x := range v {
			out[k] = x
		}
		return out
	}

	rec := staff.do("POST", path+"/receipts", with(url.Values{"method": {"cash"}, "amount": {"400.001"}}), hxReq, "true")
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, `data-detail="sale-`) || !strings.Contains(b, "400.001") {
		t.Errorf("thu quá nợ: %d; muốn 422 trên mảnh khung có lời báo", rec.Code)
	}
	rec = staff.do("POST", path+"/receipts", with(url.Values{"method": {"cash"}, "amount": {"150.000"}}), hxReq, "true")
	if b := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(b, `data-detail="sale-`) || !strings.Contains(b, "Đã lập phiếu thu") || !strings.Contains(b, "250.000") {
		t.Errorf("thu nợ: %d; muốn mảnh khung, lời báo, còn nợ 250.000", rec.Code)
	}

	rec = owner.do("POST", path+"/cancel", with(url.Values{"reason": {" "}, "refund_method": {"cash"}}), hxReq, "true")
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, `data-detail="sale-`) || !strings.Contains(b, "phải ghi lý do") {
		t.Errorf("hủy thiếu lý do: %d; muốn 422 trên mảnh khung", rec.Code)
	}
	if got, _ := sales.Get(context.Background(), s.DB, o.ID); got.Status != sales.StatusCompleted {
		t.Error("hủy bị từ chối mà đơn đổi trạng thái")
	}
	rec = owner.do("POST", path+"/cancel", with(url.Values{"reason": {"lập sai"}, "refund_method": {"cash"}}), hxReq, "true")
	b := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(b, "Đã hủy đơn") || !strings.Contains(b, "lập sai") {
		t.Errorf("hủy: %d; muốn mảnh khung có Đã hủy, lý do", rec.Code)
	}
	for _, w := range []string{"Đã hủy", "250.000", "chu"} { // tiền hoàn = đã thu 100.000 + 150.000
		if !strings.Contains(b, w) {
			t.Errorf("khung đơn hủy thiếu %q", w)
		}
	}
	if strings.Contains(b, `data-detail-act=`) || strings.Contains(b, "/sell?mo=return-") {
		t.Error("đơn đã hủy vẫn có Thu nợ, Hủy hoặc Đổi trả")
	}
	if rec := staff.do("POST", path+"/cancel", with(url.Values{"reason": {"x"}, "refund_method": {"cash"}}), hxReq, "true"); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên hủy từ khung: %d, muốn 403", rec.Code)
	}
}

// FR-087: địa chỉ trang tạm cũ chuyển về màn hình mới; trang in giữ nguyên.
func TestFR087_TrangTamChuyenVe(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	dr, err := sales.NewDraft(context.Background(), s.DB, chuUser(t, s), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d := dr.ID
	for _, c := range []struct{ path, to string }{
		{"/drafts", "/sell"},
		{fmt.Sprintf("/drafts/%d", d), fmt.Sprintf("/sell?mo=draft-%d", d)},
		{fmt.Sprintf("/sales/%d/return", o.ID), fmt.Sprintf("/sell?mo=return-%d", o.ID)},
	} {
		if rec := staff.do("GET", c.path, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != c.to {
			t.Errorf("GET %s: %d %s, muốn 303 %s", c.path, rec.Code, rec.Header().Get("Location"), c.to)
		}
	}
	for _, p := range []string{fmt.Sprintf("/drafts/%d/print", d), fmt.Sprintf("/sales/%d/print", o.ID)} {
		if code, _ := get(owner, p, nil); code != http.StatusOK {
			t.Errorf("trang in %s: %d, muốn 200", p, code)
		}
	}
	// Không còn trang tạm nào trả HTML trang đầy đủ của trang soạn nháp, trả hàng cũ.
	for _, p := range []string{"/drafts", fmt.Sprintf("/drafts/%d", d), fmt.Sprintf("/sales/%d/return", o.ID)} {
		if rec := staff.do("GET", p, nil); regexp.MustCompile(`<form[^>]+/lines"`).MatchString(rec.Body.String()) {
			t.Errorf("%s còn trang tạm", p)
		}
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/drafts", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}
