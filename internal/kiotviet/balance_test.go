package kiotviet

import (
	"strings"
	"testing"

	"thuantien/internal/legacy"
)

// Quyết định 10 (31/12/2026): đơn khách lẻ còn nợ / trả dư có cách xử CÂN thì đã trả = cần trả, ghi chú giữ số gốc.
func TestQT11_T5_CanVeKhong(t *testing.T) {
	cl, err := ReadClean(book(t, []string{SheetSpecial}, map[string][][]string{
		SheetSpecial: {{"Mã hóa đơn", "Cách xử", "Mã khách"}, {"HD000120", "cân", ""}, {"HD000121", "CÂN", ""}, {"HD000122", "CÂN", ""}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]string{kvInvoiceHead,
		// Còn nợ 60.000 (đã trả 40.000, 10.000 chuyển khoản): phần thiếu cộng vào tiền mặt.
		inv("HD000120", "23/12/2026 10:00:00", "", "100000", "0", "0", "100000", "40000", "10000", "Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"),
		// Trả dư 30.000, tiền mặt chỉ 20.000: bớt hết tiền mặt rồi bớt chuyển khoản 10.000.
		inv("HD000121", "23/12/2026 11:00:00", "", "100000", "0", "0", "100000", "130000", "110000", "Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"),
		// Chưa trả đồng nào.
		inv("HD000122", "23/12/2026 12:00:00", "", "100000", "0", "0", "100000", "0", "0", "Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"),
	}
	f, rep := ConvertInvoices(InvoiceInput{Invoices: readInv(t, rows), Clean: cl, Catalog: smallCatalog()})
	if f == nil || len(rep.Problems) > 0 {
		t.Fatalf("không phải có chỗ cần xử: %+v", rep.Problems)
	}
	if rep.Special != 3 {
		t.Errorf("đơn đặc biệt đã xử %d, muốn 3", rep.Special)
	}
	by := map[string]legacy.Order{}
	for _, o := range f.Orders {
		by[o.Code] = o
	}
	for _, c := range []struct {
		code           string
		cash, transfer int64
		note           string
	}{
		{"HD000120", 90000, 10000, "KiotViet ghi còn nợ 60.000, cân về 0 khi chuyển dữ liệu"},
		{"HD000121", 0, 100000, "KiotViet ghi trả dư 30.000, cân về 0 khi chuyển dữ liệu"},
		{"HD000122", 100000, 0, "KiotViet ghi còn nợ 100.000, cân về 0 khi chuyển dữ liệu"},
	} {
		o := by[c.code]
		if o.CustomerCode != "" || o.Cash != c.cash || o.Transfer != c.transfer || o.Cash+o.Transfer != o.Due {
			t.Errorf("%s: khách %q tiền mặt %d chuyển khoản %d cần trả %d; muốn khách lẻ, %d, %d", c.code, o.CustomerCode, o.Cash, o.Transfer, o.Due, c.cash, c.transfer)
		}
		// Ghi chú cũ của đơn vẫn giữ, thêm câu cân.
		if !strings.HasPrefix(o.Note, "Giao cho") || !strings.HasSuffix(o.Note, c.note) {
			t.Errorf("%s ghi chú: %q", c.code, o.Note)
		}
	}
}
