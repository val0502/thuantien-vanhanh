package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/delivery"
)

// Câu chuyện 8, 9 (phần thêm 2) của specs/004-giao-hang trên trang Chờ giao: khung chi tiết (bản vẽ 11), gán
// người trong khung, kéo thả, thẻ hẹn lấy, đổi cách giao [GH-02].

// section là phần data-sec="name" của khung chi tiết: tới khối sau hoặc đáy khung.
func section(html, name string) string {
	i := strings.Index(html, `data-sec="`+name+`"`)
	if i < 0 {
		return ""
	}
	rest := html[i+1:]
	end := len(rest)
	for _, m := range []string{`data-sec="`, "data-sheet-foot"} {
		if k := strings.Index(rest, m); k >= 0 && k < end {
			end = k
		}
	}
	return html[i : i+1+end]
}

func footOf(html string) string {
	i := strings.Index(html, "data-sheet-foot")
	if i < 0 {
		return ""
	}
	return html[i:]
}

func TestGH8_Web_KhungChiTiet(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	order, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	for _, want := range []string{`class="sheet"`, "data-stepbar", `<span class="cur">Chờ soạn</span>`, "<span>Giao xong</span>",
		`class="badge"`} {
		if !strings.Contains(det, want) {
			t.Errorf("đầu khung thiếu %q", want)
		}
	}
	for _, sec := range []string{"ship", "goods", "crew", "money", "log"} {
		if section(det, sec) == "" {
			t.Errorf("khung thiếu khối %s", sec)
		}
	}
	if !strings.Contains(section(det, "ship"), "Ấp 3, gần cầu sắt") || !strings.Contains(section(det, "crew"), "data-crew-form") {
		t.Error("khối Giao tới, Người đi giao")
	}
	foot := footOf(det)
	for _, want := range []string{`data-next="prepared"`, "data-edit", "data-notake", fmt.Sprintf(`href="/sales/%d/print"`, order)} {
		if !strings.Contains(foot, want) {
			t.Errorf("đáy khung thiếu %q", want)
		}
	}
	if strings.Contains(det, "data-assign") || strings.Contains(det, "Gán người") || strings.Contains(foot, "data-undo") {
		t.Error("không còn nút Gán người; Chờ soạn không có Lùi")
	}
	staff.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	_, det = get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	if f := footOf(det); !strings.Contains(f, `data-next="on_road"`) || !strings.Contains(f, "data-undo") || !strings.Contains(det, `<span class="done">Chờ soạn</span>`) {
		t.Errorf("Đã soạn: đáy có Xe đi, Lùi; thanh bước tô bước đã qua")
	}
}

func TestGH8_Web_GanNguoiTrongKhung(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	car, tai, hau := setupFleet(t, s)
	_, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	path := fmt.Sprintf("/deliveries/%d/assign", trip)
	f := url.Values{"inline": {"1"}, "method": {"own"}, "vehicle": {fmt.Sprint(car)}, "driver": {fmt.Sprint(tai)}, "helpers": {fmt.Sprint(hau)}}
	rec := staff.do("POST", path, f, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "data-trip-detail") || !strings.Contains(section(body, "crew"), "✓ Đã lưu") {
		t.Fatalf("lưu trong khung: %d, muốn khung chi tiết có ✓ Đã lưu", rec.Code)
	}
	if c := section(body, "crew"); !strings.Contains(c, fmt.Sprintf(`value="%d" selected`, car)) || !strings.Contains(c, fmt.Sprintf(`value="%d" checked`, hau)) {
		t.Error("khối người không giữ chữ đã chọn")
	}
	// Phụ trùng tài xế: báo trong khối, không lưu.
	f.Set("helpers", fmt.Sprint(tai))
	rec = staff.do("POST", path, f, hxSell...)
	if c := section(rec.Body.String(), "crew"); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(c, "Phụ trùng tài xế") || !strings.Contains(c, "data-crew-error") {
		t.Errorf("phụ trùng tài xế: %d, muốn báo trong khối", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); len(tr.Helpers) != 1 || tr.Helpers[0].ID != hau {
		t.Errorf("lỗi mà vẫn lưu: %+v", tr.Helpers)
	}
	// Xe đi thiếu người (chuyến khác): khung chi tiết báo trong khối, con trỏ vào ô thiếu đầu tiên.
	_, t2 := shipSale(t, s, staff, pid, 0, "own", "120.000")
	staff.do("POST", fmt.Sprintf("/deliveries/%d/step", t2), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	rec = staff.do("POST", fmt.Sprintf("/deliveries/%d/step", t2), url.Values{"from": {"prepared"}, "to": {"on_road"}}, hxSell...)
	c := section(rec.Body.String(), "crew")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(c, delivery.MsgNeedPeople) || !strings.Contains(c, `name="vehicle" aria-label="Xe" autofocus`) {
		t.Errorf("Xe đi thiếu người: %d, muốn khung chi tiết báo, con trỏ ở ô Xe", rec.Code)
	}
}

func TestGH8_Web_KeoTha(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	_, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	path := fmt.Sprintf("/deliveries/%d/move", trip)
	rec := staff.do("POST", path, url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data-board") {
		t.Fatalf("kéo sang Đã soạn: %d", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.Step != "prepared" {
		t.Errorf("bước: %s", tr.Step)
	}
	rec = staff.do("POST", path, url.Values{"from": {"prepared"}, "to": {"delivered"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(section(rec.Body.String(), "crew"), delivery.MsgNeedPeople) {
		t.Errorf("kéo tới Đã giao thiếu người: %d, muốn khung chi tiết báo ở khối người", rec.Code)
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.Step != "prepared" {
		t.Errorf("thả không được mà đổi bước: %s", tr.Step)
	}
	rec = staff.do("POST", path, url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	if rec.Code != http.StatusConflict {
		t.Errorf("máy khác vừa đổi: %d, muốn 409", rec.Code)
	}
}

func TestGH9_Web_TheHenLay(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/shipping", url.Values{"method": {"pickup"}, "later": {"1"}}, hxSell...)
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code >= 400 {
		t.Fatalf("thanh toán: %d", rec.Code)
	}
	var trip int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM delivery_trips WHERE order_id = $1`, *draftOf(t, s, path).OrderID).Scan(&trip); err != nil {
		t.Fatal(err)
	}
	_, page := get(staff, "/deliveries", nil)
	c := cardHTML(page, trip)
	if !strings.Contains(c, `<span class="tag">khách lấy</span>`) || strings.Contains(c, "chưa gán xe") || !strings.Contains(page, "Xong hôm nay") {
		t.Errorf("thẻ hẹn lấy: %s", c)
	}
	staff.do("POST", fmt.Sprintf("/deliveries/%d/step", trip), url.Values{"from": {"waiting"}, "to": {"prepared"}}, hxSell...)
	_, page = get(staff, "/deliveries", nil)
	if c := cardHTML(page, trip); !strings.Contains(c, `data-next="delivered">Khách đã lấy`) || strings.Contains(c, `data-next="on_road"`) {
		t.Errorf("Đã soạn hẹn lấy: nút Khách đã lấy: %s", c)
	}
	_, det := get(staff, fmt.Sprintf("/deliveries/%d", trip), nil, hxSell...)
	if !strings.Contains(det, "<span>Khách đã lấy</span>") || strings.Contains(det, "<span>Đang giao</span>") || section(det, "crew") != "" {
		t.Error("khung hẹn lấy: thanh bước Chờ soạn → Đã soạn → Khách đã lấy, không có khối người")
	}
}

func TestGH9_Web_SuaDoiCachGiao(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	car, tai, _ := setupFleet(t, s)
	_, trip := shipSale(t, s, staff, pid, 0, "own", "120.000")
	path := fmt.Sprintf("/deliveries/%d/edit", trip)
	_, dlg := get(staff, path, nil, hxSell...)
	for _, want := range []string{`name="method" value="own" checked`, `name="method" value="outside"`, `name="method" value="pickup"`, "Khách tự lấy"} {
		if !strings.Contains(dlg, want) {
			t.Errorf("khung Sửa thiếu %q", want)
		}
	}
	day := s.Now().In(vnZone).Format("2006-01-02")
	f := url.Values{"method": {"outside"}, "address": {"Ấp 3, gần cầu sắt"}, "phone": {"0900 000 077"}, "date": {day}}
	if rec := staff.do("POST", path, f, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("đổi sang Xe ngoài: %d %s", rec.Code, rec.Body.String())
	}
	if tr, _ := delivery.Get(context.Background(), s.DB, trip); tr.Info.Method != "outside" {
		t.Errorf("cách giao: %s", tr.Info.Method)
	}
	ctx, u := context.Background(), chuUser(t, s)
	if err := delivery.Assign(ctx, s.DB, u, s.Now(), trip, delivery.AssignInput{Method: "own", VehicleID: &car, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
		if err := delivery.Step(ctx, s.DB, u, s.Now(), trip, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	_, dlg = get(staff, path, nil, hxSell...)
	if !strings.Contains(dlg, `name="method" value="pickup" disabled`) || !strings.Contains(dlg, "Xe đã đi: Lùi về Đã soạn rồi đổi") {
		t.Error("Đang giao: Khách tự lấy mờ, có lời dặn")
	}
}

// Tiêu chí 9.7 trên web: trang Đơn hàng có nút lọc Hẹn lấy, Khách đã lấy; chi tiết đơn ghi "Khách hẹn lấy ngày".
func TestGH9_Web_DonHangHenLay(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path, _ := draftWithLine(t, s, staff, pid)
	staff.do("POST", path+"/shipping", url.Values{"method": {"pickup"}, "later": {"1"}}, hxSell...)
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"120.000"}}, hxSell...); rec.Code >= 400 {
		t.Fatalf("thanh toán: %d", rec.Code)
	}
	order := *draftOf(t, s, path).OrderID
	_, page := get(staff, "/sales", url.Values{"f": {"1"}, "ship": {"later"}})
	for _, want := range []string{`name="ship" value="later" checked`, `name="step" value="picked"`, "Hẹn lấy", "Khách đã lấy"} {
		if !strings.Contains(page, want) {
			t.Errorf("trang Đơn hàng thiếu %q", want)
		}
	}
	_, det := get(staff, fmt.Sprintf("/sales/%d", order), nil, hxSell...)
	if !strings.Contains(det, "Khách hẹn lấy ngày") || strings.Contains(det, "Giao tới:") {
		t.Error("chi tiết đơn hẹn lấy: ghi Khách hẹn lấy ngày, không Giao tới")
	}
}
