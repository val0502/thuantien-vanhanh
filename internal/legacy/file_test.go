package legacy_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/legacy"
	"thuantien/internal/units"
)

// Mẫu nhập hóa đơn cũ (specs/011-chuyen-du-lieu/contracts/mau-nhap-hoa-don-cu.md; QT-04). Mã khách, số giả.

var ict = time.FixedZone("ICT", 7*3600)

func sampleFile() *legacy.File {
	return &legacy.File{
		Orders: []legacy.Order{
			{Code: "HD000100", At: time.Date(2026, 12, 20, 8, 30, 0, 0, ict), CustomerCode: "KH000010", Seller: "NV A",
				PriceList: "Bảng giá chung", Note: "giao chiều", GoodsTotal: 300000, Discount: 10000, Charges: 20000, Due: 310000,
				Cash: 100000, Transfer: 50000,
				Lines: []legacy.Line{
					{ProductCode: "SH-2X4-12", Unit: "cây", Qty: units.MustDecimal("2"), UnitPrice: 120000, Amount: 240000},
					{ProductCode: "SH-2X4-12-MET", Unit: "mét", Qty: units.MustDecimal("1.5"), UnitPrice: 40000, Amount: 60000, Note: "cắt"},
				}},
			{Code: "HD000100.01", At: time.Date(2026, 12, 21, 9, 0, 0, 0, ict), Cancelled: true, GoodsTotal: 0, Due: 0, EditedFrom: "HD000100"},
		},
		Expenses: []legacy.Expense{{Code: "PC000001", At: time.Date(2026, 12, 1, 7, 0, 0, 0, ict), Category: "Xăng/Dầu", Amount: 500000, Note: "xe tải"}},
		Returns:  []legacy.Return{{Code: "TH000001", At: time.Date(2026, 9, 30, 10, 0, 0, 0, ict), CustomerCode: "KH000116", ProductCode: "SO-34-14", Unit: "cây", Qty: units.MustDecimal("2"), Amount: 340000}},
		Costs:    []legacy.Cost{{ProductCode: "SH-2X4-12", Cost: 55044}},
	}
}

func TestQT11_MauNhap_GhiDocLai(t *testing.T) {
	var buf bytes.Buffer
	if err := legacy.Write(&buf, sampleFile()); err != nil {
		t.Fatal(err)
	}
	f, errs, err := legacy.Parse(bytes.NewReader(buf.Bytes()))
	if err != nil || len(errs) > 0 {
		t.Fatalf("đọc: %v %v", err, errs)
	}
	want := sampleFile()
	if len(f.Orders) != 2 || len(f.Expenses) != 1 || len(f.Returns) != 1 || len(f.Costs) != 1 {
		t.Fatalf("số dòng: %d %d %d %d", len(f.Orders), len(f.Expenses), len(f.Returns), len(f.Costs))
	}
	o, w := f.Orders[0], want.Orders[0]
	if o.Code != w.Code || !o.At.Equal(w.At) || o.CustomerCode != w.CustomerCode || o.Seller != w.Seller || o.PriceList != w.PriceList ||
		o.Note != w.Note || o.GoodsTotal != w.GoodsTotal || o.Discount != w.Discount || o.Charges != w.Charges || o.Due != w.Due ||
		o.Cash != w.Cash || o.Transfer != w.Transfer || o.Cancelled || len(o.Lines) != 2 || o.Row != 2 {
		t.Errorf("đơn 1: %+v", o)
	}
	l := o.Lines[1]
	if l.ProductCode != "SH-2X4-12-MET" || l.Unit != "mét" || l.Qty.RatString() != "3/2" || l.UnitPrice != 40000 || l.Amount != 60000 || l.Note != "cắt" || l.Row != 3 {
		t.Errorf("dòng 2: %+v", l)
	}
	if o2 := f.Orders[1]; !o2.Cancelled || o2.EditedFrom != "HD000100" || len(o2.Lines) != 0 {
		t.Errorf("đơn 2: %+v", o2)
	}
	if e := f.Expenses[0]; e.Code != "PC000001" || e.Category != "Xăng/Dầu" || e.Amount != 500000 || e.Note != "xe tải" || !e.At.Equal(want.Expenses[0].At) {
		t.Errorf("phiếu chi: %+v", e)
	}
	if r := f.Returns[0]; r.CustomerCode != "KH000116" || r.ProductCode != "SO-34-14" || r.Qty.RatString() != "2" || r.Amount != 340000 {
		t.Errorf("trả hàng: %+v", r)
	}
	if c := f.Costs[0]; c.ProductCode != "SH-2X4-12" || c.Cost != 55044 {
		t.Errorf("giá vốn: %+v", c)
	}
}

// sheetFile dựng một file từ các trang (tên → dòng), dòng 1 là tiêu đề.
func sheetFile(t *testing.T, sheets map[string][][]string) []byte {
	t.Helper()
	x := excelize.NewFile()
	first := true
	for name, rows := range sheets {
		if first {
			x.SetSheetName("Sheet1", name)
			first = false
		} else {
			x.NewSheet(name)
		}
		for i, r := range rows {
			for j, v := range r {
				cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
				x.SetCellStr(name, cell, v)
			}
		}
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var (
	hOrder = []string{"Mã hóa đơn", "Thời gian", "Trạng thái", "Mã khách", "Người bán", "Bảng giá", "Ghi chú", "Tổng tiền hàng",
		"Giảm giá", "Thu khác", "Cần trả", "Tiền mặt", "Chuyển khoản", "Sửa từ"}
	hLine = []string{"Mã hóa đơn", "Mã hàng", "ĐVT", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền", "Ghi chú"}
)

func TestQT11_MauNhap_Loi(t *testing.T) {
	good := []string{"HD000001", "20/12/2026 08:00:00", "Hoàn thành", "", "", "", "", "100000", "", "", "100000", "100000", "", ""}
	row := func(mod func(r []string)) []string { r := append([]string{}, good...); mod(r); return r }
	line := []string{"HD000001", "SH-2X4-12", "cây", "1", "100000", "", "100000", ""}
	errsOf := func(sheets map[string][][]string) string {
		t.Helper()
		_, errs, err := legacy.Parse(bytes.NewReader(sheetFile(t, sheets)))
		if err != nil {
			return "ERR " + err.Error()
		}
		var s []string
		for _, e := range errs {
			s = append(s, e.Error())
		}
		return strings.Join(s, " | ")
	}
	for _, tc := range []struct {
		name   string
		sheets map[string][][]string
		want   string
	}{
		{"đủ đúng", map[string][][]string{"Hoa don": {hOrder, good}, "Dong hang": {hLine, line}}, ""},
		{"thiếu trang dòng hàng", map[string][][]string{"Hoa don": {hOrder, good}}, `ERR thiếu trang "Dong hang"`},
		{"thiếu cột", map[string][][]string{"Hoa don": {hOrder[:13], good[:13]}, "Dong hang": {hLine, line}}, `ERR trang "Hoa don" thiếu cột "Sửa từ"`},
		{"mã trùng", map[string][][]string{"Hoa don": {hOrder, good, good}, "Dong hang": {hLine, line}},
			"Hoa don dòng 3: mã hóa đơn HD000001 trùng dòng 2"},
		{"dòng hàng của mã lạ", map[string][][]string{"Hoa don": {hOrder, good}, "Dong hang": {hLine, line,
			{"HD000002", "X", "cây", "1", "1", "", "1", ""}}}, "Dong hang dòng 3: không có hóa đơn HD000002 ở trang Hoa don"},
		{"tổng lệch", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[7] = "100001" })}, "Dong hang": {hLine, line}},
			"Hoa don dòng 2: Tổng tiền hàng 100.001 khác tổng Thành tiền 100.000"},
		{"trạng thái lạ", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[2] = "Đang xử lý" })}, "Dong hang": {hLine, line}},
			`Hoa don dòng 2: trạng thái "Đang xử lý" (chỉ Hoàn thành, Đã hủy)`},
		{"thời gian sai", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[1] = "32/12/2026" })}, "Dong hang": {hLine, line}},
			`Hoa don dòng 2: thời gian "32/12/2026" (dd/mm/yyyy hh:mm:ss)`},
		{"số lượng 0", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[7], r[10], r[11] = "0", "0", "0" })},
			"Dong hang": {hLine, {"HD000001", "SH-2X4-12", "cây", "0", "100000", "", "0", ""}}}, "Dong hang dòng 2: số lượng phải lớn hơn 0"},
		{"số lượng 4 số lẻ", map[string][][]string{"Hoa don": {hOrder, good}, "Dong hang": {hLine, {"HD000001", "SH-2X4-12", "cây", "1.0005", "100000", "", "100000", ""}}},
			"Dong hang dòng 2: số lượng 1.0005 quá 3 chữ số lẻ"},
		{"tiền âm", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[11] = "-5" })}, "Dong hang": {hLine, line}},
			`Hoa don dòng 2: Tiền mặt "-5" không phải số tiền`},
		{"thiếu mã hàng", map[string][][]string{"Hoa don": {hOrder, good}, "Dong hang": {hLine, {"HD000001", "", "cây", "1", "100000", "", "100000", ""}}},
			"Dong hang dòng 2: thiếu mã hàng"},
		{"sửa từ mã không có", map[string][][]string{"Hoa don": {hOrder, row(func(r []string) { r[13] = "HD000009" })}, "Dong hang": {hLine, line}},
			""}, // mã gốc có thể đã nhập lần trước: kiểm lúc nhập
	} {
		if got := errsOf(tc.sheets); got != tc.want {
			t.Errorf("%s:\n được %q\n muốn %q", tc.name, got, tc.want)
		}
	}
}
