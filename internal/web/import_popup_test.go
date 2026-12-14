package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/catalogfile"
	"thuantien/internal/units"
)

var hx = []string{"HX-Request", "true", "HX-Target", "popup-body"}

// Tiêu chí 2.13: nhập file trong popup trên trang danh sách. htmx gọi thì trả mảnh cho popup; mở thẳng
// vẫn là trang đủ (các test nhập file khác).
func TestUS2_AC13_NhapFileTrongPopup(t *testing.T) {
	s, owner, _ := newTestServer(t)

	code, body := get(owner, "/catalog/import", nil, hx...)
	if code != http.StatusOK || strings.Contains(body, "<html") {
		t.Fatalf("form: %d %s", code, body)
	}
	for _, want := range []string{`hx-post="/catalog/import"`, `hx-encoding="multipart/form-data"`, `hx-target="#popup-body"`, "/catalog/template"} {
		if !strings.Contains(body, want) {
			t.Errorf("form thiếu %s", want)
		}
	}

	// File sai: lỗi hiện trong popup (mảnh, không phải trang đủ).
	rec := owner.upload("/catalog/import", "file", "x.xlsx", []byte("không phải excel"), hx...)
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "<html") || !strings.Contains(rec.Body.String(), "không đọc được file Excel") {
		t.Fatalf("file sai: %d %s", rec.Code, rec.Body.String())
	}

	// Xem trước: mảnh có nút xác nhận gửi bằng htmx; đóng popup (✕, Hủy, Esc) là hủy lần nhập.
	rec = owner.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()), hx...)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "<html") || !strings.Contains(body, "Thêm mới: 3") {
		t.Fatalf("xem trước: %d %s", rec.Code, body)
	}
	path := batchPath(t, body)
	for _, want := range []string{`hx-post="` + path + `/confirm"`, `data-cancel-url="` + path + `/cancel"`} {
		if !strings.Contains(body, want) {
			t.Errorf("xem trước thiếu %s", want)
		}
	}

	// Xác nhận: báo bảng tải lại và popup đóng (HX-Trigger), kèm lời báo kết quả.
	rec = owner.do("POST", path+"/confirm", url.Values{}, hx...)
	if rec.Code != http.StatusOK || productCount(t, s) != 3 {
		t.Fatalf("xác nhận: %d, %d hàng", rec.Code, productCount(t, s))
	}
	// Không thay nội dung popup (thay mảnh rỗng thì htmx:afterSwap mở lại popup trống).
	if rec.Header().Get("HX-Reswap") != "none" {
		t.Errorf("xác nhận xong phải kèm HX-Reswap: none, có %q", rec.Header().Get("HX-Reswap"))
	}
	trig := rec.Header().Get("HX-Trigger")
	var ev map[string]struct{ Message string }
	if err := json.Unmarshal([]byte(trig), &ev); err != nil {
		t.Fatalf("HX-Trigger không phải JSON: %q", trig)
	}
	if msg := ev["catalog-changed"].Message; !strings.Contains(msg, "Đã nhập") || !strings.Contains(msg, "thêm 3") {
		t.Fatalf("lời báo: %q", msg)
	}
	for _, r := range trig {
		if r > 127 {
			t.Fatalf("HX-Trigger phải là chữ ASCII (htmx đọc header theo latin-1): %q", trig)
		}
	}
}

// Còn dòng lỗi mà xác nhận: popup giữ nguyên, hiện lỗi; hủy bằng htmx không trả trang.
func TestUS2_AC13_PopupLoiVaHuy(t *testing.T) {
	s, owner, _ := newTestServer(t)
	f := smallCatalog()
	f.Products = append(f.Products, catalogfile.ProductRow{Code: "LOI", Name: "Lỗi", CategoryPath: "G", BaseUnit: "m",
		MaterialCode: "KHONG-CO", MaterialQty: units.MustDecimal("1"), Active: true})
	rec := owner.upload("/catalog/import", "file", "Loi.xlsx", xlsxBytes(t, f), hx...)
	path := batchPath(t, rec.Body.String())
	rec = owner.do("POST", path+"/confirm", url.Values{}, hx...)
	if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "<html") ||
		!strings.Contains(rec.Body.String(), "còn dòng lỗi") || rec.Header().Get("HX-Trigger") != "" {
		t.Fatalf("còn lỗi: %d %q %s", rec.Code, rec.Header().Get("HX-Trigger"), rec.Body.String())
	}
	rec = owner.do("POST", path+"/cancel", url.Values{}, hx...)
	if rec.Code != http.StatusNoContent || productCount(t, s) != 0 {
		t.Fatalf("hủy: %d", rec.Code)
	}
	var st string
	if err := s.DB.QueryRow(context.Background(), `SELECT status FROM import_batches ORDER BY id DESC LIMIT 1`).Scan(&st); err != nil || st != "cancelled" {
		t.Fatalf("lần nhập phải hủy: %q %v", st, err)
	}
}
