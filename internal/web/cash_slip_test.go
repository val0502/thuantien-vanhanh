package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
)

func cashCat(t *testing.T, s *Server, kind, name string) string {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM cash_categories WHERE kind = $1 AND name = $2`, kind, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(id)
}

func slipCode(t *testing.T, loc string) string {
	t.Helper()
	m := regexp.MustCompile(`^/cash/slips/(P[CT]\d{6})(/print)?$`).FindStringSubmatch(loc)
	if m == nil {
		t.Fatalf("chuyển tới %q, muốn trang phiếu", loc)
	}
	return m[1]
}

// specs/009-so-quy câu chuyện 3.1–3.7 [TC-01]: nút "+ Phiếu chi", "+ Phiếu thu khác" ở Sổ quỹ; khung phiếu (loại, xe,
// nhân viên, thầu theo loại, số tiền, quỹ, người nhận, ghi chú); lỗi giữ chữ đã gõ; két âm thì hỏi; lưu vào sổ, mã bấm
// được; "Lưu và in"; chủ hủy kèm lý do, thu ngân không hủy.
func TestTC9_Web_PhieuChi(t *testing.T) {
	f := newCashFx(t)
	_, body := get(f.cashier, "/cash", nil)
	mustHave(t, "nút lập phiếu", body, `href="/cash/slips/new?kind=out"`, `href="/cash/slips/new?kind=in"`)
	code, body := get(f.cashier, "/cash/slips/new", url.Values{"kind": {"out"}})
	if code != http.StatusOK {
		t.Fatalf("khung phiếu chi: %d", code)
	}
	mustHave(t, "khung phiếu chi", body, "Phiếu chi", `name="category"`, `data-needs="vehicle"`, ">Xăng<", `name="vehicle"`,
		`name="employee"`, `name="contractor"`, `name="amount"`, `name="fund"`, "Tiền mặt", "VCB cửa hàng", `name="party"`, `name="note"`,
		"Lưu và in")
	if strings.Contains(body, "Bán phế liệu") {
		t.Error("khung phiếu chi có loại thu")
	}

	elec := cashCat(t, f.s, "out", "Điện nước")
	form := url.Values{"kind": {"out"}, "category": {elec}, "amount": {"0"}, "fund": {"cash"}, "party": {"điện lực Châu Phú"}}
	rec := f.cashier.do("POST", "/cash/slips", form)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số tiền phải lớn hơn 0") || !strings.Contains(rec.Body.String(), "điện lực Châu Phú") {
		t.Fatalf("số tiền 0: %d", rec.Code)
	}
	form.Set("amount", "1.500.000") // két có 1.450.000
	rec = f.cashier.do("POST", "/cash/slips", form)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Quỹ tiền mặt trên sổ sẽ âm") ||
		!strings.Contains(rec.Body.String(), `name="allow_negative"`) {
		t.Fatalf("két âm phải hỏi: %d", rec.Code)
	}
	form.Set("amount", "100.000")
	rec = f.cashier.do("POST", "/cash/slips", form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu phiếu chi: %d\n%s", rec.Code, rec.Body.String())
	}
	pc := slipCode(t, rec.Header().Get("Location"))
	_, body = get(f.cashier, "/cash/slips/"+pc, nil)
	mustHave(t, "trang phiếu chi", body, pc, "Điện nước", "100.000", "Tiền mặt", "điện lực Châu Phú", "thungan", fmt.Sprintf(`href="/cash/slips/%s/print"`, pc))
	if strings.Contains(body, `action="/cash/slips/`+pc+`/void"`) {
		t.Error("thu ngân không có nút hủy phiếu")
	}
	_, body = get(f.cashier, "/cash", nil)
	mustHave(t, "sổ có phiếu chi", body, fmt.Sprintf(`href="/cash/slips/%s"`, pc), "Điện nước", "1.350.000")

	form.Set("allow_negative", "1")
	form.Set("amount", "2.000.000")
	form.Set("action", "print")
	rec = f.cashier.do("POST", "/cash/slips", form)
	if rec.Code != http.StatusSeeOther || !strings.HasSuffix(rec.Header().Get("Location"), "/print") {
		t.Fatalf("lưu và in, két âm đã xác nhận: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	pc2 := slipCode(t, rec.Header().Get("Location"))
	code, body = get(f.cashier, "/cash/slips/"+pc2+"/print", nil)
	if code != http.StatusOK {
		t.Fatalf("in phiếu: %d", code)
	}
	mustHave(t, "bản in phiếu chi", body, "PHIẾU CHI", pc2, "2.000.000", "Điện nước", "Người nhận", "Người lập")

	in := url.Values{"kind": {"in"}, "category": {cashCat(t, f.s, "in", "Bán phế liệu")}, "amount": {"350.000"}, "fund": {"cash"}, "party": {"vựa ve chai"}}
	rec = f.cashier.do("POST", "/cash/slips", in)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("phiếu thu khác: %d\n%s", rec.Code, rec.Body.String())
	}
	if pt := slipCode(t, rec.Header().Get("Location")); !strings.HasPrefix(pt, "PT") {
		t.Errorf("mã phiếu thu khác %s", pt)
	}

	if rec := f.cashier.do("POST", "/cash/slips/"+pc+"/void", url.Values{"reason": {"nhầm"}}); rec.Code != http.StatusForbidden {
		t.Errorf("thu ngân hủy phiếu: %d", rec.Code)
	}
	_, body = get(f.owner, "/cash/slips/"+pc, nil)
	mustHave(t, "chủ có nút hủy", body, `action="/cash/slips/`+pc+`/void"`, `name="reason"`)
	if rec := f.owner.do("POST", "/cash/slips/"+pc+"/void", url.Values{"reason": {" "}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("hủy không lý do: %d", rec.Code)
	}
	if rec := f.owner.do("POST", "/cash/slips/"+pc+"/void", url.Values{"reason": {"ghi nhầm số"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("chủ hủy: %d", rec.Code)
	}
	_, body = get(f.owner, "/cash/slips/"+pc, nil)
	mustHave(t, "phiếu đã hủy", body, "Đã hủy", "ghi nhầm số")
	if strings.Contains(body, `action="/cash/slips/`+pc+`/void"`) {
		t.Error("phiếu đã hủy còn nút hủy")
	}
	if code, _ := get(f.owner, "/cash/slips/PC999999", nil); code != http.StatusNotFound {
		t.Errorf("phiếu không có: %d", code)
	}
	kho := loginRole(t, f.s, "thukho_phieu", auth.RoleStorekeeper)
	if code, _ := get(kho, "/cash/slips/new", url.Values{"kind": {"out"}}); code != http.StatusForbidden {
		t.Errorf("thủ kho mở khung phiếu chi: %d", code)
	}
}

// 3.4, 3.9: Thiết lập, tab Sổ quỹ: hạn mức phiếu chi (trống = không giới hạn); loại thu chi: thêm, trùng báo, đổi tên,
// thôi dùng (không còn ở khung phiếu).
func TestTC9_Web_LoaiThuChiHanMuc(t *testing.T) {
	f := newCashFx(t)
	_, body := get(f.owner, "/settings/cash", nil)
	mustHave(t, "tab Sổ quỹ", body, `name="cash.slip_limit"`, "Không giới hạn", "Xăng", "chọn xe", "Bán phế liệu",
		`action="/settings/cash/categories"`)
	if rec := f.owner.do("POST", "/settings/cash/limit", url.Values{"cash.slip_limit": {"abc"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("hạn mức sai: %d", rec.Code)
	}
	if rec := f.owner.do("POST", "/settings/cash/limit", url.Values{"cash.slip_limit": {"2.000.000"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu hạn mức: %d", rec.Code)
	}
	big := url.Values{"kind": {"out"}, "category": {cashCat(t, f.s, "out", "Điện nước")}, "amount": {"2.500.000"}, "fund": {"cash"}, "allow_negative": {"1"}}
	rec := f.cashier.do("POST", "/cash/slips", big)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Phiếu chi trên 2.000.000 cần chủ hoặc quản lý lập") {
		t.Errorf("vượt hạn mức: %d", rec.Code)
	}
	if rec := f.owner.do("POST", "/cash/slips", big); rec.Code != http.StatusSeeOther {
		t.Errorf("chủ lập vượt hạn mức: %d", rec.Code)
	}
	if rec := f.cashier.do("POST", "/settings/cash/limit", url.Values{"cash.slip_limit": {""}}); rec.Code != http.StatusForbidden {
		t.Errorf("thu ngân đổi hạn mức: %d", rec.Code)
	}

	add := url.Values{"kind": {"out"}, "name": {"Bốc vác"}, "needs": {"none"}}
	if rec := f.owner.do("POST", "/settings/cash/categories", add); rec.Code != http.StatusSeeOther {
		t.Fatalf("thêm loại: %d", rec.Code)
	}
	add.Set("name", "bốc VÁC")
	if rec := f.owner.do("POST", "/settings/cash/categories", add); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã có") {
		t.Errorf("loại trùng: %d", rec.Code)
	}
	id := cashCat(t, f.s, "out", "Bốc vác")
	_, body = get(f.cashier, "/cash/slips/new", url.Values{"kind": {"out"}})
	mustHave(t, "loại mới ở khung phiếu", body, ">Bốc vác<")
	if rec := f.owner.do("POST", "/settings/cash/categories/"+id, url.Values{"name": {"Bốc xếp"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("đổi tên loại: %d", rec.Code)
	}
	if rec := f.owner.do("POST", "/settings/cash/categories/"+id+"/active", url.Values{"active": {"0"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thôi dùng loại: %d", rec.Code)
	}
	_, body = get(f.cashier, "/cash/slips/new", url.Values{"kind": {"out"}})
	if strings.Contains(body, "Bốc") {
		t.Error("loại thôi dùng còn ở khung phiếu")
	}
	_, body = get(f.owner, "/settings/cash", nil)
	mustHave(t, "loại thôi dùng ở thiết lập", body, "Bốc xếp", "thôi dùng")
	cats, _ := cashbook.Categories(context.Background(), f.s.DB, "out", true)
	if cats[len(cats)-1].Name != "Bốc xếp" || cats[len(cats)-1].Active {
		t.Errorf("loại cuối: %+v", cats[len(cats)-1])
	}
}

// Câu chuyện 4: chủ, quản lý "Chuyển quỹ" ở Sổ quỹ (thu ngân không có nút, gửi tay 403): quỹ đi, quỹ đến, số tiền;
// trùng quỹ báo, giữ chữ đã gõ; lưu thì có mã CQ, sổ hai quỹ có dòng bấm được; hủy kèm lý do.
func TestTC9_Web_ChuyenQuy(t *testing.T) {
	f := newCashFx(t)
	_, body := get(f.cashier, "/cash", nil)
	if strings.Contains(body, `href="/cash/transfers/new"`) {
		t.Error("thu ngân có nút chuyển quỹ")
	}
	if code, _ := get(f.cashier, "/cash/transfers/new", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân mở chuyển quỹ: %d", code)
	}
	_, body = get(f.owner, "/cash", nil)
	mustHave(t, "nút chuyển quỹ", body, `href="/cash/transfers/new"`)
	code, body := get(f.owner, "/cash/transfers/new", nil)
	if code != http.StatusOK {
		t.Fatalf("khung chuyển quỹ: %d", code)
	}
	mustHave(t, "khung chuyển quỹ", body, `name="from"`, `name="to"`, `name="amount"`, `name="note"`, "Tiền mặt", "VCB cửa hàng")
	acct := fmt.Sprint(f.acct)
	form := url.Values{"from": {"cash"}, "to": {"cash"}, "amount": {"1.000.000"}, "note": {"nộp tiền"}}
	rec := f.owner.do("POST", "/cash/transfers", form)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "khác nhau") || !strings.Contains(rec.Body.String(), "1.000.000") {
		t.Fatalf("trùng quỹ: %d", rec.Code)
	}
	form.Set("to", acct)
	rec = f.owner.do("POST", "/cash/transfers", form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("chuyển quỹ: %d\n%s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	cq := strings.TrimPrefix(loc, "/cash/transfers/")
	if !regexp.MustCompile(`^CQ\d{6}$`).MatchString(cq) {
		t.Fatalf("chuyển tới %q", loc)
	}
	_, body = get(f.owner, loc, nil)
	mustHave(t, "trang chuyển quỹ", body, cq, "Tiền mặt", "VCB cửa hàng", "1.000.000", "nộp tiền", `action="/cash/transfers/`+cq+`/void"`)
	_, body = get(f.owner, "/cash", nil)
	mustHave(t, "sổ tiền mặt", body, `href="/cash/transfers/`+cq+`"`, "Chuyển quỹ đi", "450.000")
	_, body = get(f.owner, "/cash", url.Values{"fund": {acct}})
	mustHave(t, "sổ VCB", body, `href="/cash/transfers/`+cq+`"`, "Chuyển quỹ đến", "1.700.000")
	if rec := f.owner.do("POST", "/cash/transfers/"+cq+"/void", url.Values{"reason": {"nhầm quỹ"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("hủy chuyển quỹ: %d", rec.Code)
	}
	_, body = get(f.owner, loc, nil)
	mustHave(t, "đã hủy", body, "Đã hủy", "nhầm quỹ")
	if code, _ := get(f.owner, "/cash/transfers/CQ999999", nil); code != http.StatusNotFound {
		t.Errorf("chuyển quỹ không có: %d", code)
	}
}

// Câu chuyện 5: "Chốt quỹ hôm nay": khung tồn đầu, thu, chi, tồn sổ; lệch bắt lý do; thẻ tiền mặt ghi đã chốt; thu ngân
// không chốt lại (không nút, gửi tay báo), chủ chốt lại; lịch sử chốt chỉ chủ, quản lý.
func TestTC9_Web_ChotQuy(t *testing.T) {
	f := newCashFx(t)
	_, body := get(f.cashier, "/cash", nil)
	mustHave(t, "nút chốt", body, `href="/cash/close"`, "Chốt quỹ hôm nay", "chưa chốt hôm nay")
	if strings.Contains(body, `href="/cash/closings"`) {
		t.Error("thu ngân có link lịch sử chốt")
	}
	code, body := get(f.cashier, "/cash/close", nil)
	if code != http.StatusOK {
		t.Fatalf("khung chốt: %d", code)
	}
	mustHave(t, "khung chốt", body, "Tồn đầu ngày", "200.000", "Thu trong ngày", "1.250.000", "Chi trong ngày", "Tồn trên sổ",
		"1.450.000", `data-close-book="1450000"`, `name="counted"`, `name="reason"`)
	rec := f.cashier.do("POST", "/cash/close", url.Values{"counted": {"1.400.000"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "ghi lý do lệch") || !strings.Contains(rec.Body.String(), `value="1.400.000"`) {
		t.Fatalf("lệch không lý do: %d", rec.Code)
	}
	rec = f.cashier.do("POST", "/cash/close", url.Values{"counted": {"1.400.000"}, "reason": {"thối nhầm"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("chốt: %d\n%s", rec.Code, rec.Body.String())
	}
	_, body = get(f.cashier, "/cash", nil)
	mustHave(t, "thẻ đã chốt", body, "đã chốt lúc 18:00, lệch -50.000")
	if strings.Contains(body, `href="/cash/close"`) {
		t.Error("thu ngân còn nút chốt sau khi chốt")
	}
	_, body = get(f.cashier, "/cash/close", nil)
	if strings.Contains(body, `name="counted"`) || !strings.Contains(body, "đã chốt") {
		t.Error("thu ngân mở lại khung chốt: không được có ô đếm")
	}
	if rec := f.cashier.do("POST", "/cash/close", url.Values{"counted": {"1.450.000"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã chốt") {
		t.Errorf("thu ngân chốt lại gửi tay: %d", rec.Code)
	}
	_, body = get(f.owner, "/cash", nil)
	mustHave(t, "chủ chốt lại, xem lịch sử", body, `href="/cash/close"`, `href="/cash/closings"`)
	if rec := f.owner.do("POST", "/cash/close", url.Values{"counted": {"1.450.000"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("chủ chốt lại: %d", rec.Code)
	}
	code, body = get(f.owner, "/cash/closings", nil)
	if code != http.StatusOK {
		t.Fatalf("lịch sử chốt: %d", code)
	}
	mustHave(t, "lịch sử chốt", body, "Lịch sử chốt", "20/12/2026", "1.450.000", "chu", "19/12/2026", "chưa chốt")
	if code, _ := get(f.cashier, "/cash/closings", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân xem lịch sử: %d", code)
	}
}

// specs/009-so-quy câu chuyện 4.4 [TC-01]: khung chuyển quỹ: "Từ quỹ" có thêm tài khoản đã thôi dùng còn tiền (và
// quỹ chưa rõ tài khoản còn tiền); "Sang quỹ" không có; chuyển đi được.
func TestTC9_Web_ChuyenDiTuQuyThoiDung(t *testing.T) {
	f := newCashFx(t)
	b := addBank(t, f.s, "VBA", "000033334444", "Agribank chợ")
	if _, err := cashbook.Transfer(context.Background(), f.s.DB, chuUser(t, f.s), f.now, cashbook.TransferInput{From: cashbook.Cash,
		To: cashbook.Account(b.ID), Amount: 700000}); err != nil {
		t.Fatal(err)
	}
	if err := bankacct.Deactivate(context.Background(), f.s.DB, chuUser(t, f.s), b.ID); err != nil {
		t.Fatal(err)
	}
	_, body := get(f.owner, "/cash/transfers/new", nil)
	sel := func(name string) string {
		return regexp.MustCompile(`(?s)<select name="`+name+`">.*?</select>`).FindString(body)
	}
	key := cashbook.Account(b.ID).Key()
	if !strings.Contains(sel("from"), `value="`+key+`"`) || strings.Contains(sel("to"), `value="`+key+`"`) {
		t.Errorf("ô Từ quỹ phải có, Sang quỹ không có tài khoản thôi dùng còn tiền:\nfrom %s\nto %s", sel("from"), sel("to"))
	}
	rec := f.owner.do("POST", "/cash/transfers", url.Values{"from": {key}, "to": {cashbook.Account(f.acct).Key()}, "amount": {"700.000"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("chuyển đi: %d %s", rec.Code, rec.Body.String())
	}
}
