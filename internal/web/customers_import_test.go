package web

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/config"
)

// Câu chuyện 6 của specs/003-khach-hang trên web: trang /customers/import chỉ cho chủ (contracts/man-hinh.md;
// tiêu chí 6.1–6.6) [KH-01].

func sampleFile(t *testing.T, name string) []byte {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "du-lieu-mau", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func custSheet(t *testing.T, rows [][]string) []byte {
	t.Helper()
	x := excelize.NewFile()
	for i, r := range rows {
		for j, v := range r {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			x.SetCellStr("Sheet1", cell, v)
		}
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestKH6_Web_NhapKhach(t *testing.T) {
	s, owner, staff := newTestServer(t)
	// 6.6: nhân viên không mở, không gửi được; trang Khách hàng không có nút nhập cho nhân viên.
	if rec := staff.do("GET", "/customers/import", nil); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên mở trang nhập: %d", rec.Code)
	}
	if rec := staff.upload("/customers/import", "file", "k.xlsx", sampleFile(t, "DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx")); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên gửi file: %d", rec.Code)
	}
	if strings.Contains(staff.do("GET", "/customers", nil).Body.String(), `href="/customers/import"`) {
		t.Error("trang Khách hàng có nút nhập cho nhân viên")
	}
	if !strings.Contains(owner.do("GET", "/customers", nil).Body.String(), `href="/customers/import"`) {
		t.Error("trang Khách hàng thiếu nút nhập cho chủ")
	}
	body := owner.do("GET", "/customers/import", nil).Body.String()
	if !strings.Contains(body, `enctype="multipart/form-data"`) || !strings.Contains(body, `name="file"`) || !strings.Contains(body, "một lần") {
		t.Errorf("trang nhập: %s", body)
	}

	// Sai mẫu: file danh mục hàng.
	rec := owner.upload("/customers/import", "file", "sp.xlsx", sampleFile(t, "DanhSachSanPham_KV12122026-154332-781.xlsx"))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "không phải file danh sách khách KiotViet") {
		t.Errorf("file danh mục hàng: %d", rec.Code)
	}
	// 6.2: dòng lỗi, báo từng dòng, không ghi gì.
	h := []string{"Mã khách hàng", "Tên khách hàng", "Điện thoại", "Địa chỉ", "Ngày tạo"}
	rec = owner.upload("/customers/import", "file", "loi.xlsx", custSheet(t, [][]string{h, {"KH000001", "A"}, {"", "B"}, {"KH000001", "C"}}))
	body = rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "Dòng 3: thiếu mã khách") || !strings.Contains(body, "Dòng 4: mã KH000001 trùng dòng 2") {
		t.Errorf("file có dòng lỗi: %d %s", rec.Code, body)
	}
	var n int
	if err := s.DB.QueryRow(t.Context(), `SELECT count(*) FROM customers`).Scan(&n); err != nil || n != 0 {
		t.Errorf("file lỗi mà đã ghi %d khách (%v)", n, err)
	}
	// 6.1: file ẩn danh thật vào hết.
	rec = owner.upload("/customers/import", "file", "k.xlsx", sampleFile(t, "DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đã nhập 542 khách") {
		t.Errorf("nhập file thật: %d %s", rec.Code, rec.Body.String())
	}
	// 6.3: nhập lại lần hai: mã đã có, không ghi.
	rec = owner.upload("/customers/import", "file", "k.xlsx", sampleFile(t, "DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx"))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đã có trong hệ thống") {
		t.Errorf("nhập lại: %d", rec.Code)
	}
	// Không chọn file.
	if rec := owner.upload("/customers/import", "khac", "k.xlsx", []byte("x")); rec.Code != http.StatusBadRequest {
		t.Errorf("không có ô file: %d", rec.Code)
	}
}
