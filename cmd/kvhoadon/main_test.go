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
	"thuantien/internal/legacy"
)

// Đặc tả 011 câu chuyện 5 (QT-04): lệnh kvhoadon; mã thoát 0 xong, 1 không chạy được, 2 sai tham số, 3 còn chỗ
// chưa xử (chỉ ra báo cáo).

func repoFile(t *testing.T, parts ...string) string {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// xlsx ghi file Excel một hoặc nhiều trang vào dir/name.
func xlsx(t *testing.T, dir, name string, sheets []string, rows map[string][][]string) string {
	t.Helper()
	x := excelize.NewFile()
	for i, sh := range sheets {
		if i == 0 {
			x.SetSheetName("Sheet1", sh)
		} else {
			x.NewSheet(sh)
		}
		for r, row := range rows[sh] {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
				x.SetCellStr(sh, cell, v)
			}
		}
	}
	p := filepath.Join(dir, name)
	if err := x.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestQT11_5_SaiThamSoMaThoat2(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-in", "a.xlsx"}, &out, &errb); code != 2 {
		t.Errorf("thiếu -out, -report: mã thoát %d", code)
	}
	if code := run([]string{"-in", "a.xlsx", "-out", "a.xlsx", "-report", "b.xlsx"}, &out, &errb); code != 2 {
		t.Errorf("-out trùng -in: mã thoát %d", code)
	}
	if code := run([]string{"-khong-co"}, &out, &errb); code != 2 {
		t.Errorf("cờ lạ: mã thoát %d", code)
	}
}

// 5.2: file mẫu ẩn danh chưa có file làm sạch: còn chỗ chưa xử (đơn khách lẻ còn nợ…) → mã thoát 3, có báo cáo,
// không có mẫu nhập.
func TestQT11_5_ChoChuaXuMaThoat3(t *testing.T) {
	dir := t.TempDir()
	out, rep := filepath.Join(dir, "mau.xlsx"), filepath.Join(dir, "bao-cao.xlsx")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-in", repoFile(t, "docs", "du-lieu-mau", "DanhSachChiTietHoaDon_KV12122026-154428-680_andanh.xlsx"),
		"-out", out, "-report", rep}, &stdout, &stderr)
	if code != 3 {
		t.Fatalf("mã thoát %d, muốn 3; %s %s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(rep); err != nil {
		t.Error("không có báo cáo")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("còn chỗ chưa xử mà vẫn ra mẫu nhập")
	}
	if !strings.Contains(stdout.String(), "chưa xử") {
		t.Errorf("màn hình: %s", stdout.String())
	}
}

// 5.1, 5.4: đủ file làm sạch → mẫu nhập + mẫu danh mục cho mã đã xóa; màn hình không có tên, số khách.
func TestQT11_5_ChayDu(t *testing.T) {
	dir := t.TempDir()
	in := xlsx(t, dir, "hd.xlsx", []string{"HD"}, map[string][][]string{"HD": {
		{"Mã hóa đơn", "Thời gian", "Mã khách hàng", "Ghi chú", "Tổng tiền hàng", "Giảm giá hóa đơn", "Thu khác", "Khách cần trả",
			"Khách đã trả", "Chuyển khoản", "Trạng thái", "Mã hàng", "ĐVT", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền"},
		{"HD000101", "20/12/2026 08:30:00", "KH000374", "giao cho Nguyễn Văn Thử 0912345678", "150000", "0", "0", "150000", "150000", "0",
			"Hoàn thành", "OLD1{DEL}", "Cái", "1", "50000", "0", "50000"},
		{"HD000101", "20/12/2026 08:30:00", "KH000374", "", "150000", "0", "0", "150000", "150000", "0",
			"Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"},
	}})
	cash := xlsx(t, dir, "quy.xlsx", []string{"Q"}, map[string][][]string{"Q": {
		{"Mã phiếu", "Thời gian", "Loại thu chi", "Người nộp/nhận", "Giá trị"},
		{"CTM000001", "20/12/2026 17:00:00", "Phiếu chi Xăng/Dầu", "Nguyễn Văn Thử", "-200000"}}})
	clean := xlsx(t, dir, "lam-sach.xlsx", []string{"Gop khach", "Ma da xoa"}, map[string][][]string{
		"Gop khach": {{"Mã khách", "Gộp vào"}, {"KH000374", "KH000048"}},
		"Ma da xoa": {{"Mã KiotViet", "Mã tạo lại", "Tên", "ĐVT", "Nhóm"}, {"OLD1{DEL}", "OLD1-CU", "Hàng cũ một", "Cái", "Khác"}}})
	var cb bytes.Buffer
	if err := catalogfile.Write(&cb, &catalogfile.File{Products: []catalogfile.ProductRow{
		{Code: "SH-2X4-12", Name: "Sắt hộp 20x40", CategoryPath: "Sắt", BaseUnit: "cây", Active: true}}}); err != nil {
		t.Fatal(err)
	}
	cat := filepath.Join(dir, "danh-muc.xlsx")
	if err := os.WriteFile(cat, cb.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cust := xlsx(t, dir, "khach.xlsx", []string{"K"}, map[string][][]string{"K": {
		{"Mã khách hàng", "Tên khách hàng", "Nợ cần thu hiện tại"}, {"KH000048", "Khách A", "0"}, {"KH000374", "Khách B", "50000"}}})
	out, rep, del := filepath.Join(dir, "mau.xlsx"), filepath.Join(dir, "bao-cao.xlsx"), filepath.Join(dir, "ma-da-xoa.xlsx")
	custOut := filepath.Join(dir, "khach-nhap.xlsx")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-in", in, "-cash", cash, "-clean", clean, "-catalog", cat, "-out", out, "-report", rep, "-deleted", del,
		"-customers", cust, "-customers-out", custOut}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("mã thoát %d; %s %s", code, stdout.String(), stderr.String())
	}
	fh, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	f, errs, err := legacy.Parse(fh)
	fh.Close()
	if err != nil || len(errs) > 0 || len(f.Orders) != 1 || f.Orders[0].CustomerCode != "KH000048" || f.Orders[0].Lines[0].ProductCode != "OLD1-CU" ||
		len(f.Expenses) != 1 {
		t.Fatalf("mẫu nhập: %+v %v %v", f, errs, err)
	}
	dh, err := os.Open(del)
	if err != nil {
		t.Fatal(err)
	}
	df, err := catalogfile.Read(dh)
	dh.Close()
	if err != nil || len(df.Products) != 1 || df.Products[0].Code != "OLD1-CU" || df.Products[0].Active || df.Products[0].BaseUnit != "cái" {
		t.Fatalf("mẫu danh mục mã đã xóa: %+v %v", df, err)
	}
	ch, err := os.Open(custOut)
	if err != nil {
		t.Fatal(err)
	}
	cx, err := excelize.OpenReader(ch)
	ch.Close()
	if err != nil {
		t.Fatal(err)
	}
	crows, _ := cx.GetRows(cx.GetSheetList()[0])
	if len(crows) != 2 || crows[1][0] != "KH000048" || crows[1][2] != "50000" {
		t.Errorf("file khách để nhập (bỏ khách gộp, cộng nợ): %v", crows)
	}
	if !strings.Contains(stdout.String(), "bỏ 1 khách gộp") {
		t.Errorf("màn hình: %s", stdout.String())
	}
	for _, bad := range []string{"Nguyễn", "0912345678"} {
		if strings.Contains(stdout.String()+stderr.String(), bad) {
			t.Errorf("màn hình lộ %q", bad)
		}
	}
	if !strings.Contains(stdout.String(), "1 hóa đơn") {
		t.Errorf("màn hình: %s", stdout.String())
	}
}
