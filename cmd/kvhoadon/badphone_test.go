package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Quyết định 11 (31/12/2026): -customers-out bỏ trống số sai dạng, giữ khách; màn hình báo mã, không in số.
func TestQT11_SoSaiDang_KvHoaDon(t *testing.T) {
	dir := t.TempDir()
	in := xlsx(t, dir, "hd.xlsx", []string{"HD"}, map[string][][]string{"HD": {
		{"Mã hóa đơn", "Thời gian", "Mã khách hàng", "Ghi chú", "Tổng tiền hàng", "Giảm giá hóa đơn", "Thu khác", "Khách cần trả",
			"Khách đã trả", "Chuyển khoản", "Trạng thái", "Mã hàng", "ĐVT", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền"},
		{"HD000101", "20/12/2026 08:30:00", "KH000130", "", "100000", "0", "0", "100000", "100000", "0",
			"Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"},
	}})
	cust := xlsx(t, dir, "khach.xlsx", []string{"K"}, map[string][][]string{"K": {
		{"Mã khách hàng", "Tên khách hàng", "Điện thoại", "Nợ cần thu hiện tại"},
		{"KH000130", "Khách A", "09000001301", "0"},
		{"KH000010", "Khách B", "0900000010", "0"},
		{"KH000217", "Khách C", "0900000217/0911222333", "0"}}})
	out, rep, custOut := filepath.Join(dir, "mau.xlsx"), filepath.Join(dir, "bao-cao.xlsx"), filepath.Join(dir, "khach-nhap.xlsx")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-in", in, "-out", out, "-report", rep, "-customers", cust, "-customers-out", custOut}, &stdout, &stderr); code != 0 {
		t.Fatalf("mã thoát %d; %s %s", code, stdout.String(), stderr.String())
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
	rows, _ := cx.GetRows(cx.GetSheetList()[0])
	if len(rows) != 4 || len(rows[1]) < 3 || rows[1][2] != "" || rows[2][2] != "0900000010" || rows[3][2] != "" || rows[1][0] != "KH000130" {
		t.Errorf("file khách để nhập: %v", rows)
	}
	if !strings.Contains(stdout.String(), "bỏ số sai dạng của 2 khách (giữ khách): KH000130, KH000217") {
		t.Errorf("màn hình: %s", stdout.String())
	}
	for _, bad := range []string{"09000001301", "0911222333", "Khách A"} {
		if strings.Contains(stdout.String()+stderr.String(), bad) {
			t.Errorf("màn hình lộ %q", bad)
		}
	}
}
