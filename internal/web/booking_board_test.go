package web

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
)

// Câu chuyện 2–6 của specs/005-don-dat trên web (contracts/man-hinh.md): bảng Chờ giao bốn cột, khung thẻ, khung
// chuyến, tiền của đơn đặt [BH-06, GH-02, GH-03]. Mọi POST gửi v (version thẻ, chuyến, đơn đặt): lệch thì 409 kèm
// bảng; nhập sai thì 422 kèm khung có câu báo.

// webBooking: staff lập đơn đặt qty cây SH-2X4-12 (120.000 một cây) Xe nhà cho khách mới, trả trước cash; trả id
// đơn đặt.
func webBooking(t *testing.T, s *Server, staff *client, pid int64, qty, cash string) int64 {
	t.Helper()
	return webBookingShip(t, s, staff, pid, qty, cash, shipForm("own", "Ấp 3, gần cầu sắt", "0900 000 077"))
}

// webBookingShip như webBooking với ô giao ship (hẹn lấy: method pickup, later 1).
func webBookingShip(t *testing.T, s *Server, staff *client, pid int64, qty, cash string, ship url.Values) int64 {
	t.Helper()
	return webBookingFull(t, s, staff, pid, 0, qty, cash, ship)
}

// webBookingUnit như webBooking, đặt theo đơn vị quy đổi unit (id product_units).
func webBookingUnit(t *testing.T, s *Server, staff *client, pid, unit int64, qty, cash string) int64 {
	t.Helper()
	return webBookingFull(t, s, staff, pid, unit, qty, cash, shipForm("own", "Ấp 3, gần cầu sắt", "0900 000 077"))
}

func webBookingFull(t *testing.T, s *Server, staff *client, pid, unit int64, qty, cash string, ship url.Values) int64 {
	t.Helper()
	c := newCustomer(t, s, customers.Input{Name: "Khách đặt", Phone: "0900 000 012", Address: "Ấp 1", ConfirmPhone: true})
	path := newDraftWeb(t, staff)
	if rec := staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {fmt.Sprint(unit)}, "qty": {qty}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thêm dòng: %d", rec.Code)
	}
	staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(c.ID)}}, hxSell...)
	if rec := staff.do("POST", path+"/shipping", ship, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("ô giao: %d", rec.Code)
	}
	rec := staff.do("POST", path+"/book", url.Values{"cash": {cash}, "revision": {fmt.Sprint(draftOf(t, s, path).Revision)}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("Lưu đơn đặt: %d", rec.Code)
	}
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM bookings ORDER BY id DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// onlyPart là phần duy nhất của đơn đặt id ở cột col.
func onlyPart(t *testing.T, s *Server, id int64, col string) *booking.Part {
	t.Helper()
	ps, err := booking.Parts(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	var out *booking.Part
	for i := range ps {
		if ps[i].Col == col {
			if out != nil {
				t.Fatalf("đơn đặt %d có hai phần ở %s", id, col)
			}
			out = &ps[i]
		}
	}
	if out == nil {
		t.Fatalf("đơn đặt %d không có phần ở %s: %+v", id, col, ps)
	}
	return out
}

func lineOf(t *testing.T, s *Server, id int64) int64 {
	t.Helper()
	b, err := booking.Get(context.Background(), s.DB, id)
	if err != nil || len(b.Lines) != 1 {
		t.Fatalf("dòng đơn đặt: %+v %v", b, err)
	}
	return b.Lines[0].ID
}

func vOf(p *booking.Part) string { return fmt.Sprint(p.Version) }

func mustHave(t *testing.T, what, body string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("%s thiếu %q", what, w)
		}
	}
}

func TestDD6_Web_TheTachSoanXepXe(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	id := webBooking(t, s, staff, pid, "10", "0")
	b, _ := booking.Get(context.Background(), s.DB, id)
	line := lineOf(t, s, id)
	p := onlyPart(t, s, id, booking.ColOrder)
	q := fmt.Sprintf("q[%d]", line)
	// Bảng bốn cột: thẻ đơn đặt ở cột Đơn đặt.
	code, page := get(staff, "/deliveries", nil)
	if code != http.StatusOK {
		t.Fatalf("trang Chờ giao: %d", code)
	}
	mustHave(t, "bảng", page, "Đơn đặt", "Soạn hàng", "Đang giao", "Xong hôm nay", fmt.Sprintf(`data-part="%d"`, p.ID), b.Code,
		"Ấp 3, gần cầu sắt", `data-col="order"`, "Soạn cả đơn", "/static/deliveries.js")
	if strings.Contains(page, "Chờ soạn") {
		t.Error("bảng mới không còn cột Chờ soạn")
	}
	// Khung thẻ: bảng hàng có ô chọn số, khối Tiền, Đổi trả, Nhật ký, nút Xong.
	_, sh := get(staff, fmt.Sprintf("/deliveries/part/%d", p.ID), nil, hxSell...)
	mustHave(t, "khung thẻ", sh, fmt.Sprintf(`data-part-detail="%d"`, p.ID), `name="`+q+`"`, "Đưa món đã chọn sang Soạn hàng",
		"Tiền · đơn đặt "+b.Code, "Lập phiếu thu", "Đổi trả", "Bớt hàng chưa giao", "Nhật ký", "Khách không lấy", ">Xong<")
	// Tách 4 cây sang Soạn hàng: 200, bảng, X-Part là thẻ mới.
	rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, q: {"4"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data-board") {
		t.Fatalf("tách: %d %s", rec.Code, rec.Body.String())
	}
	prep := onlyPart(t, s, id, booking.ColPrep)
	if rec.Header().Get("X-Part") != fmt.Sprint(prep.ID) || prep.Qty[line].RatString() != "4" {
		t.Errorf("tách: X-Part %q, thẻ Soạn hàng %v", rec.Header().Get("X-Part"), prep.Qty[line])
	}
	// Bấm lại theo version cũ: 409 kèm bảng, không tách thêm.
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, q: {"1"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "data-board") || !strings.Contains(rec.Body.String(), "vừa đổi ở máy khác") {
		t.Errorf("version cũ: %d", rec.Code)
	}
	// Số quá: 422 kèm khung thẻ có câu báo; số 0 = bỏ chọn.
	p = onlyPart(t, s, id, booking.ColOrder)
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, q: {"7"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "data-part-detail") || !strings.Contains(rec.Body.String(), "Số lượng chọn quá số trên thẻ") {
		t.Errorf("số quá: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, q: {"0"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Chọn ít nhất một món") {
		t.Errorf("chọn 0: %d", rec.Code)
	}
	if code, _ := get(staff, "/deliveries/part/987654", nil, hxSell...); code != http.StatusNotFound {
		t.Errorf("thẻ không có: %d", code)
	}
	// Soạn xong; xếp lên xe mới (parts = id:version): X-Run là chuyến mới.
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/ready", prep.ID), url.Values{"v": {vOf(prep)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("soạn xong: %d", rec.Code)
	}
	prep = onlyPart(t, s, id, booking.ColPrep)
	rec = staff.do("POST", "/deliveries/runs", url.Values{"parts": {fmt.Sprintf("%d:%d", prep.ID, prep.Version)}}, hxSell...)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Run") == "" {
		t.Fatalf("xếp lên xe mới: %d", rec.Code)
	}
	run := rec.Header().Get("X-Run")
	_, page = get(staff, "/deliveries", nil)
	mustHave(t, "bảng có chuyến", page, `data-run="`+run+`"`, "trip-1", "Xe đi")
	// Khung chuyến: Người đi giao, Trên xe, Xe đi; Xe đi thiếu người: 422 kèm khung chuyến, câu báo.
	_, rs := get(staff, "/deliveries/run/"+run, nil, hxSell...)
	mustHave(t, "khung chuyến", rs, `data-run-detail="`+run+`"`, "Người đi giao", "data-crew-form", "Trên xe · 1 thẻ", b.Code, "Xe đi", "Bỏ xếp")
	r, _ := booking.GetRun(context.Background(), s.DB, mustInt(t, run))
	rec = staff.do("POST", "/deliveries/run/"+run+"/go", url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `data-run-detail="`+run+`"`) || !strings.Contains(rec.Body.String(), "Chuyến chưa đủ người") {
		t.Errorf("Xe đi thiếu người: %d", rec.Code)
	}
	// Chọn người: lưu ngay, "✓ Đã lưu"; phụ trùng tài xế 422 báo trong khối.
	car, tai, hau := setupFleet(t, s)
	f := url.Values{"method": {"own"}, "vehicle": {fmt.Sprint(car)}, "driver": {fmt.Sprint(tai)}, "helpers": {fmt.Sprint(tai)}, "v": {fmt.Sprint(r.Version)}}
	rec = staff.do("POST", "/deliveries/run/"+run+"/crew", f, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Phụ trùng tài xế") {
		t.Errorf("phụ trùng tài xế: %d", rec.Code)
	}
	f.Set("helpers", fmt.Sprint(hau))
	rec = staff.do("POST", "/deliveries/run/"+run+"/crew", f, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "✓ Đã lưu") || !strings.Contains(rec.Body.String(), "data-run-detail") {
		t.Fatalf("chọn người: %d %s", rec.Code, rec.Body.String())
	}
	// Xe đi theo version cũ: 409; đúng version: thẻ lên Đang giao, có hóa đơn phần.
	if rec := staff.do("POST", "/deliveries/run/"+run+"/go", url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...); rec.Code != http.StatusConflict {
		t.Errorf("Xe đi version cũ: %d", rec.Code)
	}
	r, _ = booking.GetRun(context.Background(), s.DB, mustInt(t, run))
	if rec := staff.do("POST", "/deliveries/run/"+run+"/go", url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("Xe đi: %d %s", rec.Code, rec.Body.String())
	}
	road := onlyPart(t, s, id, booking.ColRoad)
	if road.SaleOrderID == nil {
		t.Fatal("Xe đi: thẻ chưa có hóa đơn phần")
	}
	_, sh = get(staff, fmt.Sprintf("/deliveries/part/%d", road.ID), nil, hxSell...)
	mustHave(t, "khung thẻ Đang giao", sh, "Hàng trên xe · nhập số giao được", "Giao xong", "Chỉ giao số đã nhập",
		fmt.Sprintf(`href="/sales/%d/print"`, *road.SaleOrderID), "Chuyến "+fmt.Sprint(r.No))
	// Giao xong, liên ký.
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/deliver", road.ID), url.Values{"v": {vOf(road)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("giao xong: %d", rec.Code)
	}
	done := onlyPart(t, s, id, booking.ColDone)
	_, page = get(staff, "/deliveries", nil)
	mustHave(t, "bảng sau giao", page, fmt.Sprintf(`data-part="%d"`, done.ID), "chưa nhận liên ký")
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/sign", done.ID), url.Values{"v": {vOf(done)}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("liên ký: %d", rec.Code)
	}
	if done = onlyPart(t, s, id, booking.ColDone); !done.Signed {
		t.Error("liên ký chưa ghi")
	}
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/sign", done.ID), url.Values{"v": {vOf(done)}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("liên ký lần hai: %d, muốn 422", rec.Code)
	}
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Lên xe một phần từ khung thẻ, rút khỏi xe, bỏ xếp, thêm vào chuyến, lùi chuyến, giao thiếu.
func TestDD6_Web_LenXeMotPhanGiaoThieu(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	id := webBooking(t, s, staff, pid, "10", "0")
	line := lineOf(t, s, id)
	q := fmt.Sprintf("q[%d]", line)
	p := onlyPart(t, s, id, booking.ColOrder)
	staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, "v": {vOf(p)}}, hxSell...) // cả thẻ
	p = onlyPart(t, s, id, booking.ColPrep)
	// Lên xe mới 3 cây: thẻ 3 cây trên chuyến, 7 cây ở lại.
	rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/run", p.ID), url.Values{"run": {"new"}, q: {"3"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Run") == "" || rec.Header().Get("X-Part") == "" {
		t.Fatalf("lên xe mới: %d %v", rec.Code, rec.Header())
	}
	run := mustInt(t, rec.Header().Get("X-Run"))
	on, err := booking.GetPart(context.Background(), s.DB, mustInt(t, rec.Header().Get("X-Part")))
	if err != nil || on.RunID == nil || *on.RunID != run || on.Qty[line].RatString() != "3" {
		t.Fatalf("thẻ trên xe: %+v %v", on, err)
	}
	// Thẻ còn lại lên chuyến đó (run=id): gom lại thành 10 cây trên chuyến.
	ps, _ := booking.Parts(context.Background(), s.DB, id)
	var rest *booking.Part
	for i := range ps {
		if ps[i].Col == booking.ColPrep && ps[i].RunID == nil {
			rest = &ps[i]
		}
	}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/run", rest.ID), url.Values{"run": {fmt.Sprint(run)}, "v": {vOf(rest)}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("lên chuyến có sẵn: %d %s", rec.Code, rec.Body.String())
	}
	on = onlyPart(t, s, id, booking.ColPrep)
	if on.RunID == nil || on.Qty[line].RatString() != "10" {
		t.Errorf("gom trên chuyến: %+v", on)
	}
	// Rút khỏi xe: chuyến rỗng thì mất.
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/unrun", on.ID), url.Values{"v": {vOf(on)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("rút khỏi xe: %d", rec.Code)
	}
	if _, err := booking.GetRun(context.Background(), s.DB, run); err != booking.ErrNotFound {
		t.Errorf("chuyến rỗng còn: %v", err)
	}
	// Xếp lại, thêm vào chuyến bằng /run/{id}/add, bỏ xếp.
	on = onlyPart(t, s, id, booking.ColPrep)
	id2 := webBooking(t, s, staff, pid, "2", "0")
	o2 := onlyPart(t, s, id2, booking.ColOrder)
	staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", o2.ID), url.Values{"to": {"prep"}, "v": {vOf(o2)}}, hxSell...)
	o2 = onlyPart(t, s, id2, booking.ColPrep)
	rec = staff.do("POST", "/deliveries/runs", url.Values{"parts": {fmt.Sprintf("%d:%d", on.ID, on.Version)}}, hxSell...)
	run = mustInt(t, rec.Header().Get("X-Run"))
	r, _ := booking.GetRun(context.Background(), s.DB, run)
	rec = staff.do("POST", fmt.Sprintf("/deliveries/run/%d/add", run), url.Values{"parts": {fmt.Sprintf("%d:%d", o2.ID, o2.Version)}, "v": {fmt.Sprint(r.Version)}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("thêm vào chuyến: %d %s", rec.Code, rec.Body.String())
	}
	if r, _ = booking.GetRun(context.Background(), s.DB, run); len(r.Parts) != 2 {
		t.Errorf("chuyến sau thêm: %v", r.Parts)
	}
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/run/%d/break", run), url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("bỏ xếp: %d", rec.Code)
	}
	if _, err := booking.GetRun(context.Background(), s.DB, run); err != booking.ErrNotFound {
		t.Errorf("bỏ xếp: chuyến còn: %v", err)
	}
	// Xếp, chọn người, soạn xong, Xe đi, Lùi chuyến, Xe đi lại, giao thiếu 6 cây.
	car, tai, _ := setupFleet(t, s)
	on = onlyPart(t, s, id, booking.ColPrep)
	staff.do("POST", fmt.Sprintf("/deliveries/part/%d/ready", on.ID), url.Values{"v": {vOf(on)}}, hxSell...)
	on = onlyPart(t, s, id, booking.ColPrep)
	run = mustInt(t, staff.do("POST", "/deliveries/runs", url.Values{"parts": {fmt.Sprintf("%d:%d", on.ID, on.Version)}}, hxSell...).Header().Get("X-Run"))
	r, _ = booking.GetRun(context.Background(), s.DB, run)
	staff.do("POST", fmt.Sprintf("/deliveries/run/%d/crew", run), url.Values{"method": {"own"}, "vehicle": {fmt.Sprint(car)}, "driver": {fmt.Sprint(tai)}, "v": {fmt.Sprint(r.Version)}}, hxSell...)
	r, _ = booking.GetRun(context.Background(), s.DB, run)
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/run/%d/go", run), url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("Xe đi: %d %s", rec.Code, rec.Body.String())
	}
	r, _ = booking.GetRun(context.Background(), s.DB, run)
	_, rs := get(staff, fmt.Sprintf("/deliveries/run/%d", run), nil, hxSell...)
	mustHave(t, "khung chuyến đang giao", rs, "Lùi chuyến", "Đang giao")
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/run/%d/back", run), url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("lùi chuyến: %d %s", rec.Code, rec.Body.String())
	}
	r, _ = booking.GetRun(context.Background(), s.DB, run)
	staff.do("POST", fmt.Sprintf("/deliveries/run/%d/go", run), url.Values{"v": {fmt.Sprint(r.Version)}}, hxSell...)
	road := onlyPart(t, s, id, booking.ColRoad)
	// Giao thiếu: số quá 422 kèm khung thẻ; 4 cây giao được, 6 cây về Đơn đặt.
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/short", road.ID), url.Values{q: {"11"}, "v": {vOf(road)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số giao được quá số trên thẻ") || !strings.Contains(rec.Body.String(), "data-part-detail") {
		t.Errorf("giao thiếu số quá: %d", rec.Code)
	}
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/short", road.ID), url.Values{q: {"4"}, "v": {vOf(road)}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("giao thiếu: %d %s", rec.Code, rec.Body.String())
	}
	if d, o := onlyPart(t, s, id, booking.ColDone), onlyPart(t, s, id, booking.ColOrder); d.Qty[line].RatString() != "4" || o.Qty[line].RatString() != "6" {
		t.Errorf("giao thiếu: xong %v, về Đơn đặt %v", d.Qty[line], o.Qty[line])
	}
	// Lùi thẻ đã xong (trong ngày): về Đang giao.
	d := onlyPart(t, s, id, booking.ColDone)
	if rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/back", d.ID), url.Values{"v": {vOf(d)}}, hxSell...); rec.Code != http.StatusOK {
		t.Errorf("lùi thẻ xong: %d %s", rec.Code, rec.Body.String())
	}
	onlyPart(t, s, id, booking.ColRoad)
}

// Khối Tiền: phiếu thu của đơn đặt, bớt hàng chưa giao, khách không lấy; trả hàng đã giao mở phiếu đổi trả 002.
func TestDD6_Web_TienDoiTra(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	id := webBooking(t, s, staff, pid, "5", "100.000")
	b, _ := booking.Get(context.Background(), s.DB, id)
	line := lineOf(t, s, id)
	q := fmt.Sprintf("q[%d]", line)
	p := onlyPart(t, s, id, booking.ColOrder)
	_, sh := get(staff, fmt.Sprintf("/deliveries/part/%d", p.ID), nil, hxSell...)
	mustHave(t, "khối Tiền", sh, "Cả đơn <b>600.000</b>", "đã trả <b>100.000</b>", "Còn nợ 500.000", "(tính tới hết phần này)", fmt.Sprintf(`action="/deliveries/booking/%d/pay"`, id),
		fmt.Sprintf(`name="v" value="%d"`, b.Version))
	// Phiếu thu: version đơn đặt cũ 409; số quá 422 kèm khung thẻ; đúng: 200, khung thẻ có dòng phiếu thu.
	pay := func(amount, v string) *httpRec {
		return wrap(staff.do("POST", fmt.Sprintf("/deliveries/booking/%d/pay", id), url.Values{"amount": {amount}, "method": {"cash"}, "v": {v}, "part": {fmt.Sprint(p.ID)}}, hxSell...))
	}
	if rec := pay("50.000", fmt.Sprint(b.Version+1)); rec.Code != http.StatusConflict {
		t.Errorf("phiếu thu version cũ: %d", rec.Code)
	}
	if rec := pay("600.000", fmt.Sprint(b.Version)); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body, "Đơn chỉ còn phải trả 500.000") || !strings.Contains(rec.Body, "data-part-detail") {
		t.Errorf("phiếu thu quá: %d", rec.Code)
	}
	if rec := pay("50.000", fmt.Sprint(b.Version)); rec.Code != http.StatusOK || !strings.Contains(rec.Body, "data-part-detail") || !strings.Contains(rec.Body, "TN") {
		t.Fatalf("phiếu thu: %d %s", rec.Code, rec.Body)
	}
	if m, _ := booking.GetMoney(context.Background(), s.DB, id); m.Paid != 150000 {
		t.Errorf("đã trả: %d", m.Paid)
	}
	// Bớt hàng chưa giao: không lý do 422; bớt 1 cây.
	p = onlyPart(t, s, id, booking.ColOrder)
	rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/reduce", p.ID), url.Values{q: {"1"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Bớt hàng phải ghi lý do") {
		t.Errorf("bớt không lý do: %d", rec.Code)
	}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/part/%d/reduce", p.ID), url.Values{q: {"1"}, "reason": {"khách đổi ý"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("bớt: %d %s", rec.Code, rec.Body.String())
	}
	if p = onlyPart(t, s, id, booking.ColOrder); p.Qty[line].RatString() != "4" {
		t.Errorf("sau bớt: %v", p.Qty[line])
	}
	// Khách không lấy: hoàn 150.000 tiền mặt; đơn đặt đóng, thẻ rời bảng.
	b, _ = booking.Get(context.Background(), s.DB, id)
	rec = staff.do("POST", fmt.Sprintf("/deliveries/booking/%d/notake", id), url.Values{"reason": {"mua chỗ khác"}, "refund": {"200.000"}, "refund_method": {"cash"}, "v": {fmt.Sprint(b.Version)}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Chỉ hoàn được tối đa 150.000") {
		t.Errorf("hoàn quá: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", fmt.Sprintf("/deliveries/booking/%d/notake", id), url.Values{"reason": {"mua chỗ khác"}, "refund": {"150.000"}, "refund_method": {"cash"}, "v": {fmt.Sprint(b.Version)}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data-board") {
		t.Fatalf("khách không lấy: %d %s", rec.Code, rec.Body.String())
	}
	if b, _ = booking.Get(context.Background(), s.DB, id); b.Status != "no_take" {
		t.Errorf("đơn đặt: %s", b.Status)
	}
	if _, page := get(staff, "/deliveries", nil); strings.Contains(page, fmt.Sprintf(`data-part="%d"`, p.ID)) {
		t.Error("khách không lấy: thẻ còn trên bảng")
	}
}

// Trả hàng đã giao: khung thẻ có nút mở phiếu đổi trả trên hóa đơn phần; Khách hẹn lấy: Khách đã lấy, không lên xe.
func TestDD6_Web_TraHangKhachLay(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	id := webBookingShip(t, s, staff, pid, "2", "0", url.Values{"method": {"pickup"}, "later": {"1"}})
	line := lineOf(t, s, id)
	p := onlyPart(t, s, id, booking.ColOrder)
	staff.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, "v": {vOf(p)}}, hxSell...)
	p = onlyPart(t, s, id, booking.ColPrep)
	_, page := get(staff, "/deliveries", nil)
	card := regexp.MustCompile(`(?s)<article[^>]*data-part="` + fmt.Sprint(p.ID) + `".*?</article>`).FindString(page)
	mustHave(t, "thẻ hẹn lấy", card, "khách lấy", "Khách đã lấy")
	if strings.Contains(card, "data-pick") {
		t.Error("thẻ hẹn lấy có ô chọn xếp xe")
	}
	rec := staff.do("POST", fmt.Sprintf("/deliveries/part/%d/pickup", p.ID), url.Values{fmt.Sprintf("q[%d]", line): {"2"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("khách đã lấy: %d %s", rec.Code, rec.Body.String())
	}
	d := onlyPart(t, s, id, booking.ColDone)
	_, sh := get(staff, fmt.Sprintf("/deliveries/part/%d", d.ID), nil, hxSell...)
	mustHave(t, "khung thẻ đã lấy", sh, fmt.Sprintf(`href="/sales/%d/return"`, *d.SaleOrderID), "Trả hàng đã giao")
	if strings.Contains(sh, "Bớt hàng chưa giao") {
		t.Error("thẻ đã giao mà có Bớt hàng chưa giao")
	}
}

type httpRec struct {
	Code int
	Body string
}

func wrap(r *httptest.ResponseRecorder) *httpRec {
	return &httpRec{Code: r.Code, Body: r.Body.String()}
}

// Câu chuyện 6 tiêu chí 2 (so bản vẽ 12): thẻ chưa có hóa đơn cũng hiện còn nợ, cùng số với khung thẻ ("tính tới hết
// phần này"): 10 cây × 120.000, trả trước 500.000; tách 4 cây sang Soạn hàng: thẻ 6 cây còn nợ 220.000 (720.000 −
// 500.000), thẻ 4 cây đủ (480.000 ≤ 500.000) [BH-06].
func TestDD6_Web_TheConNo(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	id := webBooking(t, s, staff, pid, "10", "500000")
	line := lineOf(t, s, id)
	p := onlyPart(t, s, id, booking.ColOrder)
	prep, err := booking.Move(ctx, s.DB, chuUser(t, s), s.Now(), p.ID, p.Version, booking.ColPrep, map[int64]*big.Rat{line: big.NewRat(4, 1)})
	if err != nil {
		t.Fatal(err)
	}
	_, page := get(staff, "/deliveries", nil)
	card := func(pid int64) string {
		return regexp.MustCompile(fmt.Sprintf(`(?s)<article class="tk[^"]*" data-part="%d".*?</article>`, pid)).FindString(page)
	}
	if c := card(p.ID); !strings.Contains(c, "Còn nợ 220.000") {
		t.Errorf("thẻ 6 cây: %q, muốn Còn nợ 220.000", c)
	}
	if c := card(prep.ID); c == "" || strings.Contains(c, "Còn nợ") {
		t.Errorf("thẻ 4 cây (trả trước đủ): %q", c)
	}
	_, sheet := get(staff, fmt.Sprintf("/deliveries/part/%d", p.ID), nil)
	mustHave(t, "khung thẻ 6 cây", sheet, "Còn nợ 220.000")
}
