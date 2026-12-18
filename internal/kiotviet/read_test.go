package kiotviet

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/config"
)

// samplePath là file KiotViet mẫu thật (constitution III).
func samplePath(t *testing.T) string {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "docs", "du-lieu-mau", "DanhSachSanPham_KV12122026-154332-781.xlsx")
}

func fixesPath(t *testing.T) string {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "data", "kiotviet", "bang-sua-tay.csv")
}

func readSample(t *testing.T) []Row {
	t.Helper()
	f, err := os.Open(samplePath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestReadFileMau(t *testing.T) {
	rows := readSample(t)
	if len(rows) != 2530 {
		t.Fatalf("muốn 2.530 dòng, got %d", len(rows))
	}
	var sh *Row
	for i := range rows {
		if rows[i].Code == "SH-2X4-12" {
			sh = &rows[i]
		}
	}
	if sh == nil || sh.Unit != "Cây" || sh.Category != "SẮT THÉP>>SẮT HỘP" || sh.Weight != "5.94" || sh.Related != "SH-13X26-9" ||
		sh.Attributes != "KÍCH THƯỚC:20x40mm|ĐỘ DÀY:1.2mm|CHIỀU DÀI:6000mm" || sh.Type != "Hàng hóa" || sh.Active != "1" {
		t.Fatalf("SH-2X4-12 = %+v", sh)
	}
}

// Tiêu chí 1.8: file thiếu cột thì dừng và nói rõ thiếu cột nào.
func TestUS1_AC8_ThieuCot(t *testing.T) {
	x := excelize.NewFile()
	cols := []string{"Loại hàng", "Mã hàng", "Tên hàng", "ĐVT", "Mô tả"}
	for i, c := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		x.SetCellStr("Sheet1", cell, c)
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	_, err := Read(bytes.NewReader(buf.Bytes()))
	if err == nil {
		t.Fatal("thiếu cột mà không báo lỗi")
	}
	for _, want := range []string{"Nhóm hàng(3 Cấp)", "Mã ĐVT Cơ bản", "Quy đổi", "Hàng thành phần", "Mã HH Liên quan"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("lỗi phải nêu cột %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "Mô tả") {
		t.Error("cột Mô tả không bắt buộc (không chuyển, quyết định 12/12/2026)")
	}
	if _, err := Read(strings.NewReader("không phải excel")); err == nil {
		t.Fatal("file hỏng phải báo lỗi")
	}
}
