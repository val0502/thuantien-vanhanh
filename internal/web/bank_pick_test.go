package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// pickBox là ô chọn ngân hàng [data-bank-pick] có input ẩn name trong body.
func pickBox(t *testing.T, body, name string) string {
	t.Helper()
	box := regexp.MustCompile(`(?s)<span class="bank-pick"[^>]*data-bank-pick[^>]*>.*?</span>`).FindAllString(body, -1)
	for _, b := range box {
		if strings.Contains(b, `name="`+name+`"`) {
			return b
		}
	}
	t.Fatalf("không có ô chọn ngân hàng name=%s", name)
	return ""
}

// specs/009-so-quy câu chuyện 7.1, 7.2 [TC-01]: hồ sơ nhân viên, khối ngân hàng: ô chọn ngân hàng có tìm; tên cũ gõ tay
// khớp danh sách thì chọn sẵn ngân hàng đó, không khớp thì giữ chữ cũ kèm nhãn "chọn lại ngân hàng"; lưu không chọn lại
// thì chữ cũ còn nguyên.
func TestTC9_Web_ChonNganHangNhanVien(t *testing.T) {
	s, owner, _ := newTestServer(t)
	id := newStaffWeb(t, owner, s, "Thu ngân Bảy", "Thu ngân")
	bank := func() string {
		t.Helper()
		var v string
		if err := s.DB.QueryRow(context.Background(), `SELECT bank_name FROM employee_private WHERE employee_id = $1`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	save := func(v url.Values) {
		t.Helper()
		if rec := owner.do("POST", "/staff/"+id+"/private", v); rec.Code != http.StatusSeeOther {
			t.Fatalf("lưu khối riêng: %d %s", rec.Code, rec.Body.String())
		}
	}
	save(url.Values{"bank_name": {"vietcom bank"}}) // chữ cũ gõ tay (trước 0.10.0)
	_, body := get(owner, "/staff/"+id, nil)
	box := pickBox(t, body, "bank_name")
	if !strings.Contains(box, `value="VCB"`) || strings.Contains(box, "data-legacy") {
		t.Errorf("tên cũ khớp: phải chọn sẵn VCB:\n%s", box)
	}
	mustHave(t, "danh sách ngân hàng", body, `id="bank-list"`, `/static/bank_pick.js`)

	save(url.Values{"bank_name": {"Ngân hàng làng"}})
	_, body = get(owner, "/staff/"+id, nil)
	box = pickBox(t, body, "bank_name")
	if !strings.Contains(box, `data-legacy="Ngân hàng làng"`) || !strings.Contains(box, `name="bank_name" value=""`) {
		t.Errorf("tên cũ không khớp: giữ chữ cũ, chọn lại:\n%s", box)
	}
	// Lưu khối mà không chọn ngân hàng: ô ẩn trống, chữ cũ đi theo bank_legacy.
	save(url.Values{"bank_name": {""}, "bank_legacy": {"Ngân hàng làng"}, "bank_account": {"0001112223"}})
	if got := bank(); got != "Ngân hàng làng" {
		t.Errorf("chữ cũ mất: %q", got)
	}
	save(url.Values{"bank_name": {"VBA"}, "bank_legacy": {"Ngân hàng làng"}})
	if got := bank(); got != "VBA" {
		t.Errorf("chọn Agribank: %q", got)
	}
	_, body = get(owner, "/staff/"+id, nil)
	if box := pickBox(t, body, "bank_name"); !strings.Contains(box, `value="VBA"`) {
		t.Errorf("sau khi chọn:\n%s", box)
	}
}

// 7.1: trang nhà cung cấp: ô ngân hàng (chọn có tìm), số tài khoản, chủ tài khoản; lưu thì trang hiện; sai thì báo.
func TestTC9_Web_ChonNganHangNCC(t *testing.T) {
	f := newSupFx(t)
	path := supPath(f.sup)
	_, body := get(f.owner, path, nil)
	pickBox(t, body, "bank_code")
	mustHave(t, "ô ngân hàng NCC", body, `name="bank_account"`, `name="bank_holder"`, `id="bank-list"`, `/static/bank_pick.js`)
	form := url.Values{"name": {"Thép Miền Tây"}, "phone": {"0900 000 001"}, "bank_code": {"VCB"}, "bank_account": {"12ab"}, "bank_holder": {"thép miền tây"}}
	if rec := f.owner.do("POST", path, form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số tài khoản") {
		t.Errorf("số tài khoản sai: %d", rec.Code)
	}
	form.Set("bank_account", "0000 1111 2222")
	if rec := f.owner.do("POST", path, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu ngân hàng NCC: %d %s", rec.Code, rec.Body.String())
	}
	_, body = get(f.owner, path, nil)
	mustHave(t, "trang NCC", body, "Vietcombank", "000011112222", "THEP MIEN TAY")
	if box := pickBox(t, body, "bank_code"); !strings.Contains(box, `value="VCB"`) {
		t.Errorf("ô chọn sau khi lưu:\n%s", box)
	}
}
