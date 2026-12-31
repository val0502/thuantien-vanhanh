package customers_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/config"
	"thuantien/internal/customers"
	"thuantien/internal/kiotviet"
)

// Câu chuyện 6 của specs/003-khach-hang: nhập danh sách khách KiotViet một lần (quyết định 12; research R2,
// R11) [KH-01]. Kiểm hết rồi ghi tất cả trong một giao dịch, hoặc không ghi gì.

var ictZone = time.FixedZone("ICT", 7*3600)

func (f *fx) countCustomers() int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM customers`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fx) counter() int64 {
	f.t.Helper()
	var n int64
	if err := f.tx.QueryRow(f.ctx, `SELECT last FROM doc_counters WHERE prefix = 'KH'`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func importErrs(err error) string {
	var ie *customers.ImportError
	if !errors.As(err, &ie) {
		return ""
	}
	var s []string
	for _, r := range ie.Rows {
		s = append(s, r.Error())
	}
	return strings.Join(s, " | ")
}

func TestKH6_1_NhapCaFile(t *testing.T) {
	f := newFx(t)
	created := time.Date(2026, 7, 22, 8, 5, 0, 0, ictZone)
	n, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000007", Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1", CreatedAt: created},
		{Line: 3, Code: "0912345678", Name: "Chủ nhà B"}, // 6.4: mã là số điện thoại, giữ nguyên
		{Line: 4, Code: "KH000540", Name: "Chủ nhà C"},
	})
	if err != nil || n != 3 {
		t.Fatalf("nhập: %d, %v", n, err)
	}
	list, err := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: "chu nha", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(list); !strings.Contains(got, "KH000007") || !strings.Contains(got, "0912345678") || !strings.Contains(got, "KH000540") {
		t.Errorf("sau nhập tìm ra %s", got)
	}
	var a *customers.Customer
	for i := range list {
		if list[i].Code == "KH000007" {
			a = &list[i]
		}
	}
	if a == nil || a.Name != "Chủ nhà A" || a.Phone != "0900 000 019" || a.Address != "Ấp 1" || a.IsContractor ||
		!a.CreatedAt.Equal(created) || a.CreatedBy != f.owner.ID {
		t.Errorf("khách KH000007: %+v", a)
	}
	// Ngày tạo trống: lấy lúc nhập.
	for _, c := range list {
		if c.Code == "KH000540" && !c.CreatedAt.Equal(f.now) {
			t.Errorf("ngày tạo trống: %v, muốn lúc nhập %v", c.CreatedAt, f.now)
		}
	}
	// 6.5: khách mới lấy số sau mã KH lớn nhất; mã số điện thoại không tính.
	if c := f.create(f.staff, customers.Input{Name: "Khách mới", Phone: "0915 000 020"}); c.Code != "KH000541" {
		t.Errorf("khách mới sau nhập: %s, muốn KH000541", c.Code)
	}
}

// Bộ đếm không lùi: đã có khách tới KH000600 thì nhập mã nhỏ hơn không kéo bộ đếm về.
func TestKH6_5_BoDemKhongLui(t *testing.T) {
	f := newFx(t)
	f.setCounter(600)
	if _, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{{Line: 2, Code: "KH000540", Name: "A"}}); err != nil {
		t.Fatal(err)
	}
	if c := f.create(f.staff, customers.Input{Name: "B", Phone: "0915 000 021"}); c.Code != "KH000601" {
		t.Errorf("sau nhập: %s, muốn KH000601", c.Code)
	}
}

func TestKH6_2_DongLoiKhongGhiGi(t *testing.T) {
	f := newFx(t)
	before := f.counter()
	_, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000007", Name: "A"},
		{Line: 3, Code: "", Name: "B"},
		{Line: 4, Code: "KH000009", Name: "   "},
		{Line: 5, Code: "KH000007", Name: "C"},
		{Line: 6, Code: "KH000010", Name: strings.Repeat("x", 121)},
		{Line: 7, Code: "KH 011", Name: "D"},
		{Line: 8, Code: "KH000012", Name: "E", CreatedRaw: "hôm qua"},
		{Line: 9, Code: "KH000013", Name: "F", Phone: strings.Repeat("9", 31)},
	})
	want := strings.Join([]string{
		"Dòng 3: thiếu mã khách",
		"Dòng 4: thiếu tên khách",
		"Dòng 5: mã KH000007 trùng dòng 2",
		"Dòng 6: Tên khách dài 121 ký tự, tối đa 120",
		`Dòng 7: mã "KH 011" có khoảng trắng`,
		`Dòng 8: ngày tạo "hôm qua" không đọc được`,
		"Dòng 9: Số điện thoại dài 31 ký tự, tối đa 30",
	}, " | ")
	if got := importErrs(err); got != want {
		t.Errorf("lỗi:\n%s\nmuốn:\n%s", got, want)
	}
	if n := f.countCustomers(); n != 0 || f.counter() != before {
		t.Errorf("có lỗi mà ghi %d khách, bộ đếm %d → %d", n, before, f.counter())
	}
}

func TestKH6_3_MaDaCo(t *testing.T) {
	f := newFx(t)
	old := f.create(f.staff, customers.Input{Name: "Khách đang có", Phone: "0915 000 022"})
	before := f.counter()
	_, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000500", Name: "A"},
		{Line: 3, Code: old.Code, Name: "Ghi đè"},
	})
	if got := importErrs(err); got != "Dòng 3: mã "+old.Code+" đã có trong hệ thống" {
		t.Errorf("mã đã có: %q", got)
	}
	if n := f.countCustomers(); n != 1 || f.counter() != before {
		t.Errorf("mã trùng mà vẫn ghi: %d khách, bộ đếm %d → %d", n, before, f.counter())
	}
	if c, _ := customers.Get(f.ctx, f.tx, old.ID); c.Name != "Khách đang có" {
		t.Errorf("khách đang có bị ghi đè: %q", c.Name)
	}
}

func TestKH6_6_NhanVienKhongNhap(t *testing.T) {
	f := newFx(t)
	_, err := customers.Import(f.ctx, f.tx, f.staff, f.now, []customers.ImportRow{{Line: 2, Code: "KH000001", Name: "A"}})
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) || fe.Perm != auth.PermManageCustomers {
		t.Errorf("nhân viên nhập: %v", err)
	}
	if _, err := customers.Import(f.ctx, f.tx, f.owner, f.now, nil); err == nil || !strings.Contains(err.Error(), "File không có khách nào") {
		t.Errorf("file không có dòng nào: %v", err)
	}
}

// Cả file ẩn danh thật: 542 khách, khách mới là KH000541.
func TestKH6_NhapFileThat(t *testing.T) {
	f := newFx(t)
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(filepath.Join(root, "docs", "du-lieu-mau", "DanhSachKhachHang_KV23122026-150325-473_andanh.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	rows, err := kiotviet.ReadCustomers(in)
	if err != nil {
		t.Fatal(err)
	}
	var ir []customers.ImportRow
	for _, r := range rows {
		ir = append(ir, customers.ImportRow{Line: r.Line, Code: r.Code, Name: r.Name, Phone: r.Phone, Address: r.Address,
			CreatedAt: r.CreatedAt, CreatedRaw: r.CreatedRaw})
	}
	n, err := customers.Import(f.ctx, f.tx, f.owner, f.now, ir)
	if err != nil || n != 542 || f.countCustomers() != 542 {
		t.Fatalf("nhập file thật: %d, %v (%s)", n, err, importErrs(err))
	}
	if c := f.create(f.staff, customers.Input{Name: "Khách mới", Phone: "0915 000 023"}); c.Code != "KH000541" {
		t.Errorf("khách mới: %s", c.Code)
	}
}

// 6.8: mã chỉ khác chữ hoa, chữ thường là trùng (trong file và với mã đang có); khoảng trắng mọi loại báo theo
// dòng (quyết định 21).
func TestKH6_8_HoaThuongVaKhoangTrang(t *testing.T) {
	f := newFx(t)
	old := f.create(f.staff, customers.Input{Name: "Khách đang có", Phone: "0915 000 024"}) // KH000001
	_, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000007", Name: "A"},
		{Line: 3, Code: "kh000007", Name: "B"},
		{Line: 4, Code: "KH\r008", Name: "C"},
		{Line: 5, Code: "KH\u2003009", Name: "D"},
	})
	want := `Dòng 3: mã kh000007 trùng dòng 2 | Dòng 4: mã "KH\r008" có khoảng trắng | Dòng 5: mã "KH\u2003009" có khoảng trắng`
	if got := importErrs(err); got != want {
		t.Errorf("lỗi:\n%s\nmuốn:\n%s", got, want)
	}
	_, err = customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{{Line: 2, Code: strings.ToLower(old.Code), Name: "Ghi đè"}})
	if got := importErrs(err); got != "Dòng 2: mã kh000001 đã có trong hệ thống" {
		t.Errorf("trùng mã đang có khác hoa thường: %q (%v)", got, err)
	}
	if n := f.countCustomers(); n != 1 {
		t.Errorf("có lỗi mà ghi: %d khách", n)
	}
}

// 011 câu chuyện 1, trường hợp biên: nhập khách KiotViet cũng theo luật số (một số một khách, số đúng dạng);
// khách không số vẫn nhập được.
func TestKHG11_NhapKhachTheoLuatSo(t *testing.T) {
	f := newFx(t)
	old := f.create(f.staff, customers.Input{Name: "Khách đang có", Phone: "0900 000 300"})
	_, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000101", Name: "A", Phone: "0900 000 101"},
		{Line: 3, Code: "KH000102", Name: "B", Phone: "0900.000.101"}, // trùng dòng 2
		{Line: 4, Code: "KH000103", Name: "C", Phone: "0999"},        // sai dạng
		{Line: 5, Code: "KH000104", Name: "D", Phone: "0900000101, 0911222333"},
		{Line: 6, Code: "KH000105", Name: "E", Phone: "+84 900 000 300"}, // trùng khách đang có
		{Line: 7, Code: "KH000106", Name: "F"},                          // không số: được
	})
	want := "Dòng 3: số điện thoại trùng dòng 2 | Dòng 4: " + customers.MsgPhoneForm + " | Dòng 5: " + customers.MsgPhoneForm +
		" | Dòng 6: số điện thoại là của " + old.Code
	if got := importErrs(err); got != want {
		t.Errorf("lỗi: %v\n%s\nmuốn:\n%s", err, got, want)
	}
	if n := f.countCustomers(); n != 1 {
		t.Errorf("có lỗi mà vẫn ghi: %d khách", n)
	}
	// File đúng: không số được, +84 lưu dạng 0.
	n, err := customers.Import(f.ctx, f.tx, f.owner, f.now, []customers.ImportRow{
		{Line: 2, Code: "KH000101", Name: "A", Phone: "+84 900 000 101"},
		{Line: 3, Code: "KH000106", Name: "F"},
	})
	if err != nil || n != 2 {
		t.Fatalf("nhập: %d %v", n, err)
	}
	got, _ := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: "0900000101"})
	if len(got) != 1 || got[0].Code != "KH000101" || got[0].Phone != "0900000101" {
		t.Errorf("tìm số: %+v", got)
	}
}
