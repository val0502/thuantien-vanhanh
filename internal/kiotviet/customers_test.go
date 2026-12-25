package kiotviet

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/config"
)

// Câu chuyện 6 của specs/003-khach-hang: đọc file "Danh sách khách hàng" xuất từ KiotViet (research R11) [KH-01].
// Bản ẩn danh 23/12/2026: 542 khách, mã KH000001…KH000540 và 2 mã giả KHX… (mã thật là số điện thoại).

func customerSample(t *testing.T) *os.File {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(root, "docs", "du-lieu-mau", "DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// sheet dựng file Excel một trang từ các dòng (dòng đầu là tên cột).
func sheet(t *testing.T, rows [][]string) *bytes.Reader {
	t.Helper()
	x := excelize.NewFile()
	for i, r := range rows {
		for j, v := range r {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			if err := x.SetCellStr("Sheet1", cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestKH6_DocFileKhach(t *testing.T) {
	rows, err := ReadCustomers(customerSample(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 542 {
		t.Fatalf("đọc %d khách, muốn 542", len(rows))
	}
	kh, khx := regexp.MustCompile(`^KH\d{6}$`), 0
	n := 0
	for _, r := range rows {
		switch {
		case kh.MatchString(r.Code):
			n++
		case strings.HasPrefix(r.Code, "KHX"):
			khx++
		}
	}
	if n != 540 || khx != 2 {
		t.Errorf("mã KH+6 số: %d (muốn 540), mã KHX: %d (muốn 2)", n, khx)
	}
	r := rows[0]
	want := time.Date(2026, 12, 23, 13, 39, 23, 0, time.FixedZone("ICT", 7*3600))
	if r.Line != 2 || r.Code != "KH000540" || r.Name != "Khách KH000540" || r.Phone != "0900000001" || !r.CreatedAt.Equal(want) {
		t.Errorf("dòng đầu: %+v; muốn dòng 2, KH000540, ngày tạo %v", r, want)
	}
}

func TestKH6_DocFileKhach_SaiMau(t *testing.T) {
	// Thiếu cột: báo đủ tên các cột thiếu.
	_, err := ReadCustomers(sheet(t, [][]string{{"Mã khách hàng", "Tên khách hàng"}, {"KH000001", "Khách A"}}))
	if err == nil || !strings.Contains(err.Error(), "thiếu cột Điện thoại, Địa chỉ, Ngày tạo") {
		t.Errorf("thiếu cột: %v", err)
	}
	// Đưa nhầm file danh mục hàng: báo sai mẫu.
	f, err := os.Open(samplePath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := ReadCustomers(f); err == nil || !strings.Contains(err.Error(), "không phải file danh sách khách KiotViet") {
		t.Errorf("file danh mục hàng: %v", err)
	}
	// Không phải Excel.
	if _, err := ReadCustomers(strings.NewReader("abc")); err == nil {
		t.Error("file không phải Excel mà không báo")
	}
}

// Dòng trống bỏ qua; số dòng theo Excel; chữ bỏ khoảng trắng đầu cuối; ngày tạo trống thì zero, sai dạng thì
// giữ chữ gốc để báo lúc nhập.
func TestKH6_DocFileKhach_Dong(t *testing.T) {
	h := []string{"Mã khách hàng", "Tên khách hàng", "Điện thoại", "Địa chỉ", "Ngày tạo"}
	rows, err := ReadCustomers(sheet(t, [][]string{h,
		{" KH000007 ", " Chủ nhà A ", "0900 000 019", "Ấp 1", "2026-07-22 08:05:00"},
		{"", "", "", "", ""},
		{"KH000008", "Chủ nhà B", "", "", ""},
		{"KH000009", "Chủ nhà C", "", "", "hôm qua"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Line != 2 || rows[1].Line != 4 || rows[2].Line != 5 {
		t.Fatalf("dòng: %+v", rows)
	}
	if rows[0].Code != "KH000007" || rows[0].Name != "Chủ nhà A" || rows[0].Phone != "0900 000 019" || rows[0].Address != "Ấp 1" {
		t.Errorf("dòng 2: %+v", rows[0])
	}
	if !rows[0].CreatedAt.Equal(time.Date(2026, 7, 22, 8, 5, 0, 0, time.FixedZone("ICT", 7*3600))) {
		t.Errorf("ngày tạo dòng 2: %v", rows[0].CreatedAt)
	}
	if !rows[1].CreatedAt.IsZero() || rows[1].CreatedRaw != "" {
		t.Errorf("ngày tạo trống: %+v", rows[1])
	}
	if !rows[2].CreatedAt.IsZero() || rows[2].CreatedRaw != "hôm qua" {
		t.Errorf("ngày tạo sai dạng: %+v", rows[2])
	}
}
