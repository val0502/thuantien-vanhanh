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
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 2, 3 của specs/004-giao-hang trên web (contracts/man-hinh.md): trang Chờ giao, bước, gán người,
// Xe thu, liên ký [GH-02, GH-04].

// shipSale: staff bán 1 cây SH-2X4-12 (120.000) cho khách cust (0 = khách lẻ) có giao method, trả cash; trả mã
// đơn, id chuyến.
func shipSale(t *testing.T, s *Server, staff *client, pid, cust int64, method string, cash string) (int64, int64) {
	t.Helper()
	path, _ := draftWithLine(t, s, staff, pid)
	if cust != 0 {
		staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(cust)}}, hxSell...)
	}
	f := shipForm(method, "Ấp 3, gần cầu sắt", "0900 000 077")
	if method == "outside" {
		f.Set("carrier", "Chú Bảy")
	}
	if rec := staff.do("POST", path+"/shipping", f, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("ô giao: %d", rec.Code)
	}
	order := legacyPayWeb(t, s, path, cash) // đơn giao kiểu 0.5.0 (005 FR-317)
	var trip int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM delivery_trips WHERE order_id = $1`, order).Scan(&trip); err != nil {
		t.Fatal(err)
	}
	return order, trip
}

func setupFleet(t *testing.T, s *Server) (car, tai, hau int64) {
	t.Helper()
	ctx, u := context.Background(), chuUser(t, s)
	v, err := delivery.CreateVehicle(ctx, s.DB, u, delivery.VehicleInput{Plate: "67C-123.45", Name: "Xe tải nhỏ", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	a, err := delivery.CreateCourier(ctx, s.DB, u, delivery.CourierInput{Name: "Tài", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := delivery.CreateCourier(ctx, s.DB, u, delivery.CourierInput{Name: "Hậu", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	return v.ID, a.ID, b.ID
}

func TestGH2_Web_TrangChoGiao(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	order, trip := shipSale(t, s, staff, pid, a.ID, "own", "100.000")
	var goods string
	if err := s.DB.QueryRow(context.Background(), `SELECT product_name FROM sale_lines WHERE order_id = $1`, order).Scan(&goods); err != nil {
		t.Fatal(err)
	}
	code, body := get(staff, "/deliveries", nil)
	if code != http.StatusOK {
		t.Fatalf("trang Chờ giao: %d", code)
	}
	for _, want := range []string{"Đơn đặt", "Soạn hàng", "Đang giao", "Xong hôm nay", fmt.Sprintf(`data-trip="%d"`, trip),
		"Ấp 3, gần cầu sắt", "0900 000 077", a.Code + " Chủ nhà A", goods + " · 1 ", "Còn nợ 20.000", "chưa gán xe, người", `data-next="prepared"`,
		`href="/deliveries"`, "/static/deliveries.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("trang thiếu %q", want)
		}
	}
	v := regexp.MustCompile(`data-v="([^"]+)"`).FindStringSubmatch(body)
	if v == nil {
		t.Fatal("bảng không có phiên bản")
	}
	// R3: chưa đổi thì 204; đổi thì bảng mới, phiên bản mới.
	if code, _ := get(staff, "/deliveries/board", url.Values{"v": {v[1]}}, hxSell...); code != http.StatusNoContent {
		t.Errorf("chưa đổi: %d, muốn 204", code)
	}
	rec := staff.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-next="on_road"`) {
		t.Fatalf("Đã soạn: %d", rec.Code)
	}
	code, b2 := get(staff, "/deliveries/board", url.Values{"v": {v[1]}}, hxSell...)
	if code != http.StatusOK || strings.Contains(b2, `data-v="`+v[1]+`"`) || !strings.Contains(b2, `data-v="`) {
		t.Errorf("đã đổi: %d, muốn bảng có phiên bản mới", code)
	}
	// R4: bấm lại theo bước cũ: 409 kèm bảng mới, không ghi thêm.
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "data-board") {
		t.Errorf("bấm theo bước cũ: %d, muốn 409 kèm bảng", rec.Code)
	}
	// 2.4: Xe đi chưa gán: 422 kèm khung chi tiết, khối Người đi giao (quyết định 31: không còn khung Gán người).
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"prepared"}, "to": {"on_road"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "data-crew-form") {
		t.Fatalf("Xe đi chưa gán: %d, muốn 422 kèm khối Người đi giao", rec.Code)
	}
	car, tai, hau := setupFleet(t, s)
	_, dlg := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	for _, want := range []string{"67C-123.45 Xe tải nhỏ", ">Tài<", ">Hậu<", "data-crew-form"} {
		if !strings.Contains(dlg, want) {
			t.Errorf("khối Người đi giao thiếu %q", want)
		}
	}
	// Phụ trùng tài xế: 422, khung còn, báo đúng câu.
	f := url.Values{"method": {"own"}, "vehicle": {fmt.Sprint(car)}, "driver": {fmt.Sprint(tai)}, "helpers": {fmt.Sprint(tai)}}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/assign", trip), f, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Phụ trùng tài xế") || !strings.Contains(rec.Body.String(), "data-crew-form") {
		t.Errorf("phụ trùng tài xế: %d", rec.Code)
	}
	// Gán xong rồi Xe đi luôn (then=on_road).
	f.Set("helpers", fmt.Sprint(hau))
	f.Set("then", "on_road")
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/assign", trip), f, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("gán người: %d %s", rec.Code, rec.Body.String())
	}
	tr, err := delivery.Get(context.Background(), s.DB, trip)
	if err != nil || tr.Step != "on_road" || tr.Driver != "Tài" || len(tr.Helpers) != 1 {
		t.Fatalf("sau gán, Xe đi: %+v %v", tr, err)
	}
	// Chi tiết: thông tin giao, hàng, các bước, In hóa đơn, Người đi giao, Thu tiền (còn nợ).
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	for _, want := range []string{"data-trip-detail", "Giao tới", goods, "Đã soạn", "Đang giao", "thungan",
		fmt.Sprintf(`href="/sales/%d/print"`, order), "Người đi giao", "Còn nợ 20.000", "data-pay-form", "67C-123.45"} {
		if !strings.Contains(det, want) {
			t.Errorf("chi tiết thiếu %q", want)
		}
	}
	if strings.Contains(det, "Xe thu") {
		t.Error("chuyến Xe nhà mà có ô Xe thu")
	}
	// Lùi một bước.
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/undo", trip), url.Values{"from": {"on_road"}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Errorf("lùi: %d", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.Step != "prepared" {
		t.Errorf("sau lùi: %s", tr.Step)
	}
	// Liên ký khi chưa giao: 422 báo.
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/signed", trip), nil, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "chưa nhận liên ký được") {
		t.Errorf("liên ký chưa giao: %d", rec.Code)
	}
	// Chuyến không có: 404.
	if code, _ := get(staff, "/deliveries/987654", nil, hxSell...); code != http.StatusNotFound {
		t.Errorf("chuyến không có: %d", code)
	}
}

func TestGH3_Web_XeNgoaiXeThu(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	_, trip := shipSale(t, s, staff, pid, 0, "outside", "120.000")
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	for _, want := range []string{"Xe thu", "Nội bộ, không in", "Chú Bảy", `name="fee"`} {
		if !strings.Contains(det, want) {
			t.Errorf("chi tiết xe ngoài thiếu %q", want)
		}
	}
	path := fmt.Sprintf("/deliveries/%d/carrier-fee", trip)
	if rec := staff.do("POST", path, url.Values{"fee": {"sáu chục"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("Xe thu chữ: %d", rec.Code)
	}
	if rec := staff.do("POST", path, url.Values{"fee": {"60.000"}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("ghi Xe thu: %d", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.CarrierFee == nil || *tr.CarrierFee != 60000 {
		t.Errorf("Xe thu: %+v", tr.CarrierFee)
	}
	if rec := staff.do("POST", path, url.Values{"fee": {""}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("xóa Xe thu: %d", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.CarrierFee != nil {
		t.Errorf("xóa Xe thu: %v", *tr.CarrierFee)
	}
	// Ai có quyền bán hàng cũng dùng được; chưa đăng nhập thì về trang đăng nhập.
	if rec := owner.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("chủ bấm bước: %d", rec.Code)
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/deliveries", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("chưa đăng nhập: %d", rec.Code)
	}
	// Không htmx (form thường): 303 về trang Chờ giao.
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/%d/undo", trip), url.Values{"from": {"prepared"}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/deliveries" {
		t.Errorf("form thường: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

// T017: Thu tiền từ khung chi tiết chuyến: phiếu thu ghi chuyến, trả lại khung chi tiết; chuyến của đơn khác bị chặn.
func TestGH2_7_Web_ThuTien(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019"})
	o1, t1 := shipSale(t, s, staff, pid, a.ID, "own", "100.000")
	_, t2 := shipSale(t, s, staff, pid, a.ID, "own", "100.000")
	car, tai, _ := setupFleet(t, s)
	if err := delivery.Assign(context.Background(), s.DB, chuUser(t, s), s.Now(), t1, delivery.AssignInput{VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/sales/%d/receipts", o1)
	rec := staff.do("POST", path, url.Values{"back": {"deliveries"}, "trip": {fmt.Sprint(t2)}, "amount": {"20.000"}, "method": {"cash"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "chuyến của đơn khác") || !strings.Contains(rec.Body.String(), "data-trip-detail") {
		t.Errorf("chuyến của đơn khác: %d", rec.Code)
	}
	rec = staff.do("POST", path, url.Values{"back": {"deliveries"}, "trip": {fmt.Sprint(t1)}, "amount": {"20.000"}, "method": {"cash"}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đã lập phiếu thu") || !strings.Contains(rec.Body.String(), "Đã trả đủ") {
		t.Fatalf("thu tiền: %d %s", rec.Code, rec.Body.String())
	}
	var trip *int64
	s.DB.QueryRow(context.Background(), `SELECT trip_id FROM receipts WHERE order_id = $1`, o1).Scan(&trip)
	if trip == nil || *trip != t1 {
		t.Errorf("phiếu thu ghi chuyến %v", trip)
	}
	if _, det := get(staff, fmt.Sprintf("/sales/%d", o1), nil, hxSell...); !strings.Contains(det, "· giao Tài") {
		t.Error("khung chi tiết đơn: phiếu thu thiếu người giao")
	}
	if rec := staff.do("POST", path, url.Values{"back": {"deliveries"}, "trip": {"x"}, "amount": {"1"}, "method": {"cash"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("trip sai: %d", rec.Code)
	}
}

// T020, câu chuyện 5: trang Đơn hàng lọc Giao hàng, bước, xe, người; khung chi tiết đơn có khối giao.
func TestGH5_Web_DonHang(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	car, tai, hau := setupFleet(t, s)
	o1, t1 := shipSale(t, s, staff, pid, 0, "outside", "120.000")
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}}, hxSell...)
	o2 := *draftOf(t, s, path).OrderID
	ctx, u := context.Background(), chuUser(t, s)
	if err := delivery.Assign(ctx, s.DB, u, s.Now(), t1, delivery.AssignInput{Carrier: "Chú Bảy", CarrierFee: i64p(60000), Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	code := func(id int64) string {
		var c string
		s.DB.QueryRow(ctx, `SELECT code FROM sale_orders WHERE id = $1`, id).Scan(&c)
		return c
	}
	_, page := get(staff, "/sales", nil)
	for _, want := range []string{"<h3>Giao hàng</h3>", `name="ship" value="yes"`, `name="ship" value="no"`, `name="step" value="unsigned"`,
		fmt.Sprintf(`<option value="%d">67C-123.45 Xe tải nhỏ</option>`, car), fmt.Sprintf(`<option value="%d">Tài</option>`, tai)} {
		if !strings.Contains(page, want) {
			t.Errorf("thanh lọc thiếu %q", want)
		}
	}
	for name, c := range map[string]struct {
		q       url.Values
		in, out int64
		trips   string
	}{
		"Có giao":    {url.Values{"ship": {"yes"}}, o1, o2, ""},
		"Không giao": {url.Values{"ship": {"no"}}, o2, o1, ""},
		"Chờ soạn":   {url.Values{"step": {"waiting"}}, o1, o2, ""},
	} {
		c.q.Set("f", "1")
		c.q.Set("status", "completed")
		_, body := get(staff, "/sales", c.q, hxSell...)
		if !strings.Contains(body, code(c.in)) || strings.Contains(body, code(c.out)) {
			t.Errorf("%s: phải có %s, không có %s", name, code(c.in), code(c.out))
		}
		if c.trips != "" && !strings.Contains(body, c.trips) {
			t.Errorf("%s: thiếu số chuyến %q", name, c.trips)
		}
	}
	// Lọc theo người: chỉ chuyến Đã giao (5.3, anh Dũng 25/12/2026): chưa giao thì chưa có.
	byHau := url.Values{"f": {"1"}, "status": {"completed"}, "nguoi": {fmt.Sprint(hau)}}
	if _, body := get(staff, "/sales", byHau, hxSell...); strings.Contains(body, code(o1)) {
		t.Error("Hậu: chuyến chưa giao mà đã có trong lọc theo người")
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}, {"on_road", "delivered"}} {
		if err := delivery.Step(ctx, s.DB, u, s.Now(), t1, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, body := get(staff, "/sales", byHau, hxSell...); !strings.Contains(body, code(o1)) || strings.Contains(body, code(o2)) || !strings.Contains(body, "data-trips><b>1</b> chuyến") {
		t.Error("Hậu sau khi giao xong: phải có đơn o1, 1 chuyến")
	}
	if code, _ := get(staff, "/sales", url.Values{"f": {"1"}, "xe": {"abc"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("xe sai: %d", code)
	}
	if _, body := get(staff, "/sales", url.Values{"f": {"1"}, "nguoi": {"0"}}, hxSell...); !strings.Contains(body, `Người đi giao &#34;0&#34; sai`) {
		t.Error("htmx: người đi giao sai phải báo trong phần bảng")
	}
	// Khung chi tiết đơn: khối giao có Xe thu (nội bộ), các bước.
	_, det := get(staff, fmt.Sprintf("/sales/%d", o1), nil, hxSell...)
	for _, want := range []string{"data-detail-ship", "Xe ngoài", "Ấp 3, gần cầu sắt", "Chú Bảy", "Hậu", "Xe thu 60.000", "Đã giao", "Lập đơn"} {
		if !strings.Contains(det, want) {
			t.Errorf("khung chi tiết thiếu %q", want)
		}
	}
	if _, det := get(staff, fmt.Sprintf("/sales/%d", o2), nil, hxSell...); strings.Contains(det, "data-detail-ship") {
		t.Error("đơn bán tại quầy có khối giao")
	}
}

func i64p(v int64) *int64 { return &v }

// Trường hợp biên của 004: đổi trả trước khi giao: thẻ ghi "có đổi trả", khung chi tiết hiện hàng còn phải giao
// (hàng đơn trừ hàng trả, cộng hàng mới).
func TestGH2_Web_DoiTraTruocGiao(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	order, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	ctx, u := context.Background(), chuUser(t, s)
	o, err := sales.Get(ctx, s.DB, order)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sales.CreateReturn(ctx, s.DB, u, s.Now(), order, sales.ReturnInput{
		Lines:    []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}},
		NewLines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("3")}}, Cash: 240000}); err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, "/deliveries", nil)
	if !strings.Contains(body, "có đổi trả") {
		t.Error("thẻ thiếu nhãn có đổi trả")
	}
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	i := strings.Index(det, "Hàng còn phải giao")
	if i < 0 {
		t.Fatalf("chi tiết thiếu Hàng còn phải giao")
	}
	part := det[i:]
	if j := strings.Index(part, "</p>"); j >= 0 {
		part = part[:j]
	}
	if !strings.Contains(part, "· 3 ") || strings.Contains(part, "· 1 ") {
		t.Errorf("hàng còn phải giao: %q, muốn chỉ dòng mới 3", part)
	}
}

// Review 25/12/2026: chuyến Đang giao, bỏ trống tài xế: báo trong khối Người đi giao, giữ chữ đã chọn.
func TestGH3_Web_DangGiaoBoTrongNguoi(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	car, tai, hau := setupFleet(t, s)
	_, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	ctx, u := context.Background(), chuUser(t, s)
	if err := delivery.Assign(ctx, s.DB, u, s.Now(), trip, delivery.AssignInput{VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
		if err := delivery.Step(ctx, s.DB, u, s.Now(), trip, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	rec := staff.do("POST", fmt.Sprintf("/deliveries/%d/assign", trip), url.Values{"method": {"own"}, "vehicle": {fmt.Sprint(car)}, "helpers": {fmt.Sprint(hau)}}, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "data-crew-form") || !strings.Contains(body, delivery.MsgNeedPeople) {
		t.Fatalf("bỏ trống tài xế: %d, thiếu khối Người đi giao có câu báo", rec.Code)
	}
	if !strings.Contains(body, fmt.Sprintf(`value="%d" checked`, hau)) && !strings.Contains(body, fmt.Sprintf(`value="%d" selected`, car)) {
		t.Error("khung báo lỗi mất chữ đã chọn")
	}
	if tr, _ := delivery.Get(ctx, s.DB, trip); tr.Driver != "Tài" {
		t.Errorf("tài xế bị bỏ: %q", tr.Driver)
	}
}

// Tiêu chí 3.5: trang Đơn hàng có cột Xe thu, ẩn mặc định, tick "Hiện cột Xe thu" thì hiện.
func TestGH3_5_Web_CotXeThu(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	_, trip := shipSale(t, s, staff, pid, 0, "outside", "120.000")
	if err := delivery.Assign(context.Background(), s.DB, chuUser(t, s), s.Now(), trip, delivery.AssignInput{Carrier: "Chú Bảy", CarrierFee: i64p(65000)}); err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, "/sales", url.Values{"f": {"1"}, "status": {"completed"}}, hxSell...)
	if strings.Contains(body, "<th class=\"num\">Xe thu</th>") || strings.Contains(body, "65.000") {
		t.Error("cột Xe thu hiện khi chưa bật")
	}
	_, page := get(staff, "/sales", nil)
	if !strings.Contains(page, `name="xethu" value="1"`) {
		t.Error("thanh lọc thiếu ô Hiện cột Xe thu")
	}
	_, body = get(staff, "/sales", url.Values{"f": {"1"}, "status": {"completed"}, "xethu": {"1"}}, hxSell...)
	if !strings.Contains(body, "<th class=\"num\">Xe thu</th>") || !strings.Contains(body, `<td class="num" data-xethu>65.000</td>`) {
		t.Error("bật cột Xe thu mà không thấy cột, số 65.000")
	}
}

// cardHTML là đoạn thẻ của chuyến trip trên trang Chờ giao ("" nếu không có).
// legacyForm là đường dẫn mở khung Sửa, Khách không lấy của chuyến cũ 004 (từ 005: /deliveries/trip/{trip}/…, để
// không trùng mẫu /deliveries/part/{id}, /deliveries/run/{id}); path là đường dẫn POST /deliveries/{trip}/….
func legacyForm(path string) string {
	return strings.Replace(path, "/deliveries/", "/deliveries/trip/", 1)
}

func cardHTML(page string, trip int64) string {
	i := strings.Index(page, fmt.Sprintf(`data-trip="%d"`, trip))
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], "</article>")
	return page[i : i+j]
}

// Câu chuyện 6 tiêu chí 1–4 trên web: nút Sửa trên thẻ, khung điền sẵn, lỗi giữ chữ, lưu xong thẻ đổi.
func TestGH6_Web_Sua(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019"})
	_, trip := shipSale(t, s, staff, pid, a.ID, "own", "120.000")
	_, page := get(staff, "/deliveries", nil)
	if c := cardHTML(page, trip); !strings.Contains(c, "data-edit") || !strings.Contains(c, ">Sửa<") {
		t.Errorf("thẻ thiếu nút Sửa: %s", c)
	}
	code, dlg := get(staff, fmt.Sprintf("/deliveries/trip/%d/edit", trip), nil, hxSell...)
	for _, want := range []string{"data-edit-form", `name="address" value="Ấp 3, gần cầu sắt"`, `name="date" value="` + s.Now().Format("2006-01-02") + `"`, "data-addr-box"} {
		if code != http.StatusOK || !strings.Contains(dlg, want) {
			t.Errorf("khung Sửa (%d) thiếu %q", code, want)
		}
	}
	if strings.Contains(dlg, `name="receiver"`) {
		t.Error("khung Sửa không còn ô Người nhận (FR-215)")
	}
	path := fmt.Sprintf("/deliveries/%d/edit", trip)
	rec := staff.do("POST", path, url.Values{"address": {"Ấp 9"}, "phone": {""}, "date": {s.Now().Format("2006-01-02")}}, hxSell...)
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, "data-edit-form") || !strings.Contains(b, delivery.MsgInfoMissing) || !strings.Contains(b, `value="Ấp 9"`) {
		t.Errorf("bỏ trống số: %d, phải báo trong khung, giữ chữ đã gõ", rec.Code)
	}
	tomorrow := s.Now().AddDate(0, 0, 1)
	rec = staff.do("POST", path, url.Values{"address": {"Ấp 9"}, "phone": {"0900 000 099"}, "date": {tomorrow.Format("2006-01-02")}, "note": {"gọi trước"}}, hxSell...)
	if c := cardHTML(rec.Body.String(), trip); rec.Code != http.StatusOK || !strings.Contains(c, "Ấp 9") || !strings.Contains(c, "0900 000 099") || !strings.Contains(c, "giao "+tomorrow.Format("02/01")) {
		t.Errorf("lưu: %d, thẻ %s", rec.Code, c)
	}
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	if !strings.Contains(det, "Số điện thoại: 0900 000 077 → 0900 000 099") {
		t.Error("nhật ký chuyến thiếu dòng sửa số điện thoại")
	}
	if rec := staff.do("POST", path, url.Values{"address": {"Ấp 9"}, "phone": {"09"}, "date": {"hôm nay"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("ngày sai: %d", rec.Code)
	}
}

// Câu chuyện 6 tiêu chí 5–7 trên web: nút Khách không lấy (Chờ soạn, Đã soạn), lý do bắt buộc, thẻ rời bảng.
func TestGH6_Web_KhachKhongLay(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	order, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	_, page := get(staff, "/deliveries", nil)
	if c := cardHTML(page, trip); !strings.Contains(c, "data-notake") {
		t.Error("thẻ Chờ soạn thiếu nút Khách không lấy")
	}
	path := fmt.Sprintf("/deliveries/%d/notake", trip)
	code, dlg := get(staff, legacyForm(path), nil, hxSell...)
	if code != http.StatusOK || !strings.Contains(dlg, "data-notake-form") || !strings.Contains(dlg, "· 1 cây") || !strings.Contains(dlg, "120.000") {
		t.Errorf("khung Khách không lấy: %d", code)
	}
	rec := staff.do("POST", path, url.Values{"reason": {" "}, "refund": {"transfer"}}, hxSell...)
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, "data-notake-form") || !strings.Contains(b, "Ghi lý do") {
		t.Errorf("không lý do: %d", rec.Code)
	}
	rec = staff.do("POST", path, url.Values{"reason": {"khách mua chỗ khác"}, "refund": {"transfer"}}, hxSell...)
	if rec.Code != http.StatusOK || cardHTML(rec.Body.String(), trip) != "" || !strings.Contains(rec.Body.String(), "data-board") {
		t.Errorf("Khách không lấy: %d, thẻ phải rời bảng", rec.Code)
	}
	var n int
	var tr int64
	s.DB.QueryRow(context.Background(), `SELECT count(*), COALESCE(max(refund_transfer), 0) FROM sale_returns WHERE order_id = $1`, order).Scan(&n, &tr)
	if n != 1 || tr != 120000 {
		t.Errorf("phiếu đổi trả: %d phiếu, hoàn chuyển khoản %d", n, tr)
	}
	if rec := staff.do("POST", path, url.Values{"reason": {"bấm lại"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã trả hết hàng") {
		t.Errorf("bấm lại: %d", rec.Code)
	}
	// Đang giao: không có nút; gọi thẳng thì báo.
	car, tai, _ := setupFleet(t, s)
	_, t2 := shipSale(t, s, staff, pid, 0, "own", "120.000")
	ctx, u := context.Background(), chuUser(t, s)
	if err := delivery.Assign(ctx, s.DB, u, s.Now(), t2, delivery.AssignInput{VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
		if err := delivery.Step(ctx, s.DB, u, s.Now(), t2, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	_, page = get(staff, "/deliveries", nil)
	if c := cardHTML(page, t2); c == "" || strings.Contains(c, "data-notake") {
		t.Error("thẻ Đang giao có nút Khách không lấy")
	}
	if code, b := get(staff, fmt.Sprintf("/deliveries/trip/%d/notake", t2), nil, hxSell...); code != http.StatusUnprocessableEntity || !strings.Contains(b, "Xe đã đi") {
		t.Errorf("mở khung khi đang giao: %d", code)
	}
	// Đã giao: nút ghi "Sửa ghi chú"; nhân viên sửa thì báo chỉ chủ.
	if err := delivery.Step(ctx, s.DB, u, s.Now(), t2, "on_road", "delivered"); err != nil {
		t.Fatal(err)
	}
	_, page = get(staff, "/deliveries", nil)
	if c := cardHTML(page, t2); !strings.Contains(c, ">Sửa ghi chú<") {
		t.Error("thẻ Đã giao: nút phải ghi Sửa ghi chú")
	}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/edit", t2), url.Values{"address": {"Ấp 3, gần cầu sắt"}, "phone": {"0900 000 077"}, "date": {s.Now().Format("2006-01-02")}, "note": {"x"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "chủ") {
		t.Errorf("nhân viên sửa ghi chú chuyến đã giao: %d", rec.Code)
	}
}

// Review 004 phần thêm, lỗi 1: hàng đổi mới rồi trả bớt thì khung Khách không lấy (và chi tiết chuyến) kê số còn lại,
// đúng với phiếu máy sẽ lập.
func TestGH6_Web_KhachKhongLay_HangDoiTraBot(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	order, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	ctx, u := context.Background(), chuUser(t, s)
	o, err := sales.Get(ctx, s.DB, order)
	if err != nil {
		t.Fatal(err)
	}
	p := int64(40000) // đổi 1 lấy 3, ngang tiền
	r1, err := sales.CreateReturn(ctx, s.DB, u, s.Now(), order, sales.ReturnInput{
		Lines:    []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}},
		NewLines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("3"), Price: &p}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sales.CreateReturn(ctx, s.DB, u, s.Now(), order, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: r1.NewLines[0].ID, Qty: units.MustDecimal("1")}}}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{fmt.Sprintf("/deliveries/trip/%d/notake", trip), fmt.Sprintf("/deliveries/%d", trip)} {
		_, b := get(staff, path, nil, hxSell...)
		if !strings.Contains(b, "· 2 ") || strings.Contains(b, "· 3 ") {
			t.Errorf("%s: phải kê 2 (đổi 3, trả lại 1), không kê 3", path)
		}
	}
}
