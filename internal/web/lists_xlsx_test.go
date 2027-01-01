package web

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/purchasing"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// specs/010-bao-cao câu chuyện 6.1 [QT-05]: Đơn bán lọc "tháng 12, người bán chu" có 230 đơn (trang hiện 50) → file
// don-ban-<ngày>.xlsx đúng 230 dòng, cột như đang hiện; tiền là số.
func TestQT10_Web_XuatExcel_DonBan(t *testing.T) {
	f := newReportFx(t) // đã có 1 đơn 10/12 của chu
	ctx, u := context.Background(), chuUser(t, f.s)
	p := int64(50000)
	for i := 0; i < 229; i++ {
		if _, err := sales.Create(ctx, f.s.DB, u, time.Date(2026, 12, 1+i%19, 8, i%60, 0, 0, vnZone), sales.OrderInput{Cash: p,
			Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: &p}}}); err != nil {
			t.Fatal(err)
		}
	}
	q := "time=month&seller=chu&kind=sale"
	_, body := get(f.owner, "/sales?"+q, nil)
	if n := strings.Count(body, `data-xem="sale-`); n != 50 {
		t.Fatalf("trang hiện %d đơn, muốn 50", n)
	}
	mustHave(t, "nút xuất", body, "Xuất Excel", "format=xlsx")
	name, rows, _ := readXLSX(t, f.owner, "/sales?"+q+"&page=2&format=xlsx")
	h := headerAt(rows, "Mã đơn")
	if name != "don-ban-2026-12-20.xlsx" || h < 0 {
		t.Fatalf("tên %q, dòng: %q", name, rows[:min(len(rows), 4)])
	}
	if got := strings.Join(rows[h], "|"); got != "Mã đơn|Lúc|Mã khách|Khách|Người bán|Hàng|Khách cần trả|Đã trả|Còn nợ|Ghi chú" {
		t.Errorf("tiêu đề %q", got)
	}
	if n := len(rows) - h - 1; n != 230 {
		t.Errorf("file %d dòng, muốn 230", n)
	}
	if !strings.Contains(strings.Join(flat(rows), "|"), "|Khách lẻ|chu|") || !strings.Contains(strings.Join(flat(rows), "|"), "|1000000|1000000|") {
		t.Errorf("dòng đơn 10/12: %q", rows[h+1:h+3])
	}
}

// xlsxCase: một danh sách có "Xuất Excel" (câu chuyện 6.5): file số dòng bằng danh sách cùng lọc, tiêu đề cột đúng.
type xlsxCase struct {
	path, file, header string
	rows               int
}

func checkXLSX(t *testing.T, c *client, cases []xlsxCase) {
	t.Helper()
	for _, x := range cases {
		code, body := get(c, x.path, nil)
		if code != 200 || !strings.Contains(body, "Xuất Excel") || !strings.Contains(body, "format=xlsx") {
			t.Errorf("%s: %d, thiếu nút Xuất Excel", x.path, code)
			continue
		}
		sep := "?"
		if strings.Contains(x.path, "?") {
			sep = "&"
		}
		name, rows, _ := readXLSX(t, c, x.path+sep+"format=xlsx")
		first, _, _ := strings.Cut(x.header, "|")
		h := headerAt(rows, first)
		if !strings.HasPrefix(name, x.file+"-") || h < 0 {
			t.Errorf("%s: tên %q, dòng %q", x.path, name, rows)
			continue
		}
		if got := strings.Join(rows[h], "|"); got != x.header {
			t.Errorf("%s: tiêu đề %q, muốn %q", x.path, got, x.header)
		}
		if n := len(rows) - h - 1; n != x.rows {
			t.Errorf("%s: %d dòng, muốn %d", x.path, n, x.rows)
		}
	}
}

// Câu chuyện 6.5: Khách hàng, Thầu (lọc theo ô tìm, chỉ khách còn nợ).
func TestQT10_Web_XuatExcel_KhachThau(t *testing.T) {
	f := newReportFx(t)
	ctx, u := context.Background(), chuUser(t, f.s)
	for i, in := range []customers.Input{{Name: "Khach mot", Phone: "0900000201"}, {Name: "Khach hai", Phone: "0900000202"},
		{Name: "Thau ba", Phone: "0900000203", IsContractor: true}} {
		if _, err := customers.Create(ctx, f.s.DB, u, time.Date(2026, 12, 1+i, 8, 0, 0, 0, vnZone), in); err != nil {
			t.Fatal(err)
		}
	}
	checkXLSX(t, f.owner, []xlsxCase{
		{"/customers", "khach-hang", "Mã|Tên|Thầu|Điện thoại|Địa chỉ|Số đơn|Mua gần nhất|Còn nợ", 3},
		{"/customers?q=khach", "khach-hang", "Mã|Tên|Thầu|Điện thoại|Địa chỉ|Số đơn|Mua gần nhất|Còn nợ", 2},
		{"/customers?no=1", "khach-hang", "Mã|Tên|Thầu|Điện thoại|Địa chỉ|Số đơn|Mua gần nhất|Còn nợ", 0},
		{"/contractors", "thau", "Mã|Tên|Điện thoại|Đơn đã dẫn|Nợ của khách đã dẫn|Tự nợ (kêu đồ)", 1},
	})
}

// Câu chuyện 6.5: Đơn còn nợ, Nhà cung cấp, Phiếu nhập (lọc trạng thái trả).
func TestQT10_Web_XuatExcel_NoNhapHang(t *testing.T) {
	f := newReportFx(t)
	ctx, u := context.Background(), chuUser(t, f.s)
	p := int64(100000)
	k, err := customers.Create(ctx, f.s.DB, u, time.Date(2026, 12, 1, 7, 0, 0, 0, vnZone), customers.Input{Name: "Khach no", Phone: "0900000301"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // 2 đơn còn nợ
		if _, err := sales.Create(ctx, f.s.DB, u, time.Date(2026, 12, 12+i, 8, 0, 0, 0, vnZone), sales.OrderInput{CustomerID: k.ID,
			Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: &p}}}); err != nil {
			t.Fatal(err)
		}
	}
	sup, err := purchasing.CreateSupplier(ctx, f.s.DB, u, time.Date(2026, 12, 1, 8, 0, 0, 0, vnZone), purchasing.SupplierInput{Name: "NCC mot"})
	if err != nil {
		t.Fatal(err)
	}
	for i, pay := range []int64{0, 500000, 1000000} {
		if _, err := purchasing.CreatePurchase(ctx, f.s.DB, u, time.Date(2026, 12, 2+i, 8, 0, 0, 0, vnZone), purchasing.Input{
			SupplierID: sup.ID, ReceivedOn: time.Date(2026, 12, 2+i, 0, 0, 0, 0, vnZone), FreightMode: purchasing.FreightTotal,
			Lines: []purchasing.LineInput{{ProductID: f.pa, Qty: big.NewRat(10, 1), Amount: 1000000}}, PayNow: pay, PayMethod: "cash"}); err != nil {
			t.Fatal(err)
		}
	}
	checkXLSX(t, f.owner, []xlsxCase{
		{"/sales/debts", "don-con-no", "Mã đơn|Ngày|Người bán|Khách cần trả|Đã trả|Còn nợ", 2 + 1},
		{"/suppliers", "nha-cung-cap", "Mã|Tên|Điện thoại|Số phiếu nhập|Phiếu chưa trả hết|Đang nợ", 1},
		{"/purchases", "phieu-nhap", "Mã|Ngày|Nhà cung cấp|Tiền hàng|Tiền xe|Đã trả|Còn nợ|Trạng thái", 3},
		{"/purchases?status=owe", "phieu-nhap", "Mã|Ngày|Nhà cung cấp|Tiền hàng|Tiền xe|Đã trả|Còn nợ|Trạng thái", 2},
	})
}

// Câu chuyện 6.5: Chờ giao (gồm đơn đặt đang mở), Kiểm kho, Công nợ (hai tab), Nhân viên, Sổ quỹ.
func TestQT10_Web_XuatExcel_ConLai(t *testing.T) {
	f := newReportFx(t)
	ctx, u, now := context.Background(), chuUser(t, f.s), f.s.Now()
	k, err := customers.Create(ctx, f.s.DB, u, now, customers.Input{Name: "Khach dat", Phone: "0900000401"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DB.Exec(ctx, `UPDATE price_list_items SET price = 100000 WHERE product_id = $1 AND product_unit_id IS NULL
		AND price_list_id = (SELECT id FROM price_lists WHERE code = 'retail')`, f.pa); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DB.Exec(ctx, `INSERT INTO price_list_items (price_list_id, product_id, price)
		SELECT id, $1, 100000 FROM price_lists WHERE code = 'retail' ON CONFLICT DO NOTHING`, f.pa); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // 2 đơn đặt đang mở: 2 thẻ ở cột Đơn đặt
		d, err := sales.NewDraft(ctx, f.s.DB, u, now)
		if err == nil {
			_, err = sales.AddDraftLine(ctx, f.s.DB, u, now, d.ID, sales.DraftLineAdd{ProductID: f.pa, Qty: units.MustDecimal("2")})
		}
		if err == nil {
			err = sales.SetDraftCustomer(ctx, f.s.DB, u, now, d.ID, k.ID)
		}
		if err == nil {
			err = sales.SetDraftShipping(ctx, f.s.DB, u, now, d.ID, sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 401"})
		}
		if err == nil {
			_, err = booking.Book(ctx, f.s.DB, u, now, d.ID, booking.BookInput{})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var staffN int
	if err := f.s.DB.QueryRow(ctx, `SELECT count(*) FROM employees WHERE left_on IS NULL`).Scan(&staffN); err != nil {
		t.Fatal(err)
	}
	checkXLSX(t, f.owner, []xlsxCase{
		{"/deliveries", "cho-giao", "Cột|Mã đơn đặt|Phần|Khách|Hàng|Cách giao|Ngày giao|Địa chỉ|Còn nợ|Ghi chú", 2},
		{"/counts", "kiem-kho", "Mã|Ngày|Kiểm|Số hàng|Người kiểm|Trạng thái", 0},
		{"/debts", "cong-no-khach", "Mã|Khách|Điện thoại|Số đơn nợ|Tổng nợ|Đơn cũ nhất|Ngày đơn cũ nhất|Số ngày", 0 + 1},
		{"/debts?tab=suppliers", "cong-no-nha-cung-cap", "Mã|Nhà cung cấp|Phiếu nhập còn nợ|Tổng nợ|Phiếu cũ nhất|Ngày phiếu cũ nhất|Số ngày", 0 + 1},
		{"/staff", "nhan-vien", "Mã|Họ tên|Chức vụ|Điện thoại|Vào làm|Tài khoản", staffN},
		// Sổ quỹ tiền mặt 10/12–11/12: thu đơn 1.000.000, chi xăng 150.000, dòng Cộng.
		{"/cash?fund=cash&from=2026-12-10&to=2026-12-11", "so-quy", "Lúc|Phiếu|Loại|Nội dung|Người|Thu|Chi|Tồn quỹ", 2 + 1},
	})
	// Thu ngân xem két hôm nay: xuất được két hôm nay; ngày khác thì không (cùng quyền với trang).
	if code, _ := get(f.cashier, "/cash?fund=cash&from=2026-12-10&to=2026-12-10&format=xlsx", nil); code == 200 {
		t.Error("thu ngân xuất được sổ quỹ ngày khác")
	}
}

// Review 010 [QT-05]: Đơn bán quá giới hạn dòng bị chặn trước khi nạp: không lần tìm nào đọc đủ mọi đơn khớp lọc.
func TestQT10_Web_XuatExcel_DonBan_QuaNhieuChanSom(t *testing.T) {
	f := newReportFx(t) // đã có 1 đơn 10/12 của chu
	ctx, u := context.Background(), chuUser(t, f.s)
	p := int64(50000)
	for i := 0; i < 2; i++ {
		if _, err := sales.Create(ctx, f.s.DB, u, time.Date(2026, 12, 2+i, 8, 0, 0, 0, vnZone), sales.OrderInput{Cash: p,
			Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: &p}}}); err != nil {
			t.Fatal(err)
		}
	}
	oldMax, oldSearch := exportMax, searchDocs
	t.Cleanup(func() { exportMax, searchDocs = oldMax, oldSearch })
	exportMax = 2
	most := 0
	searchDocs = func(ctx context.Context, c db.Conn, q sales.DocQuery, now time.Time) (*sales.DocList, error) {
		l, err := oldSearch(ctx, c, q, now)
		if err == nil {
			most = max(most, len(l.Rows))
		}
		return l, err
	}
	code, body := get(f.owner, "/sales?time=month&seller=chu&kind=sale&format=xlsx", nil)
	if code != 422 || !strings.Contains(body, tooManyRows) {
		t.Fatalf("%d %q, muốn 422 kèm câu báo", code, body)
	}
	if most > exportMax {
		t.Errorf("đã nạp %d đơn trước khi chặn, muốn không quá %d", most, exportMax)
	}
}
