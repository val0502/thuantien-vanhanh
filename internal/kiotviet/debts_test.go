package kiotviet

import (
	"strings"
	"testing"
)

// Đặc tả 011 câu chuyện 2.2 (QT-04): đọc cột "Nợ cần thu hiện tại" của file khách KiotViet để so nợ sau khi nhập.
func TestQT11_2_2_DocNoKhach(t *testing.T) {
	ds, err := ReadCustomerDebts(customerSample(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 542 {
		t.Fatalf("đọc %d khách, muốn 542", len(ds))
	}
	var owe int
	for _, d := range ds {
		if d.Code == "" || d.Line < 2 {
			t.Fatalf("dòng hỏng: %+v", d)
		}
		if d.Debt != 0 {
			owe++
		}
	}
	if owe == 0 {
		t.Error("không khách nào có nợ: đọc sai cột")
	}
	rows := [][]string{{"Mã khách hàng", "Nợ cần thu hiện tại"}, {"KH000001", "1.250.000"}, {"KH000002", "-60000"}, {"KH000003", ""},
		{"KH000004", "1250000.5"}}
	ds, err = ReadCustomerDebts(sheet(t, rows))
	if err == nil || !strings.Contains(err.Error(), "dòng 5") {
		t.Errorf("số lẻ phải báo lỗi dòng 5: %v", err)
	}
	ds, err = ReadCustomerDebts(sheet(t, rows[:4]))
	if err != nil || len(ds) != 3 || ds[0].Debt != 1250000 || ds[1].Debt != -60000 || ds[2].Debt != 0 {
		t.Errorf("đọc nợ: %+v %v", ds, err)
	}
	if _, err := ReadCustomerDebts(sheet(t, [][]string{{"Mã khách hàng"}, {"KH000001"}})); err == nil || !strings.Contains(err.Error(), "Nợ cần thu hiện tại") {
		t.Errorf("thiếu cột nợ: %v", err)
	}
}
