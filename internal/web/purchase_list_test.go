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
	"thuantien/internal/units"
)

// Trang Phiếu nhập (danh sách) và xem phiếu, hủy (specs/006-nhap-hang câu chuyện 4, T013) [NH-01].

// 4.1: danh sách mới nhất trước, nhãn, lọc NCC / trạng thái / ô tìm; menu Nhập hàng mở danh sách.
func TestNH4_Web_1_DanhSach(t *testing.T) {
	f := newSupFx(t)
	code, body := get(f.staff, "/purchases", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	order := regexp.MustCompile(`data-pn="(PN\d+)"`).FindAllStringSubmatch(body, -1)
	if len(order) != 3 || order[0][1] != f.pn3.Code || order[2][1] != f.pn1.Code {
		t.Errorf("thứ tự mới nhất trước: %v", order)
	}
	row := regexp.MustCompile(`(?s)<tr[^>]*data-pn="` + f.pn1.Code + `".*?</tr>`).FindString(body)
	for _, want := range []string{"20/12/2026", `href="/suppliers/` + id64(f.sup.ID) + `"`, "Thép Miền Tây", "1.000.000", "400.000", "600.000", "trả một phần"} {
		if !strings.Contains(row, want) {
			t.Errorf("dòng PN1 thiếu %q:\n%s", want, row)
		}
	}
	for _, want := range []string{"+ Phiếu nhập mới", "Mọi nhà cung cấp", "Còn nợ", "Đã trả hết", "Tìm mã phiếu, số hóa đơn NCC, tên hàng"} {
		if !strings.Contains(body, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	if h := header(t, body); !strings.Contains(h, `href="/purchases"`) {
		t.Error("menu Nhập hàng phải mở danh sách /purchases")
	}
	_, body = get(f.staff, "/purchases", url.Values{"status": {"paid"}}, "HX-Request", "true")
	if got := regexp.MustCompile(`data-pn="(PN\d+)"`).FindAllStringSubmatch(body, -1); len(got) != 1 || got[0][1] != f.pn3.Code {
		t.Errorf("lọc đã trả hết: %v", got)
	}
	_, body = get(f.staff, "/purchases", url.Values{"q": {strings.ToLower(f.pn2.Code)}, "supplier": {id64(f.sup.ID)}})
	if got := regexp.MustCompile(`data-pn="(PN\d+)"`).FindAllStringSubmatch(body, -1); len(got) != 1 || got[0][1] != f.pn2.Code {
		t.Errorf("tìm mã: %v", got)
	}
	_, body = get(f.staff, "/purchases", url.Values{"supplier": {id64(f.gach.ID)}})
	if strings.Contains(body, `data-pn="PN`) || !strings.Contains(body, "Không có phiếu") {
		t.Error("lọc NCC không có phiếu")
	}
}

// 4.2: xem phiếu: dòng (hàng, số lượng, đơn vị, kg, thành tiền, tiền xe), giá vốn đơn vị chỉ khi xem được giá vốn,
// phiếu chi đã trừ vào, người lập.
func TestNH4_Web_2_XemPhieu(t *testing.T) {
	f := newPnFx(t)
	v := f.form("kg", "150", "", pnLine{id64(f.sh), "0", "200", "", "23.576.000"})
	v.Set("pay_now", "3.000.000")
	rec := f.staff.do("POST", "/purchases", v)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	id := strings.TrimPrefix(rec.Header().Get("Location"), "/purchases/new?saved=")
	code, staff := get(f.staff, "/purchases/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, staff)
	}
	for _, want := range []string{"PN000001", "Thép Miền Tây", "Sắt hộp", "200", "cây", "1.157,4", "23.576.000", "173.610",
		"PC000001", "3.000.000", "thukho", "Còn nợ", "20.576.000"} {
		if !strings.Contains(staff, want) {
			t.Errorf("trang phiếu thiếu %q", want)
		}
	}
	if strings.Contains(staff, "118.748") || strings.Contains(staff, "Giá vốn / đơn vị") {
		t.Error("nhân viên không được thấy giá vốn đơn vị")
	}
	if _, owner := get(f.owner, "/purchases/"+id, nil); !strings.Contains(owner, "118.748") {
		t.Error("chủ phải thấy giá vốn đơn vị")
	}
	if code, _ := get(f.staff, "/purchases/999999", nil); code != http.StatusNotFound {
		t.Errorf("phiếu không có: %d", code)
	}
}

// 4.3, 4.4: hủy có lý do trả tồn, phiếu ghi đã hủy; đã có phiếu chi thì nút Hủy mờ, ghi lý do, gửi vẫn bị chặn.
func TestNH4_Web_3_Huy(t *testing.T) {
	f := newPnFx(t)
	ctx := context.Background()
	chu := chuUser(t, f.s)
	mk := func(payNow int64) *purchasing.Purchase {
		p, err := purchasing.CreatePurchase(ctx, f.s.DB, chu, f.s.Now(), purchasing.Input{SupplierID: f.sup.ID, ReceivedOn: f.s.Now(),
			FreightMode: purchasing.FreightTotal, PayNow: payNow, PayMethod: purchasing.MethodCash,
			Lines: []purchasing.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("10"), Amount: 1000000}}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	open, paid := mk(0), mk(200000)
	path := "/purchases/" + id64(open.ID)
	_, body := get(f.manager, path, nil)
	if !regexp.MustCompile(`<form[^>]*action="` + path + `/cancel"`).MatchString(body) {
		t.Fatalf("phiếu chưa trả phải có nút Hủy:\n%s", body)
	}
	rec := f.manager.do("POST", path+"/cancel", url.Values{"reason": {" "}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Ghi lý do hủy phiếu nhập") {
		t.Fatalf("hủy không lý do: %d %s", rec.Code, rec.Body.String())
	}
	rec = f.manager.do("POST", path+"/cancel", url.Values{"reason": {"nhập nhầm"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("hủy: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	_, body = get(f.manager, path, nil)
	if !strings.Contains(body, "đã hủy") || !strings.Contains(body, "nhập nhầm") || strings.Contains(body, path+`/cancel"`) {
		t.Errorf("phiếu đã hủy:\n%s", body)
	}
	if lv, _ := inventory.Stock(ctx, f.s.DB, []int64{f.sh}); lv[f.sh].Qty.Cmp(units.MustDecimal("10")) != 0 {
		t.Errorf("tồn sau hủy %v, muốn 10", lv[f.sh].Qty)
	}

	ppath := "/purchases/" + id64(paid.ID)
	_, body = get(f.manager, ppath, nil)
	btn := regexp.MustCompile(`(?s)<section class="pnv-cancel.*?</section>`).FindString(body)
	if !strings.Contains(btn, "disabled") || !strings.Contains(btn, "đã trả tiền: PC000001") || strings.Contains(btn, `name="reason"`) {
		t.Errorf("phiếu đã trả: nút Hủy phải mờ, ghi lý do:\n%s", btn)
	}
	if rec := f.manager.do("POST", ppath+"/cancel", url.Values{"reason": {"nhập nhầm"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("hủy phiếu đã trả: %d", rec.Code)
	}
}
