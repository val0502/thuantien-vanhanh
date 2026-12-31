package kiotviet

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalogfile"
	"thuantien/internal/legacy"
	"thuantien/internal/units"
)

// Đặc tả 011 câu chuyện 5 (QT-04): công cụ đọc hóa đơn KiotViet + file làm sạch, ra mẫu nhập hóa đơn cũ
// (contracts/mau-nhap-hoa-don-cu.md) và báo cáo; còn chỗ chưa xử thì không ra mẫu. Khách chỉ qua mã.

// book dựng file Excel nhiều trang (thứ tự trang theo names).
func book(t *testing.T, names []string, sheets map[string][][]string) *bytes.Reader {
	t.Helper()
	x := excelize.NewFile()
	for i, name := range names {
		if i == 0 {
			if err := x.SetSheetName("Sheet1", name); err != nil {
				t.Fatal(err)
			}
		} else if _, err := x.NewSheet(name); err != nil {
			t.Fatal(err)
		}
		for r, row := range sheets[name] {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
				if err := x.SetCellStr(name, cell, v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

var kvInvoiceHead = []string{"Mã hóa đơn", "Thời gian", "Mã khách hàng", "Bảng giá", "Người bán", "Ghi chú", "Tổng tiền hàng",
	"Giảm giá hóa đơn", "Thu khác", "Khách cần trả", "Khách đã trả", "Tiền mặt", "Thẻ", "Ví", "Chuyển khoản", "Trạng thái",
	"Mã hàng", "ĐVT", "Ghi chú hàng hóa", "Số lượng", "Đơn giá", "Giảm giá", "Giá bán", "Thành tiền"}

// inv: một dòng file hóa đơn KiotViet: đầu đơn (mã, giờ, khách, tổng, giảm, thu khác, cần trả, đã trả, chuyển khoản,
// trạng thái) + dòng hàng (mã, ĐVT, SL, đơn giá, giảm, thành tiền).
func inv(code, at, cust, goods, disc, charge, due, paid, transfer, status, prod, unit, qty, price, ldisc, amount string) []string {
	return []string{code, at, cust, "Bảng giá chung", "NV A", "Giao cho Nguyễn Văn Thử 0912345678", goods, disc, charge, due, paid,
		"", "0", "0", transfer, status, prod, unit, "", qty, price, ldisc, "", amount}
}

func smallCatalog() *Catalog {
	return CatalogOf(&catalogfile.File{
		Products: []catalogfile.ProductRow{
			{Code: "SH-2X4-12", BaseUnit: "cây"},
			{Code: "NANO9-394", BaseUnit: "mét", OldCodes: []string{"NANO9-394-CU"}},
			{Code: "XM-HT-GOP", BaseUnit: "bao"},
		},
		Units: []catalogfile.UnitRow{{ProductCode: "SH-2X4-12", Unit: "mét", BigUnit: "cây", N: units.MustDecimal("6"), OldCodes: []string{"SH-2X4-12-MET"}}},
	})
}

func smallClean(t *testing.T) *Clean {
	t.Helper()
	cl, err := ReadClean(book(t, []string{SheetCodeMap, SheetMerge, SheetSpecial, SheetDeleted, legacy.SheetCosts}, map[string][][]string{
		SheetCodeMap:      {{"Mã KiotViet", "Mã mới"}, {"XM-HT-40", "XM-HT-GOP"}, {"xm-ht-50", "XM-HT-GOP"}},
		SheetMerge:        {{"Mã khách", "Gộp vào"}, {"KH000374", "KH000048"}, {"KH000375", "GIỮ"}},
		SheetSpecial:      {{"Mã hóa đơn", "Cách xử", "Mã khách"}, {"HD000110", "GÁN", "KH000010"}, {"HD000111", "GIỮ", ""}},
		SheetDeleted:      {{"Mã KiotViet", "Mã tạo lại", "Tên", "ĐVT", "Nhóm"}, {"OLD1{DEL}", "OLD1-CU", "Hàng cũ một", "Cái", "Khác"}},
		legacy.SheetCosts: {{"Mã hàng", "Giá vốn"}, {"SH-2X4-12", "50000"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func smallInvoices() [][]string {
	return [][]string{kvInvoiceHead,
		// Hoàn thành, khách gộp KH000374 → KH000048; trả 150.000 (50.000 chuyển khoản); đổi mã XM; mét theo mã đơn vị.
		inv("HD000101", "20/12/2026 08:30:00", "KH000374", "300000", "10000", "20000", "310000", "150000", "50000", "Hoàn thành", "XM-HT-40", "Bao", "2", "100000", "0", "200000"),
		inv("HD000101", "20/12/2026 08:30:00", "KH000374", "300000", "10000", "20000", "310000", "150000", "50000", "Hoàn thành", "SH-2X4-12-MET", "m", "2.5", "40000", "0", "100000"),
		// Đã hủy, khách đã xóa: thành khách lẻ, không phải chỗ cần xử.
		inv("HD000102", "20/12/2026 09:00:00", "{DEL}KH000099", "90000", "0", "0", "90000", "0", "0", "Đã hủy", "NANO9-394", "Mét", "1", "90000", "0", "90000"),
		// Cặp sửa: HD000103 (hủy) → .01 (hủy) → .02.
		inv("HD000103", "21/12/2026 07:00:00", "KH000010", "100000", "0", "0", "100000", "0", "0", "Đã hủy", "NANO9-394", "mét", "1", "100000", "0", "100000"),
		inv("HD000103.01", "21/12/2026 07:10:00", "KH000010", "100000", "0", "0", "100000", "0", "0", "Đã hủy", "NANO9-394", "mét", "1", "100000", "0", "100000"),
		inv("HD000103.02", "21/12/2026 07:20:00", "KH000010", "120000", "0", "0", "120000", "120000", "0", "Hoàn thành", "NANO9-394-CU", "mét", "1.2", "100000", "0", "120000"),
		// HDO, giờ dạng số Excel (46378,5 = 22/12/2026 12:00); món mã đã xóa tạo lại; giảm trên đơn vị.
		inv("HDO1766540000123_1766540000", "46378.5", "", "55000", "0", "0", "55000", "55000", "0", "Hoàn thành", "OLD1{DEL}", "Cái", "1", "50000", "5000", "45000"),
		inv("HDO1766540000123_1766540000", "46378.5", "", "55000", "0", "0", "55000", "55000", "0", "Hoàn thành", "OLD1{DEL1}", "Cái", "1", "10000", "0", "10000"),
		// Khách lẻ còn nợ (GÁN KH000010), khách lẻ trả dư (GIỮ).
		inv("HD000110", "23/12/2026 10:00:00", "", "100000", "0", "0", "100000", "40000", "0", "Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"),
		inv("HD000111", "23/12/2026 11:00:00", "", "100000", "0", "0", "100000", "120000", "0", "Hoàn thành", "SH-2X4-12", "Cây", "1", "100000", "0", "100000"),
		// Khách KH000375 GIỮ (không gộp).
		inv("HD000112", "23/12/2026 12:00:00", "KH000375", "100000", "0", "0", "100000", "100000", "100000", "Hoàn thành", "SH-2X4-12", "cây", "1", "100000", "0", "100000"),
	}
}

func readInv(t *testing.T, rows [][]string) []Invoice {
	t.Helper()
	invs, err := ReadInvoices(sheet(t, rows))
	if err != nil {
		t.Fatal(err)
	}
	return invs
}

var cashHead = []string{"Mã phiếu", "Thời gian", "Loại thu chi", "Người nộp/nhận", "Giá trị"}

func smallCash(t *testing.T) []CashRow {
	t.Helper()
	var out []CashRow
	for _, rows := range [][][]string{
		{cashHead, {"CTM000001", "20/12/2026 17:00:00", "Phiếu chi Xăng/Dầu", "Nguyễn Văn Thử", "-200000"},
			{"TTHD000101", "20/12/2026 08:30:00", "Phiếu thu Tiền khách trả", "Nguyễn Văn Thử", "150000"}, {"", "", "", "", "-200000"}},
		{cashHead, {"CTM000001", "20/12/2026 17:00:00", "Phiếu chi Xăng/Dầu", "Nguyễn Văn Thử", "-200000"},
			{"PCPN000001", "21/12/2026 17:00:00", "Phiếu chi Tiền trả NCC", "NCC", "-1000000"}},
	} {
		cs, err := ReadCashBook(sheet(t, rows))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, cs...)
	}
	return out
}

func smallReturns(t *testing.T) []ReturnRow {
	t.Helper()
	rs, err := ReadReturns(sheet(t, [][]string{
		{"Mã trả hàng", "Thời gian", "Mã hóa đơn", "Mã khách hàng", "Tên khách hàng", "Cần trả khách", "Mã hàng", "ĐVT", "Số lượng", "Giá bán", "Giảm giá"},
		{"TH000001", "24/12/2026 08:00:00", "HD000101", "KH000374", "Nguyễn Văn Thử", "130000", "XM-HT-40", "Bao", "1", "100000", "0"},
		{"TH000001", "24/12/2026 08:00:00", "HD000101", "KH000374", "Nguyễn Văn Thử", "130000", "NANO9-394", "mét", "0.5", "60000", "0"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// 5.1, 5.3: ra mẫu nhập đúng: gộp khách, đổi mã, mã đã xóa, sửa từ, HDO, đã trả, đơn đặc biệt, phiếu chi, trả hàng.
func TestQT11_5_ChuyenDoi(t *testing.T) {
	f, rep := ConvertInvoices(InvoiceInput{Invoices: readInv(t, smallInvoices()), Cash: smallCash(t), Returns: smallReturns(t),
		Clean: smallClean(t), Catalog: smallCatalog()})
	if len(rep.Problems) > 0 || f == nil {
		t.Fatalf("không phải có chỗ cần xử: %+v", rep.Problems)
	}
	if rep.Done != 6 || rep.Cancelled != 3 || rep.Edited != 2 || rep.Offline != 1 || rep.Merged != 1 || rep.CodesChanged != 3 ||
		rep.Recreated != 1 || rep.Special != 2 || rep.Expenses != 2 || rep.Returns != 1 {
		t.Errorf("báo cáo: %+v", rep)
	}
	by := map[string]legacy.Order{}
	for _, o := range f.Orders {
		by[o.Code] = o
	}
	if len(by) != 9 {
		t.Fatalf("mẫu nhập %d hóa đơn, muốn 9", len(by))
	}
	o := by["HD000101"]
	if o.CustomerCode != "KH000048" || o.Cancelled || o.GoodsTotal != 300000 || o.Discount != 10000 || o.Charges != 20000 ||
		o.Due != 310000 || o.Cash != 100000 || o.Transfer != 50000 || o.Seller != "NV A" || o.PriceList != "Bảng giá chung" ||
		!o.At.Equal(time.Date(2026, 12, 20, 8, 30, 0, 0, legacy.VN)) || len(o.Lines) != 2 {
		t.Errorf("HD000101: %+v", o)
	} else {
		if l := o.Lines[0]; l.ProductCode != "XM-HT-GOP" || l.Unit != "" || l.Qty.Cmp(units.MustDecimal("2")) != 0 || l.UnitPrice != 100000 || l.Amount != 200000 {
			t.Errorf("dòng đổi mã: %+v", l)
		}
		if l := o.Lines[1]; l.ProductCode != "SH-2X4-12-MET" || l.Unit != "" || l.Qty.Cmp(units.MustDecimal("2.5")) != 0 {
			t.Errorf("dòng mã đơn vị (ĐVT theo mã): %+v", l)
		}
	}
	if o := by["HD000102"]; !o.Cancelled || o.CustomerCode != "" {
		t.Errorf("đơn hủy khách đã xóa: %+v", o)
	}
	if by["HD000103"].EditedFrom != "" || by["HD000103.01"].EditedFrom != "HD000103" || by["HD000103.02"].EditedFrom != "HD000103.01" {
		t.Errorf("sửa từ: %q %q %q", by["HD000103"].EditedFrom, by["HD000103.01"].EditedFrom, by["HD000103.02"].EditedFrom)
	}
	if l := by["HD000103.02"].Lines[0]; l.ProductCode != "NANO9-394-CU" || l.Unit != "" {
		t.Errorf("mã cũ của hàng giữ nguyên: %+v", l)
	}
	o = by["HDO1766540000123_1766540000"]
	if !o.At.Equal(time.Date(2026, 12, 22, 12, 0, 0, 0, legacy.VN)) || o.Cash != 55000 || len(o.Lines) != 2 ||
		o.Lines[0].ProductCode != "OLD1-CU" || o.Lines[0].Discount != 5000 || o.Lines[0].UnitPrice != 50000 || o.Lines[1].ProductCode != "OLD1-CU" {
		t.Errorf("HDO: %+v", o)
	}
	if by["HD000110"].CustomerCode != "KH000010" || by["HD000110"].Cash != 40000 || by["HD000111"].CustomerCode != "" || by["HD000111"].Cash != 120000 {
		t.Errorf("đơn đặc biệt: %+v / %+v", by["HD000110"], by["HD000111"])
	}
	if o := by["HD000112"]; o.CustomerCode != "KH000375" || o.Cash != 0 || o.Transfer != 100000 {
		t.Errorf("khách GIỮ, trả chuyển khoản: %+v", o)
	}
	if len(f.Expenses) != 2 || f.Expenses[0].Code != "CTM000001" || f.Expenses[0].Category != "Xăng/Dầu" || f.Expenses[0].Amount != 200000 ||
		f.Expenses[1].Category != "Tiền trả NCC" || f.Expenses[1].Amount != 1000000 {
		t.Errorf("phiếu chi (bỏ phiếu thu, dòng không mã, phiếu trùng ở hai file): %+v", f.Expenses)
	}
	if len(f.Returns) != 2 || f.Returns[0].Code != "TH000001" || f.Returns[0].CustomerCode != "KH000048" || f.Returns[0].ProductCode != "XM-HT-GOP" ||
		f.Returns[0].Amount != 100000 || f.Returns[1].Amount != 30000 {
		t.Errorf("trả hàng: %+v", f.Returns)
	}
	if len(f.Costs) != 1 || f.Costs[0].ProductCode != "SH-2X4-12" || f.Costs[0].Cost != 50000 {
		t.Errorf("giá vốn đầu kỳ: %+v", f.Costs)
	}
	// Mẫu nhập đọc lại được bằng legacy.Parse, không lỗi dòng.
	var buf bytes.Buffer
	if err := legacy.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	if _, errs, err := legacy.Parse(bytes.NewReader(buf.Bytes())); err != nil || len(errs) > 0 {
		t.Errorf("đọc lại mẫu nhập: %v %v", err, errs)
	}
}

// 5.2, 5.4: còn chỗ chưa xử thì không ra mẫu nhập; báo cáo ghi mã, không ghi tên, số điện thoại khách.
func TestQT11_5_ChoChuaXu(t *testing.T) {
	rows := append(smallInvoices(),
		inv("HD000120", "24/12/2026 08:00:00", "KH000010", "100000", "0", "0", "100000", "100000", "0", "Hoàn thành", "KHONG-CO", "cái", "1", "100000", "0", "100000"),
		inv("HD000121", "24/12/2026 08:10:00", "{DEL}KH000098", "100000", "0", "0", "100000", "100000", "0", "Hoàn thành", "SH-2X4-12", "cây", "1", "100000", "0", "100000"),
		inv("HD000122", "24/12/2026 08:20:00", "", "100000", "0", "0", "100000", "0", "0", "Hoàn thành", "SH-2X4-12", "cây", "1", "100000", "0", "100000"),
		inv("HD000123", "24/12/2026 08:30:00", "KH000010", "100000", "0", "0", "100000", "100000", "0", "Đang xử lý", "SH-2X4-12", "cây", "1", "100000", "0", "100000"),
		inv("HD000124", "24/12/2026 08:40:00", "KH000010", "100000", "0", "0", "100000", "100000", "0", "Hoàn thành", "SH-2X4-12", "tấm", "1", "100000", "0", "100000"),
		inv("HD000125", "24/12/2026 08:50:00", "KH000010", "150000", "0", "0", "150000", "150000", "0", "Hoàn thành", "SH-2X4-12", "cây", "1", "100000", "0", "100000"),
	)
	f, rep := ConvertInvoices(InvoiceInput{Invoices: readInv(t, rows), Clean: smallClean(t), Catalog: smallCatalog()})
	if f != nil {
		t.Error("còn chỗ chưa xử mà vẫn ra mẫu nhập")
	}
	var got []string
	for _, p := range rep.Problems {
		got = append(got, p.Code+": "+p.Msg)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"HD000120: không có mã hàng KHONG-CO trong danh mục (ghi vào trang Doi ma hang)",
		"HD000121: khách đã xóa trên KiotViet ({DEL}KH000098) ở đơn hoàn thành",
		"HD000122: đơn khách lẻ còn nợ 100.000: ghi cách xử ở trang Don dac biet",
		`HD000123: trạng thái "Đang xử lý" (chỉ nhận Hoàn thành, Đã hủy)`,
		"HD000125: tổng tiền hàng 150.000 khác tổng thành tiền 100.000",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("thiếu %q trong:\n%s", want, all)
		}
	}
	if len(rep.Problems) != 5 {
		t.Errorf("%d chỗ cần xử, muốn 5:\n%s", len(rep.Problems), all)
	}
	// ĐVT khác tên đơn vị của mã (KiotViet đổi tên đơn vị sau khi bán, vd "m" → "mét"): đơn vị theo mã, chỉ lưu ý.
	var warn []string
	for _, p := range rep.Warnings {
		warn = append(warn, p.Code+": "+p.Msg)
	}
	if w := strings.Join(warn, "\n"); !strings.Contains(w, `SH-2X4-12: ĐVT "tấm" khác đơn vị "cây" của mã: lấy đơn vị theo mã (1 dòng)`) {
		t.Errorf("lưu ý ĐVT:\n%s", w)
	}
	var buf bytes.Buffer
	if err := WriteInvoiceReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	text := cellsOf(t, buf.Bytes())
	for _, want := range []string{"Can xu", "HD000120", "Hoàn thành", "Khách gộp"} {
		if !strings.Contains(text, want) {
			t.Errorf("báo cáo thiếu %q", want)
		}
	}
	for _, bad := range []string{"Nguyễn", "0912345678"} {
		if strings.Contains(text, bad) {
			t.Errorf("báo cáo lộ tên, số khách: %q", bad)
		}
	}
}

// Đọc file hóa đơn mẫu ẩn danh (KiotViet 12/12, giờ dạng số Excel): gộp dòng theo mã, đủ cột.
func TestQT11_5_DocHoaDonMau(t *testing.T) {
	fh, err := os.Open("../../docs/du-lieu-mau/DanhSachChiTietHoaDon_KV12122026-154428-680_andanh.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	invs, err := ReadInvoices(fh)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Invoice{}
	for _, v := range invs {
		if _, dup := by[v.Code]; dup {
			t.Fatalf("mã %s hai lần", v.Code)
		}
		if len(v.Lines) == 0 || v.Row < 2 || v.At.IsZero() {
			t.Fatalf("hóa đơn hỏng: %+v", v)
		}
		by[v.Code] = v
	}
	v, ok := by["HD001827"]
	if !ok || v.Customer != "KH000515" || v.Status != StatusInvoiceDone || v.Goods != 1160000 || v.Due != 1160000 || v.Paid != 1160000 ||
		v.At.Format("02/01/2006 15") != "12/12/2026 15" || len(v.Lines) != 2 {
		t.Fatalf("HD001827: %+v", v)
	}
	if l := v.Lines[0]; l.Product != "VIT-GO-5P" || l.Unit != "Bịch" || l.Qty.Cmp(units.MustDecimal("1")) != 0 || l.Price != 45000 || l.Discount != 5000 || l.Amount != 40000 {
		t.Errorf("dòng 1: %+v", l)
	}
	if l := v.Lines[1]; l.Product != "TON-NK-SV-4D" || l.Qty.Cmp(units.MustDecimal("11.2")) != 0 || l.Amount != 1120000 {
		t.Errorf("dòng 2: %+v", l)
	}
}

// 5.3: khách gộp không nhập vào danh mục khách: file khách KiotViet bỏ dòng KH000374, nợ của KH000374 cộng vào
// KH000048 (để so nợ sau khi nhập khớp); các cột khác giữ nguyên.
func TestQT11_5_3_FileKhachBoKhachGop(t *testing.T) {
	in := [][]string{{"Mã khách hàng", "Tên khách hàng", "Điện thoại", "Nợ cần thu hiện tại"},
		{"KH000048", "Khách A", "0900000048", "100000"}, {"KH000374", "Khách B", "", "50.000"}, {"KH000010", "Khách C", "0900000010", ""}}
	var buf bytes.Buffer
	n, err := MergeCustomerFile(sheet(t, in), &buf, map[string]string{"KH000374": "KH000048"})
	if err != nil || n != 1 {
		t.Fatalf("gộp file khách: %d %v", n, err)
	}
	text := cellsOf(t, buf.Bytes())
	if strings.Contains(text, "KH000374") || !strings.Contains(text, "Khách A\t0900000048") || !strings.Contains(text, "KH000010\tKhách C") {
		t.Errorf("file khách sau gộp:\n%s", text)
	}
	ds, err := ReadCustomerDebts(bytes.NewReader(buf.Bytes()))
	if err != nil || len(ds) != 2 || ds[0].Code != "KH000048" || ds[0].Debt != 150000 || ds[1].Debt != 0 {
		t.Errorf("nợ sau gộp: %+v %v", ds, err)
	}
	if _, err := MergeCustomerFile(sheet(t, in), &buf, map[string]string{"KH000374": "KH000999"}); err == nil || !strings.Contains(err.Error(), "KH000999") {
		t.Errorf("gộp vào mã không có trong file: %v", err)
	}
	if _, err := MergeCustomerFile(sheet(t, in), &buf, map[string]string{"KH000375": "KH000048"}); err == nil || !strings.Contains(err.Error(), "KH000375") {
		t.Errorf("mã gộp không có trong file: %v", err)
	}
}

// File khách sau gộp vẫn nhập được: ô ngày tạo (ô ngày thật của Excel) đọc lại ra đúng ngày.
func TestQT11_5_3_FileKhachGiuNgay(t *testing.T) {
	x := excelize.NewFile()
	for i, h := range []string{ColCustCode, ColCustName, ColCustPhone, ColCustAddress, ColCustCreated, ColCustDebt} {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		x.SetCellStr("Sheet1", c, h)
	}
	x.SetSheetRow("Sheet1", "A2", &[]any{"KH000048", "Khách A", "0900000048", "", time.Date(2026, 7, 17, 9, 30, 0, 0, time.UTC), 100000})
	x.SetSheetRow("Sheet1", "A3", &[]any{"KH000374", "Khách B", "", "", time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC), 50000})
	// Như file thật 30/12: ô ngày, định dạng dd/mm/yyyy hh:mm.
	f := "dd/mm/yyyy hh:mm"
	st, err := x.NewStyle(&excelize.Style{CustomNumFmt: &f})
	if err != nil {
		t.Fatal(err)
	}
	x.SetCellStyle("Sheet1", "E2", "E3", st)
	var src, buf bytes.Buffer
	if err := x.Write(&src); err != nil {
		t.Fatal(err)
	}
	if _, err := MergeCustomerFile(bytes.NewReader(src.Bytes()), &buf, map[string]string{"KH000374": "KH000048"}); err != nil {
		t.Fatal(err)
	}
	rows, err := ReadCustomers(bytes.NewReader(buf.Bytes()))
	if err != nil || len(rows) != 1 || rows[0].CreatedAt.Format("02/01/2006 15:04") != "17/07/2026 09:30" || rows[0].Phone != "0900000048" {
		t.Errorf("đọc lại file khách: %+v %v", rows, err)
	}
}
