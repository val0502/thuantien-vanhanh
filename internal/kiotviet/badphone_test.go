package kiotviet

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/customers"
)

// Quyết định 11 (31/12/2026): file khách để nhập bỏ trống số sai dạng, giữ khách, trả mã các khách đã bỏ số.
func TestQT11_SoSaiDang_BoSoGiuKhach(t *testing.T) {
	x := excelize.NewFile()
	for i, h := range []string{ColCustCode, ColCustName, ColCustPhone, ColCustAddress, ColCustCreated, ColCustDebt} {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		x.SetCellStr("Sheet1", c, h)
	}
	day := time.Date(2026, 7, 17, 9, 30, 0, 0, time.UTC)
	x.SetSheetRow("Sheet1", "A2", &[]any{"KH000130", "Khách A", "09000001301", "", day, 100000})        // 11 số
	x.SetSheetRow("Sheet1", "A3", &[]any{"KH000010", "Khách B", "0900 000 010", "Ấp 1", day, 0})        // đúng (có cách)
	x.SetSheetRow("Sheet1", "A4", &[]any{"KH000217", "Khách C", "0900000217 - 0911222333", "", day, 0}) // hai số
	x.SetSheetRow("Sheet1", "A5", &[]any{"KH000048", "Khách D", "", "", day, 50000})                    // không số
	x.SetSheetRow("Sheet1", "A6", &[]any{"KH000496", "Khách E", "090000496", "", day, 0})               // 9 số
	x.SetSheetRow("Sheet1", "A7", &[]any{"KH000011", "Khách F", "+84900000011", "", day, 0})            // đúng (+84)
	f := "dd/mm/yyyy hh:mm"
	st, err := x.NewStyle(&excelize.Style{CustomNumFmt: &f})
	if err != nil {
		t.Fatal(err)
	}
	x.SetCellStyle("Sheet1", "E2", "E7", st)
	var src, buf bytes.Buffer
	if err := x.Write(&src); err != nil {
		t.Fatal(err)
	}
	codes, err := ClearBadPhones(bytes.NewReader(src.Bytes()), &buf)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"KH000130", "KH000217", "KH000496"}; !reflect.DeepEqual(codes, want) {
		t.Errorf("mã bỏ số %v, muốn %v", codes, want)
	}
	rows, err := ReadCustomers(bytes.NewReader(buf.Bytes()))
	if err != nil || len(rows) != 6 {
		t.Fatalf("đọc lại: %d dòng %v", len(rows), err)
	}
	phones := map[string]string{}
	for _, r := range rows {
		phones[r.Code] = r.Phone
		if r.CreatedAt.Format("02/01/2006 15:04") != "17/07/2026 09:30" {
			t.Errorf("%s ngày tạo %v", r.Code, r.CreatedAt)
		}
		// Số còn lại phải qua được luật số của hệ thống (nhập file khách sẽ không chặn).
		if _, err := customers.NormalizePhone(r.Phone); err != nil {
			t.Errorf("%s số %q vẫn sai dạng", r.Code, r.Phone)
		}
	}
	want := map[string]string{"KH000130": "", "KH000010": "0900 000 010", "KH000217": "", "KH000048": "", "KH000496": "", "KH000011": "+84900000011"}
	if !reflect.DeepEqual(phones, want) {
		t.Errorf("số sau khi bỏ: %v", phones)
	}
	// Tên, địa chỉ, nợ giữ nguyên.
	ds, err := ReadCustomerDebts(bytes.NewReader(buf.Bytes()))
	if err != nil || len(ds) != 6 || ds[0].Debt != 100000 || ds[3].Debt != 50000 {
		t.Errorf("nợ sau khi bỏ số: %+v %v", ds, err)
	}
	if rows[1].Name != "Khách B" || rows[1].Address != "Ấp 1" {
		t.Errorf("dòng KH000010: %+v", rows[1])
	}
}

// File khách không có cột điện thoại: chép nguyên, không bỏ gì.
func TestQT11_SoSaiDang_KhongCotSo(t *testing.T) {
	var buf bytes.Buffer
	codes, err := ClearBadPhones(sheet(t, [][]string{{ColCustCode, ColCustName, ColCustDebt}, {"KH000048", "Khách A", "0"}}), &buf)
	if err != nil || len(codes) != 0 || buf.Len() == 0 {
		t.Errorf("không cột số: %v %v %d", codes, err, buf.Len())
	}
}
