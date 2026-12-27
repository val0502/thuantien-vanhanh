package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
	"thuantien/internal/purchasing"
	"thuantien/internal/units"
)

// Trang Phiếu nhập mới (specs/006-nhap-hang câu chuyện 1, T009) [NH-01, NH-02, NH-03].

// pnFx: máy chủ test, danh mục nhỏ (SH-2X4-12 1 cây = 6 m, trọng lượng đặt 5,787 kg/cây như ví dụ đặc tả;
// TON-HS-PHANG-4D chưa có trọng lượng) và một NCC.
type pnFx struct {
	s            *Server
	owner, staff *client // staff: Thủ kho (lập phiếu nhập, phiếu kiểm; không xem giá vốn, không hủy, không duyệt)
	manager      *client // Quản lý (hủy phiếu nhập)
	sup          *purchasing.Supplier
	sh, ton      int64
	meter        int64
}

func newPnFx(t *testing.T) *pnFx {
	t.Helper()
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	staff := loginRole(t, s, "thukho", auth.RoleStorekeeper)
	f := &pnFx{s: s, owner: owner, staff: staff, manager: loginRole(t, s, "quanly", auth.RoleManager), sh: productID(t, s, "SH-2X4-12"), ton: productID(t, s, "TON-HS-PHANG-4D")}
	f.meter = meterUnit(t, s, f.sh)
	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET weight_kg = 5.787 WHERE id = $1`, f.sh); err != nil {
		t.Fatal(err)
	}
	var err error
	if f.sup, err = purchasing.CreateSupplier(context.Background(), s.DB, chuUser(t, s), s.Now(), purchasing.SupplierInput{Name: "Thép Miền Tây"}); err != nil {
		t.Fatal(err)
	}
	return f
}

type pnLine struct{ product, unit, qty, kg, amount string }

// form dựng biểu mẫu phiếu nhập; kg khác "" là ô kg đã gõ (kgset=1).
func (f *pnFx) form(mode, perKg, total string, lines ...pnLine) url.Values {
	v := url.Values{"supplier": {fmt.Sprint(f.sup.ID)}, "received_on": {"2026-12-26"}, "freight_mode": {mode},
		"freight_per_kg": {perKg}, "freight_total": {total}, "pay_method": {"cash"}, "freight_method": {"cash"}}
	for _, l := range lines {
		set := ""
		if l.kg != "" {
			set = "1"
		}
		v["product"] = append(v["product"], l.product)
		v["unit"] = append(v["unit"], l.unit)
		v["qty"] = append(v["qty"], l.qty)
		v["kg"] = append(v["kg"], l.kg)
		v["kgset"] = append(v["kgset"], set)
		v["amount"] = append(v["amount"], l.amount)
	}
	return v
}

func (f *pnFx) preview(c *client, v url.Values) string {
	c.t.Helper()
	rec := c.do("POST", "/purchases/preview", v)
	if rec.Code != http.StatusOK {
		c.t.Fatalf("xem trước: %d %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func id64(id int64) string { return fmt.Sprint(id) }

// lineHTML cắt phần HTML của dòng thứ i (data-line="i").
func lineHTML(t *testing.T, body string, i int) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<tr class="pn-line[^"]*" data-line="` + fmt.Sprint(i) + `">.*?</tr>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("không thấy dòng %d:\n%s", i, body)
	}
	return m
}

// Khung trang: NCC là ô chọn có dòng cuối "+ Thêm nhà cung cấp mới…", ngày nhập là ô chọn ngày, hai cách tính
// tiền xe, nút Lưu; mọi tài khoản bán hàng mở được.
func TestNH1_Web_TrangMoi(t *testing.T) {
	f := newPnFx(t)
	code, body := get(f.staff, "/purchases/new", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	for _, want := range []string{"Phiếu nhập mới", `<option value="new">+ Thêm nhà cung cấp mới…</option>`, f.sup.Code + " · Thép Miền Tây",
		`type="date" name="received_on"`, "Theo kg", "Tổng tiền", "Lưu phiếu nhập", "Đã trả tiền xe", "Trả ngay", `data-pn-find`} {
		if !strings.Contains(body, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	if h := header(t, body); !strings.Contains(h, `href="/purchases"`) || !strings.Contains(h, "Nhập hàng") { // mở danh sách (4.1)
		t.Error("menu phải có Nhập hàng")
	}
	if !regexp.MustCompile(`<option value="new">\+ Thêm nhà cung cấp mới…</option>\s*</select>`).MatchString(body) {
		t.Error(`"+ Thêm nhà cung cấp mới…" phải là dòng cuối ô chọn NCC`)
	}
}

// 1.1, 1.2, 1.3, 1.4: nhãn dưới ô kg (ô kg không có dấu chấm ngăn nghìn: "1.100" là 1,1 theo luật đọc số lượng), số quy đổi dưới số lượng, tiền xe, giá vốn một đơn vị; dòng Tổng tách khỏi ô
// thêm hàng.
func TestNH1_Web_NhanDong(t *testing.T) {
	f := newPnFx(t)
	body := f.preview(f.staff, f.form("kg", "150", "",
		pnLine{id64(f.sh), "0", "200", "", "23.576.000"},
		pnLine{id64(f.sh), id64(f.meter), "12", "", "200.000"},
		pnLine{id64(f.sh), "0", "200", "1100", "23.576.000"}))
	l0 := lineHTML(t, body, 0)
	for _, want := range []string{`value="1157,4"`, "theo barem", "173.610", "118.748"} {
		if !strings.Contains(l0, want) {
			t.Errorf("dòng 1 thiếu %q:\n%s", want, l0)
		}
	}
	if strings.Contains(l0, "pn-kg-edited") {
		t.Error("dòng theo barem không được tô ô kg đã sửa")
	}
	if l1 := lineHTML(t, body, 1); !strings.Contains(l1, "= 2 cây") {
		t.Errorf("dòng mét phải ghi quy đổi \"= 2 cây\":\n%s", l1)
	}
	if l0 := lineHTML(t, body, 0); strings.Contains(l0, "= 200 cây") {
		t.Error("dòng đơn vị cơ bản không ghi quy đổi")
	}
	l2 := lineHTML(t, body, 2)
	for _, want := range []string{"pn-kg-edited", "nhẹ hơn barem 5,0%", "165.000"} {
		if !strings.Contains(l2, want) {
			t.Errorf("dòng kg sửa thiếu %q:\n%s", want, l2)
		}
	}
	add := regexp.MustCompile(`(?s)<tr class="pn-add">.*?</tr>`).FindString(body)
	foot := regexp.MustCompile(`(?s)<tfoot>.*?</tfoot>`).FindString(body)
	if add == "" || foot == "" || strings.Contains(add, "Tổng") || !strings.Contains(foot, "Tổng 3 dòng") {
		t.Errorf("ô thêm hàng và dòng Tổng phải tách riêng:\nthêm: %s\ntổng: %s", add, foot)
	}
	if !strings.Contains(foot, "2.268,974 kg") { // 1.157,4 + 12 m (2 cây × 5,787 = 11,574) + 1.100
		t.Errorf("dòng Tổng thiếu tổng kg 2.268,974:\n%s", foot)
	}
}

// 1.6, 1.7: dòng chưa có trọng lượng: có tiền xe thì báo đỏ "chưa có trọng lượng: gõ kg"; tiền xe 0 thì chỉ ghi
// "không có tiền xe: không cần kg".
func TestNH1_Web_ChuaCoTrongLuong(t *testing.T) {
	f := newPnFx(t)
	body := f.preview(f.staff, f.form("total", "", "50.000", pnLine{id64(f.sh), "0", "10", "", "1.000.000"},
		pnLine{id64(f.ton), "0", "30", "", "2.000.000"}))
	if l := lineHTML(t, body, 1); !strings.Contains(l, `class="pn-hint pn-bad">chưa có trọng lượng: gõ kg`) {
		t.Errorf("có tiền xe mà thiếu kg phải báo đỏ:\n%s", l)
	}
	body = f.preview(f.staff, f.form("total", "", "0", pnLine{id64(f.sh), "0", "10", "", "1.000.000"},
		pnLine{id64(f.ton), "0", "30", "", "2.000.000"}))
	l := lineHTML(t, body, 1)
	if strings.Contains(l, "chưa có trọng lượng") || !strings.Contains(l, "không có tiền xe: không cần kg") {
		t.Errorf("tiền xe 0:\n%s", l)
	}
}

// FR-413: nhân viên không nhận số giá vốn bình quân (vốn hiện tại, vốn mới) trong HTML; chủ thấy.
func TestNH1_Web_NhanVienKhongThayVon(t *testing.T) {
	f := newPnFx(t)
	ctx := context.Background()
	if _, err := purchasing.CreatePurchase(ctx, f.s.DB, chuUser(t, f.s), f.s.Now(), purchasing.Input{SupplierID: f.sup.ID,
		ReceivedOn: f.s.Now(), FreightMode: purchasing.FreightTotal,
		Lines: []purchasing.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("10"), Amount: 1111110}}}); err != nil {
		t.Fatal(err)
	}
	if lv, _ := inventory.Stock(ctx, f.s.DB, []int64{f.sh}); lv[f.sh].Avg == nil || lv[f.sh].Avg.Cmp(units.MustDecimal("111111")) != 0 {
		t.Fatalf("chuẩn bị: vốn %v", lv[f.sh].Avg)
	}
	v := f.form("total", "", "0", pnLine{id64(f.sh), "0", "10", "", "1.300.000"})
	staff := f.preview(f.staff, v)
	if strings.Contains(staff, "111.111") || strings.Contains(staff, "120.556") || strings.Contains(staff, "vốn mới") {
		t.Errorf("nhân viên nhận số giá vốn:\n%s", lineHTML(t, staff, 0))
	}
	if !strings.Contains(lineHTML(t, staff, 0), "tồn 10 cây") {
		t.Error("nhân viên vẫn thấy tồn")
	}
	owner := f.preview(f.owner, v)
	l := lineHTML(t, owner, 0)
	if !strings.Contains(l, "vốn 111.111/cây") || !strings.Contains(l, "vốn mới 120.556") { // (10×111.111 + 10×130.000) ÷ 20
		t.Errorf("chủ phải thấy vốn hiện tại và vốn mới:\n%s", l)
	}
}

// 1.8, 1.9, 1.10: Lưu: mã PN, tồn cộng, phiếu chi trả ngay và tiền xe; về trang mới báo đã lưu.
func TestNH1_Web_Luu(t *testing.T) {
	f := newPnFx(t)
	v := f.form("kg", "150", "", pnLine{id64(f.sh), "0", "200", "", "23.576.000"})
	v.Set("invoice", "HD 0004521")
	v.Set("pay_now", "3.576.000")
	v.Set("freight_paid", "1")
	v.Set("freight_method", "transfer")
	rec := f.staff.do("POST", "/purchases", v)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/purchases/new?saved=") {
		t.Fatalf("lưu: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	_, body := get(f.staff, rec.Header().Get("Location"), nil)
	if !strings.Contains(body, "Đã lưu PN000001") || !strings.Contains(body, "còn nợ 20.000.000") {
		t.Errorf("trang sau khi lưu:\n%s", body)
	}
	ctx := context.Background()
	lv, _ := inventory.Stock(ctx, f.s.DB, []int64{f.sh})
	if lv[f.sh].Qty.Cmp(units.MustDecimal("200")) != 0 {
		t.Errorf("tồn %v", lv[f.sh].Qty)
	}
	var n int
	if err := f.s.DB.QueryRow(ctx, `SELECT count(*) FROM payouts WHERE (kind = 'supplier' AND amount = 3576000 AND method = 'cash')
		OR (kind = 'freight' AND amount = 173610 AND method = 'transfer')`).Scan(&n); err != nil || n != 2 {
		t.Errorf("phiếu chi: %d %v", n, err)
	}
}

// 1.12: lỗi thì vẽ lại phiếu với số đã gõ và lời báo, không lưu gì.
func TestNH1_Web_LuuLoi(t *testing.T) {
	f := newPnFx(t)
	v := f.form("total", "", "50.000", pnLine{id64(f.ton), "0", "30", "", "2.000.000"})
	rec := f.staff.do("POST", "/purchases", v)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "Dòng 1: chưa có trọng lượng: gõ kg") ||
		!strings.Contains(body, `value="2.000.000"`) {
		t.Fatalf("lưu lỗi: %d\n%s", rec.Code, body)
	}
	v = f.form("total", "", "0", pnLine{id64(f.sh), "0", "abc", "", "1.000"})
	rec = f.staff.do("POST", "/purchases", v)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Dòng 1") {
		t.Fatalf("số lượng sai: %d\n%s", rec.Code, rec.Body.String())
	}
	var n int
	if err := f.s.DB.QueryRow(context.Background(), `SELECT count(*) FROM purchases`).Scan(&n); err != nil || n != 0 {
		t.Errorf("lỗi mà lưu %d phiếu", n)
	}
}

// FR-418: sau khi lưu, hàng chưa có trọng lượng mà dòng gõ kg: hỏi ghi kg/đơn vị vào danh mục; đồng ý thì ghi.
func TestNH1_Web_GhiTrongLuong(t *testing.T) {
	f := newPnFx(t)
	rec := f.staff.do("POST", "/purchases", f.form("total", "", "0", pnLine{id64(f.ton), "0", "40", "30", "2.000.000"}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	_, body := get(f.staff, loc, nil)
	if !strings.Contains(body, "Ghi 0,75 kg/m vào trọng lượng của TON-HS-PHANG-4D?") {
		t.Fatalf("thiếu câu hỏi ghi trọng lượng:\n%s", body)
	}
	pid := strings.TrimPrefix(loc, "/purchases/new?saved=")
	rec = f.staff.do("POST", "/purchases/"+pid+"/weights", url.Values{"product": {id64(f.ton)}, "kg": {"0,75"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != loc {
		t.Fatalf("ghi trọng lượng: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	p, _ := catalog.GetProductByCode(context.Background(), f.s.DB, "TON-HS-PHANG-4D")
	if p.WeightKg == nil || p.WeightKg.Cmp(units.MustDecimal("0.75")) != 0 {
		t.Errorf("trọng lượng sau khi ghi: %v", p.WeightKg)
	}
	if _, body = get(f.staff, loc, nil); strings.Contains(body, "vào trọng lượng của") {
		t.Error("đã ghi rồi mà còn hỏi")
	}
}

// 1.11: khung thêm NCC (từ dòng cuối ô chọn) lưu NCC mới, trả mã để ô chọn chọn luôn.
func TestNH1_Web_ThemNCC(t *testing.T) {
	f := newPnFx(t)
	rec := f.staff.do("POST", "/suppliers", url.Values{"name": {"Gạch Đồng Tâm"}, "phone": {"0900"}}, "Accept", "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ID == 0 || got.Code != "NCC000002" || got.Name != "Gạch Đồng Tâm" {
		t.Fatalf("JSON %s %v", rec.Body.String(), err)
	}
	rec = f.staff.do("POST", "/suppliers", url.Values{"name": {"  "}}, "Accept", "application/json")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "tên") {
		t.Fatalf("tên trống: %d %s", rec.Code, rec.Body.String())
	}
}

// Sửa theo review: chỉ ghi trọng lượng cho hàng có trong phiếu nhập đó (không ghi hàng bất kỳ qua đường dẫn phiếu).
func TestNH1_Web_GhiTrongLuongChiHangCuaPhieu(t *testing.T) {
	f := newPnFx(t)
	rec := f.staff.do("POST", "/purchases", f.form("total", "", "0", pnLine{id64(f.ton), "0", "40", "30", "2.000.000"}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	pid := strings.TrimPrefix(rec.Header().Get("Location"), "/purchases/new?saved=")
	var other int64
	if err := f.s.DB.QueryRow(context.Background(), `UPDATE products SET weight_kg = NULL WHERE id = (SELECT id FROM products WHERE id <> $1 AND deleted_at IS NULL
		ORDER BY id LIMIT 1) RETURNING id`, f.ton).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if rec := f.staff.do("POST", "/purchases/"+pid+"/weights", url.Values{"product": {id64(other)}, "kg": {"3"}}); rec.Code != http.StatusNotFound {
		t.Errorf("hàng không có trong phiếu: %d", rec.Code)
	}
	var w *string
	if err := f.s.DB.QueryRow(context.Background(), `SELECT weight_kg::text FROM products WHERE id = $1`, other).Scan(&w); err != nil || w != nil {
		t.Errorf("trọng lượng hàng ngoài phiếu bị ghi: %v %v", w, err)
	}
}
