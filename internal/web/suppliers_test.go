package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/purchasing"
	"thuantien/internal/units"
)

// Trang Nhà cung cấp (specs/006-nhap-hang câu chuyện 3, T011) [NH-04].

// supFx: NCC "Thép Miền Tây" có PN1 1.000.000 (ngày 20/12, đã trả 400.000), PN2 2.000.000 (24/12, chưa trả), PN3
// 500.000 (25/12, trả hết); NCC "Gạch" không nợ.
type supFx struct {
	*pnFx
	pn1, pn2, pn3 *purchasing.Purchase
	gach          *purchasing.Supplier
}

func newSupFx(t *testing.T) *supFx {
	t.Helper()
	f := &supFx{pnFx: newPnFx(t)}
	ctx := context.Background()
	chu := chuUser(t, f.s)
	buy := func(day string, amount, payNow int64) *purchasing.Purchase {
		in := purchasing.Input{SupplierID: f.sup.ID, FreightMode: purchasing.FreightTotal, PayNow: payNow, PayMethod: purchasing.MethodCash,
			Lines: []purchasing.LineInput{{ProductID: f.sh, Qty: units.MustDecimal("10"), Amount: amount}}}
		in.ReceivedOn, _ = parseDay(day)
		p, err := purchasing.CreatePurchase(ctx, f.s.DB, chu, f.s.Now(), in)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	f.pn1 = buy("2026-12-20", 1000000, 400000)
	f.pn2 = buy("2026-12-24", 2000000, 0)
	f.pn3 = buy("2026-12-25", 500000, 500000)
	var err error
	if f.gach, err = purchasing.CreateSupplier(ctx, f.s.DB, chu, f.s.Now(), purchasing.SupplierInput{Name: "Gạch", Phone: "0911 222 333"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func supPath(s *purchasing.Supplier) string { return "/suppliers/" + id64(s.ID) }

// 3.1: danh sách: mã, tên, điện thoại, số phiếu nhập, số phiếu chưa trả hết, đang nợ; dòng cuối tổng đang nợ.
func TestNH3_Web_1_DanhSach(t *testing.T) {
	f := newSupFx(t)
	code, body := get(f.staff, "/suppliers", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	row := regexp.MustCompile(`(?s)<tr[^>]*data-sup="` + id64(f.sup.ID) + `".*?</tr>`).FindString(body)
	for _, want := range []string{f.sup.Code, "Thép Miền Tây", `<td class="num">3</td>`, `<td class="num">2</td>`, "2.600.000"} {
		if !strings.Contains(row, want) {
			t.Errorf("dòng NCC thiếu %q:\n%s", want, row)
		}
	}
	if g := regexp.MustCompile(`(?s)<tr[^>]*data-sup="` + id64(f.gach.ID) + `".*?</tr>`).FindString(body); !strings.Contains(g, "0911 222 333") {
		t.Errorf("dòng NCC Gạch:\n%s", g)
	}
	foot := regexp.MustCompile(`(?s)<tfoot>.*?</tfoot>`).FindString(body)
	if !strings.Contains(foot, "Tổng đang nợ") || !strings.Contains(foot, "2.600.000") {
		t.Errorf("dòng tổng:\n%s", foot)
	}
	if h := header(t, body); !strings.Contains(h, `href="/suppliers"`) {
		t.Error("menu phải có Nhà cung cấp")
	}
}

// 3.2: chi tiết: bảng phiếu nhập (nhãn), phiếu chi, khối Công nợ chỉ xem, khối Trả tiền riêng (Trừ vào chỉ các phiếu
// còn nợ, Trả hết).
func TestNH3_Web_2_ChiTiet(t *testing.T) {
	f := newSupFx(t)
	code, body := get(f.staff, supPath(f.sup), nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	tags := map[string]string{f.pn1.Code: "trả một phần", f.pn2.Code: "chưa trả", f.pn3.Code: "đã trả hết"}
	for c, tag := range tags {
		row := regexp.MustCompile(`(?s)<tr[^>]*data-pn="` + c + `".*?</tr>`).FindString(body)
		if !strings.Contains(row, tag) {
			t.Errorf("%s phải có nhãn %q:\n%s", c, tag, row)
		}
	}
	if !strings.Contains(body, "Phiếu chi") || strings.Count(body, `data-pc="PC`) != 2 {
		t.Errorf("bảng phiếu chi phải có 2 phiếu (trả ngay PN1, PN3)")
	}
	debt := regexp.MustCompile(`(?s)<section class="sup-debt.*?</section>`).FindString(body)
	for _, want := range []string{"Tổng tiền hàng đã nhập", "3.500.000", "Đã trả", "900.000", "Đang nợ", "2.600.000"} {
		if !strings.Contains(debt, want) {
			t.Errorf("khối Công nợ thiếu %q:\n%s", want, debt)
		}
	}
	if strings.Contains(debt, "<input") {
		t.Error("khối Công nợ chỉ xem")
	}
	pay := regexp.MustCompile(`(?s)<section class="sup-pay.*?</section>`).FindString(body)
	for _, want := range []string{"Trả tiền nhà cung cấp", "Trả hết 2.600.000", "Cũ nhất trước", f.pn1.Code, f.pn2.Code, "Lập phiếu chi", `name="note"`} {
		if !strings.Contains(pay, want) {
			t.Errorf("khối Trả tiền thiếu %q:\n%s", want, pay)
		}
	}
	if strings.Contains(pay, f.pn3.Code) {
		t.Error("Trừ vào không được có phiếu đã trả hết")
	}
}

// 3.3, 3.5: lập phiếu chi qua trang; quá nợ thì báo lỗi, giữ số đã gõ.
func TestNH3_Web_LapPhieuChi(t *testing.T) {
	f := newSupFx(t)
	rec := f.staff.do("POST", supPath(f.sup)+"/payouts", url.Values{"amount": {"2.600.001"}, "purchase": {"0"}, "method": {"cash"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "lớn hơn số đang nợ") ||
		!strings.Contains(rec.Body.String(), `value="2.600.001"`) {
		t.Fatalf("quá nợ: %d\n%s", rec.Code, rec.Body.String())
	}
	rec = f.staff.do("POST", supPath(f.sup)+"/payouts", url.Values{"amount": {"1.000.000"}, "purchase": {"0"}, "method": {"transfer"}, "note": {"GD 55"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lập phiếu chi: %d %s", rec.Code, rec.Body.String())
	}
	_, body := get(f.staff, rec.Header().Get("Location"), nil)
	if !strings.Contains(body, "Đã lập PC000003") {
		t.Errorf("thiếu lời báo đã lập:\n%s", body)
	}
	ctx := context.Background()
	p1, _ := purchasing.GetPurchase(ctx, f.s.DB, f.pn1.ID)
	p2, _ := purchasing.GetPurchase(ctx, f.s.DB, f.pn2.ID)
	if p1.Debt != 0 || p2.Debt != 1600000 {
		t.Errorf("cũ nhất trước: PN1 còn %d, PN2 còn %d", p1.Debt, p2.Debt)
	}
	pc := regexp.MustCompile(`(?s)<tr[^>]*data-pc="PC000003".*?</tr>`).FindString(body)
	if !strings.Contains(pc, "Chuyển khoản") || !strings.Contains(pc, f.pn1.Code+", "+f.pn2.Code) || !strings.Contains(pc, "GD 55") {
		t.Errorf("dòng phiếu chi:\n%s", pc)
	}
}

// 3.6: hết nợ: khối Trả tiền ghi "Không còn nợ nhà cung cấp này", không có nút.
func TestNH3_Web_6_HetNo(t *testing.T) {
	f := newSupFx(t)
	_, body := get(f.staff, supPath(f.gach), nil)
	pay := regexp.MustCompile(`(?s)<section class="sup-pay.*?</section>`).FindString(body)
	if !strings.Contains(pay, "Không còn nợ nhà cung cấp này") || strings.Contains(pay, "Lập phiếu chi") || strings.Contains(pay, "<input") {
		t.Errorf("hết nợ:\n%s", pay)
	}
}

// 3.7: sửa NCC: lưu, mã không đổi; tên trống báo lỗi.
func TestNH3_Web_7_SuaNCC(t *testing.T) {
	f := newSupFx(t)
	rec := f.staff.do("POST", supPath(f.gach), url.Values{"name": {"Gạch Đồng Tâm"}, "phone": {"0911 222 444"}, "address": {"Châu Đốc"}, "note": {""}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != supPath(f.gach) {
		t.Fatalf("sửa: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	s, _ := purchasing.GetSupplier(context.Background(), f.s.DB, f.gach.ID)
	if s.Name != "Gạch Đồng Tâm" || s.Phone != "0911 222 444" || s.Address != "Châu Đốc" || s.Code != f.gach.Code {
		t.Errorf("sau khi sửa: %+v", s)
	}
	rec = f.staff.do("POST", supPath(f.gach), url.Values{"name": {" "}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Ghi tên nhà cung cấp") {
		t.Fatalf("tên trống: %d %s", rec.Code, rec.Body.String())
	}
	if code, _ := get(f.staff, "/suppliers/999999", nil); code != http.StatusNotFound {
		t.Errorf("NCC không có: %d", code)
	}
}

// Thêm NCC từ trang danh sách (không JSON): sang trang chi tiết NCC mới.
func TestNH3_Web_ThemTuDanhSach(t *testing.T) {
	f := newSupFx(t)
	rec := f.staff.do("POST", "/suppliers", url.Values{"name": {"Xi măng Hà Tiên"}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/suppliers/") {
		t.Fatalf("%d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
}
