package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalogfile"
	"thuantien/internal/config"
)

func repoFile(t *testing.T, parts ...string) string {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

func TestSaiThamSoMaThoat2(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-in", "a.xlsx"}, &out, &errb); code != 2 {
		t.Fatalf("thiếu -out, -report: mã thoát %d", code)
	}
	if code := run([]string{"-khong-co"}, &out, &errb); code != 2 {
		t.Fatalf("cờ lạ: mã thoát %d", code)
	}
}

// Tiêu chí 1.8: thiếu cột thì mã thoát 1, nêu cột thiếu, không tạo file.
func TestThieuCotMaThoat1KhongTaoFile(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sai.xlsx")
	x := excelize.NewFile()
	x.SetCellStr("Sheet1", "A1", "Mã hàng")
	if err := x.SaveAs(in); err != nil {
		t.Fatal(err)
	}
	out, rep := filepath.Join(dir, "out.xlsx"), filepath.Join(dir, "rep.xlsx")
	var o, e bytes.Buffer
	code := run([]string{"-in", in, "-fixes", repoFile(t, "data", "kiotviet", "bang-sua-tay.csv"), "-out", out, "-report", rep}, &o, &e)
	if code != 1 || !strings.Contains(e.String(), "Nhóm hàng(3 Cấp)") {
		t.Fatalf("mã thoát %d, lỗi %q", code, e.String())
	}
	for _, p := range []string{out, rep} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("không được tạo %s", p)
		}
	}
	code = run([]string{"-in", filepath.Join(dir, "khong-co.xlsx"), "-out", out, "-report", rep}, &o, &e)
	if code != 1 {
		t.Fatalf("file không có: mã thoát %d", code)
	}
}

// Chạy trên file mẫu: mã thoát 0, file kết quả đọc được bằng mẫu nhập, có báo cáo, in tóm tắt.
func TestChayTrenFileMau(t *testing.T) {
	dir := t.TempDir()
	out, rep := filepath.Join(dir, "MauNhap.xlsx"), filepath.Join(dir, "BaoCao.xlsx")
	var o, e bytes.Buffer
	code := run([]string{"-in", repoFile(t, "docs", "du-lieu-mau", "DanhSachSanPham_KV12122026-154332-781.xlsx"),
		"-fixes", repoFile(t, "data", "kiotviet", "bang-sua-tay.csv"), "-out", out, "-report", rep}, &o, &e)
	if code != 0 {
		t.Fatalf("mã thoát %d: %s", code, e.String())
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(b))
	if err != nil || len(f.Products) != 2356 || len(f.Units) != 174 {
		t.Fatalf("file kết quả: %v", err)
	}
	x, err := excelize.OpenFile(rep)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if got := strings.Join(x.GetSheetList(), ","); got != "TongHop,QuyDoi,DonVi,DoiMa,NghiHangDat,SuaTay,Loi" {
		t.Fatalf("trang báo cáo: %s", got)
	}
	if !strings.Contains(o.String(), "2356 hàng") {
		t.Fatalf("tóm tắt: %q", o.String())
	}
}

// Bảng sửa tay không bắt buộc.
func TestKhongCoBangSuaTay(t *testing.T) {
	dir := t.TempDir()
	var o, e bytes.Buffer
	code := run([]string{"-in", repoFile(t, "docs", "du-lieu-mau", "DanhSachSanPham_KV12122026-154332-781.xlsx"),
		"-out", filepath.Join(dir, "o.xlsx"), "-report", filepath.Join(dir, "r.xlsx")}, &o, &e)
	if code != 0 {
		t.Fatalf("mã thoát %d: %s", code, e.String())
	}
}

// FR-023: không bao giờ ghi đè file gốc.
func TestKhongGhiDeFileGoc(t *testing.T) {
	var o, e bytes.Buffer
	for _, args := range [][]string{
		{"-in", "a.xlsx", "-out", "a.xlsx", "-report", "r.xlsx"},
		{"-in", "a.xlsx", "-out", "o.xlsx", "-report", "./a.xlsx"},
		{"-in", "a.xlsx", "-out", "o.xlsx", "-report", "o.xlsx"},
	} {
		if code := run(args, &o, &e); code != 2 {
			t.Errorf("%v: mã thoát %d", args, code)
		}
	}
}
