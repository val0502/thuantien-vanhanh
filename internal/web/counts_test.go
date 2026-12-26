package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/inventory"
	"thuantien/internal/purchasing"
	"thuantien/internal/sales"
	"thuantien/internal/stockcount"
	"thuantien/internal/units"
)

// Trang Kiểm kho (specs/006-nhap-hang câu chuyện 5, T015; giao-dien.md mục nhập hàng 5) [KH-04].

type kkFx struct {
	*pnFx
	cat int64
}

// newKkFx: SH-2X4-12 (1 cây = 6 m, 5,787 kg/cây) tồn 35 cây giá vốn 100.000.
func newKkFx(t *testing.T) *kkFx {
	t.Helper()
	f := &kkFx{pnFx: newPnFx(t)}
	ctx := context.Background()
	if _, err := purchasing.CreatePurchase(ctx, f.s.DB, chuUser(t, f.s), f.s.Now(), purchasing.Input{SupplierID: f.sup.ID, ReceivedOn: f.s.Now(),
		FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("35"), Amount: 3500000}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DB.QueryRow(ctx, `SELECT category_id FROM products WHERE id = $1`, f.sh).Scan(&f.cat); err != nil {
		t.Fatal(err)
	}
	return f
}

// start mở phiếu kiểm SH-2X4-12 qua trang, trả đường dẫn phiếu.
func (f *kkFx) start(t *testing.T) string {
	t.Helper()
	rec := f.staff.do("POST", "/counts", url.Values{"product": {id64(f.sh)}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/counts/") {
		t.Fatalf("bắt đầu kiểm: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	return rec.Header().Get("Location")
}

func (f *kkFx) lineID(t *testing.T, path string) string {
	t.Helper()
	_, body := get(f.staff, path, nil)
	m := regexp.MustCompile(`data-kk-line="(\d+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("phiếu không có dòng:\n%s", body)
	}
	return m[1]
}

func kkRowHTML(t *testing.T, body, lid string) string {
	t.Helper()
	row := regexp.MustCompile(`(?s)<tr[^>]*data-kk-line="` + lid + `".*?</tr>`).FindString(body)
	if row == "" {
		t.Fatalf("không có dòng %s:\n%s", lid, body)
	}
	return row
}

// 5.1: trang Kiểm kho: danh sách phiếu, bảng nhóm · kiểm lần cuối, Phiếu kiểm mới chọn nhóm; Bắt đầu kiểm mở phiếu.
func TestKH4_Web_1_TrangKiemKho(t *testing.T) {
	f := newKkFx(t)
	code, body := get(f.staff, "/counts", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	for _, want := range []string{"Kiểm kho", "Phiếu kiểm mới", "Bắt đầu kiểm", "Hàng theo nhóm · kiểm lần cuối", "chưa kiểm",
		`<option value="` + id64(f.cat) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	if h := header(t, body); !strings.Contains(h, `href="/counts"`) {
		t.Error("menu phải có Kiểm kho")
	}
	rec := f.staff.do("POST", "/counts", url.Values{"category": {id64(f.cat)}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("bắt đầu kiểm nhóm: %d %s", rec.Code, rec.Body.String())
	}
	path := rec.Header().Get("Location")
	_, body = get(f.staff, path, nil)
	for _, want := range []string{"KK000001", "đang kiểm", "SH-2X4-12", "35", "đang chạy theo bán", "Bỏ phiếu", "Gửi chủ duyệt"} {
		if !strings.Contains(body, want) {
			t.Errorf("phiếu mới thiếu %q", want)
		}
	}
	_, body = get(f.staff, "/counts", nil)
	if !regexp.MustCompile(`(?s)data-kk="KK000001".*?đang kiểm`).MatchString(body) {
		t.Error("danh sách phải có KK000001 đang kiểm")
	}
	rec = f.staff.do("POST", "/counts", url.Values{"category": {id64(f.cat)}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đang ở KK000001") {
		t.Errorf("hàng đang ở phiếu khác: %d", rec.Code)
	}
}

// 5.2–5.5: gõ số đếm khác tồn máy mà chưa chọn lý do: dòng giữ số vừa gõ, hiện lệch, chờ lý do, chưa lưu; chọn lý do
// thì lưu, tồn máy "lấy lúc nhập số đếm". Lệch thành tiền chỉ người xem giá vốn. Đếm theo m, theo kg.
func TestKH4_Web_2_NhapSoDem(t *testing.T) {
	f := newKkFx(t)
	path := f.start(t)
	lid := f.lineID(t, path)
	post := func(c *client, v url.Values) (int, string) {
		rec := c.do("POST", path+"/lines/"+lid, v)
		return rec.Code, rec.Body.String()
	}
	code, row := post(f.staff, url.Values{"qty": {"30"}, "unit": {""}, "reason": {""}})
	if code != http.StatusOK || !strings.Contains(row, `data-pending="1"`) || !strings.Contains(row, `value="30"`) || !strings.Contains(row, "-5") ||
		!strings.Contains(row, "chọn lý do") || !strings.Contains(row, "Hao cắt hoặc đo không chính xác") {
		t.Errorf("chờ lý do: %d\n%s", code, row)
	}
	if c, _ := stockcount.Get(context.Background(), f.s.DB, countID(t, path)); c.Lines[0].Qty != nil {
		t.Error("dòng chờ lý do không được lưu")
	}
	code, row = post(f.staff, url.Values{"qty": {"30"}, "unit": {""}, "reason": {stockcount.ReasonLost}})
	if code != http.StatusOK || strings.Contains(row, `data-pending="1"`) || !strings.Contains(row, "lấy lúc nhập số đếm") ||
		!regexp.MustCompile(`<option[^>]*selected[^>]*>Mất</option>`).MatchString(row) {
		t.Errorf("đã lưu: %d\n%s", code, row)
	}
	if strings.Contains(row, "500.000") {
		t.Error("nhân viên không được thấy lệch thành tiền")
	}
	if _, body := get(f.staff, path, nil); strings.Contains(body, "500.000") || strings.Contains(body, "Lệch thành tiền") {
		t.Error("trang phiếu của nhân viên không được có lệch thành tiền")
	}
	if _, body := get(f.owner, path, nil); !strings.Contains(kkRowHTML(t, body, lid), "-500.000") {
		t.Errorf("chủ thấy lệch thành tiền -500.000:\n%s", kkRowHTML(t, body, lid))
	}
	code, row = post(f.staff, url.Values{"qty": {"210"}, "unit": {id64(f.meter)}, "reason": {""}})
	if code != http.StatusOK || !strings.Contains(row, "= 35 cây") || strings.Contains(row, `data-pending="1"`) {
		t.Errorf("210 m = 35 cây, khớp: %d\n%s", code, row)
	}
	code, row = post(f.staff, url.Values{"qty": {"57,87"}, "unit": {"kg"}, "est": {"1"}, "reason": {stockcount.ReasonLost}})
	if code != http.StatusOK || !strings.Contains(row, "= 10 cây") || !regexp.MustCompile(`name="est"[^>]*checked`).MatchString(row) {
		t.Errorf("57,87 kg = 10 cây, ước tính: %d\n%s", code, row)
	}
	code, row = post(f.staff, url.Values{"qty": {"-1"}, "unit": {""}})
	if code != http.StatusUnprocessableEntity || !strings.Contains(row, "Số đếm không được âm") || !strings.Contains(row, `value="-1"`) {
		t.Errorf("số âm: %d\n%s", code, row)
	}
	code, row = post(f.staff, url.Values{"qty": {""}})
	if code != http.StatusOK || !strings.Contains(row, "đang chạy theo bán") {
		t.Errorf("xóa số đếm: %d\n%s", code, row)
	}
}

func countID(t *testing.T, path string) int64 {
	t.Helper()
	var id int64
	for _, ch := range strings.TrimPrefix(path, "/counts/") {
		id = id*10 + int64(ch-'0')
	}
	return id
}

// 5.6, 5.7: Gửi chủ duyệt: phiếu chỉ xem; nhân viên không thấy Duyệt, gửi Duyệt bị chặn; chủ Trả lại, Duyệt; bán
// sau lúc đếm vẫn tính.
func TestKH4_Web_3_GuiDuyet(t *testing.T) {
	f := newKkFx(t)
	path := f.start(t)
	lid := f.lineID(t, path)
	if rec := f.staff.do("POST", path+"/send", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Chưa đếm dòng nào") {
		t.Errorf("gửi khi chưa đếm: %d", rec.Code)
	}
	if rec := f.staff.do("POST", path+"/lines/"+lid, url.Values{"qty": {"30"}, "reason": {stockcount.ReasonLost}}); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if rec := f.staff.do("POST", path+"/send", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("gửi: %d %s", rec.Code, rec.Body.String())
	}
	_, body := get(f.staff, path, nil)
	if !strings.Contains(body, "chờ chủ duyệt") || strings.Contains(body, `name="qty"`) || strings.Contains(body, path+`/approve"`) {
		t.Errorf("nhân viên xem phiếu chờ duyệt:\n%s", body)
	}
	if rec := f.staff.do("POST", path+"/approve", nil); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên duyệt: %d", rec.Code)
	}
	_, body = get(f.owner, path, nil)
	if !strings.Contains(body, path+`/approve"`) || !strings.Contains(body, path+`/back"`) || !strings.Contains(body, "Trả lại người kiểm") {
		t.Error("chủ phải có Duyệt, Trả lại người kiểm")
	}
	if rec := f.owner.do("POST", path+"/back", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("trả lại: %d", rec.Code)
	}
	if _, body = get(f.staff, path, nil); !strings.Contains(body, `name="qty"`) {
		t.Error("trả lại thì sửa được")
	}
	f.staff.do("POST", path+"/send", nil)
	sell(t, f.s, f.sh, "2")
	if rec := f.owner.do("POST", path+"/approve", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("duyệt: %d %s", rec.Code, rec.Body.String())
	}
	lv, _ := inventory.Stock(context.Background(), f.s.DB, []int64{f.sh})
	if lv[f.sh].Qty.Cmp(units.MustDecimal("28")) != 0 {
		t.Errorf("tồn sau duyệt %v, muốn 28", lv[f.sh].Qty)
	}
	if _, body = get(f.staff, path, nil); !strings.Contains(body, "đã duyệt") {
		t.Error("phiếu đã duyệt")
	}
}

// 5.8 và thêm hàng lẻ: thêm một hàng bằng mã; Bỏ phiếu xóa phiếu, về trang Kiểm kho.
func TestKH4_Web_4_ThemHangVaBoPhieu(t *testing.T) {
	f := newKkFx(t)
	path := f.start(t)
	if rec := f.staff.do("POST", path+"/lines", url.Values{"product": {id64(f.ton)}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("thêm hàng: %d %s", rec.Code, rec.Body.String())
	}
	if _, body := get(f.staff, path, nil); !strings.Contains(body, "TON-HS-PHANG-4D") {
		t.Error("phiếu phải có hàng vừa thêm")
	}
	if rec := f.staff.do("POST", path+"/drop", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/counts" {
		t.Fatalf("bỏ phiếu: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if code, _ := get(f.staff, path, nil); code != http.StatusNotFound {
		t.Errorf("phiếu đã bỏ: %d", code)
	}
}

// sell bán qty đơn vị cơ bản của hàng, trả tiền mặt đủ.
func sell(t *testing.T, s *Server, product int64, qty string) {
	t.Helper()
	price := int64(100000)
	if _, err := sales.Create(context.Background(), s.DB, chuUser(t, s), s.Now(), sales.OrderInput{Cash: 1 << 40,
		Lines: []sales.LineInput{{ProductID: product, Qty: units.MustDecimal(qty), Price: &price}}}); err != nil {
		t.Fatal(err)
	}
}
