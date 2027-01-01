package sales_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 1 của specs/004-giao-hang phía máy chủ: ô giao trên nháp (FR-201–203, FR-207) [GH-01, GH-03, GH-08].
// Từ 0.6.0 nháp có giao Lưu đơn đặt (specs/005-don-dat FR-301): các test lưu đơn giao dùng f.book (thay Hoàn thành).
// f.now = 18/12/2026 9:30; SH-3X6-12 giá 209.000 đ/cây.

// book lưu nháp draftID thành đơn đặt (005 câu chuyện 1), khách trả trước cash.
func (f *fx) book(draftID, cash int64) (*booking.Booking, error) {
	return booking.Book(f.ctx, f.tx, f.staff, f.now, draftID, booking.BookInput{Cash: cash})
}

func (f *fx) custAt(name, phone, addr string) *customers.Customer {
	f.t.Helper()
	if phone == "" {
		// Khách cũ không số (011: khách mới phải có số; khách nhập từ KiotViet có thể không số).
		var id int64
		if err := f.tx.QueryRow(f.ctx, `INSERT INTO customers (code, name, phone, address, created_at, created_by)
			VALUES ('KH' || lpad((900000 + (SELECT count(*) FROM customers))::text, 6, '0'), $1, '', $2, now(), $3) RETURNING id`,
			name, addr, f.owner.ID).Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		c, err := customers.Get(f.ctx, f.tx, id)
		if err != nil {
			f.t.Fatal(err)
		}
		return c
	}
	c, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: name, Phone: phone, Address: addr})
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fx) ship(draftID int64, in sales.ShippingInput) error {
	return sales.SetDraftShipping(f.ctx, f.tx, f.staff, f.now, draftID, in)
}

func (f *fx) mustShip(draftID int64, in sales.ShippingInput) {
	f.t.Helper()
	if err := f.ship(draftID, in); err != nil {
		f.t.Fatalf("ô giao: %v", err)
	}
}

// shipDraft: nháp 1 cây SH-3X6-12 của khách cust (0 = khách lẻ) có ô giao in.
func (f *fx) shipDraft(cust int64, in sales.ShippingInput) *sales.Draft {
	f.t.Helper()
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if cust != 0 {
		if err := f.setCust(d.ID, cust); err != nil {
			f.t.Fatal(err)
		}
	}
	f.mustShip(d.ID, in)
	return f.draft(d.ID)
}

var giao = sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077", Note: "đổ cát trước cổng"}

func TestGH1_1_NhapMoiKhachLay(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	if s := f.draft(d.ID).Shipping; s.Method != "pickup" || s.Address != "" {
		t.Errorf("nháp mới: %+v, muốn Khách lấy, trống", s)
	}
	// Bán tại quầy không đụng ô giao: hóa đơn không có giao, không có chuyến.
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if o.Delivery != nil || f.count(`SELECT count(*) FROM delivery_trips`) != 0 {
		t.Errorf("bán tại quầy mà có giao: %+v", o.Delivery)
	}
}

func TestGH1_2_DienSanTheoLanGiaoGanNhat(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	// Chưa giao lần nào: theo danh bạ.
	d := f.shipDraft(a.ID, sales.ShippingInput{Method: "own"})
	if s := d.Shipping; s.Address != "Ấp 1" || s.Phone != "0900 000 019" {
		t.Errorf("điền theo danh bạ: %+v", s)
	}
	f.mustShip(d.ID, giao)
	if _, err := f.book(d.ID, 209000); err != nil {
		t.Fatal(err)
	}
	// Đơn sau: theo lần giao gần nhất, không theo danh bạ.
	f.now = f.now.Add(time.Hour)
	d2 := f.shipDraft(a.ID, sales.ShippingInput{Method: "outside"})
	if s := d2.Shipping; s.Address != giao.Address || s.Phone != giao.Phone {
		t.Errorf("điền theo lần giao gần nhất: %+v", s)
	}
	// Đã gõ tay thì đổi cách giao không ghi đè; chọn khách sau khi đã chọn Xe nhà cũng điền.
	d3 := f.newDraft(f.staff)
	f.mustShip(d3.ID, sales.ShippingInput{Method: "own", Phone: "0911"})
	f.mustShip(d3.ID, sales.ShippingInput{Method: "outside", Phone: "0911"})
	if err := f.setCust(d3.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if s := f.draft(d3.ID).Shipping; s.Phone != "0911" || s.Address != "" {
		t.Errorf("đã gõ số mà vẫn bị điền đè: %+v", s)
	}
	d4 := f.newDraft(f.staff)
	f.mustShip(d4.ID, sales.ShippingInput{Method: "own"})
	if err := f.setCust(d4.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if s := f.draft(d4.ID).Shipping; s.Address != giao.Address {
		t.Errorf("chọn khách sau khi chọn Xe nhà: %+v", s)
	}
}

func TestGH1_2_NgayGiaoMacDinhNgayBan(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	d := f.shipDraft(a.ID, giao)
	b, err := f.book(d.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.ShipDate.Format("02/01/2006"); got != "18/12/2026" {
		t.Errorf("ngày giao mặc định %s, muốn hôm nay 18/12/2026", got)
	}
	// Nháp lùi ngày: ngày giao mặc định là ngày bán đã chọn.
	d2 := f.shipDraft(a.ID, giao)
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d2.ID, day(12, 16)); err != nil {
		t.Fatal(err)
	}
	b2, err := f.book(d2.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	if got := b2.ShipDate.Format("02/01"); got != "16/12" {
		t.Errorf("đơn lùi ngày: ngày giao %s, muốn 16/12", got)
	}
	// Ngày giao trước ngày bán bị chặn; sau ngày bán thì được.
	d3 := f.shipDraft(a.ID, giao)
	in := giao
	in.Date = day(12, 17)
	if err := f.ship(d3.ID, in); err == nil || !strings.Contains(err.Error(), "Ngày giao không được trước ngày bán") {
		t.Errorf("ngày giao trước ngày bán: %v", err)
	}
	in.Date = day(12, 20)
	f.mustShip(d3.ID, in)
	b3, err := f.book(d3.ID, 209000)
	if err != nil || b3.ShipDate.Format("02/01") != "20/12" {
		t.Errorf("ngày giao 20/12: %+v, %v", b3, err)
	}
}

func TestGH1_4_ThieuDiaChiHoacSoDienThoai(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "", "")
	for name, in := range map[string]sales.ShippingInput{
		"thiếu địa chỉ":          {Method: "own", Address: "   ", Phone: "0900 000 077"},
		"thiếu số điện thoại":    {Method: "outside", Address: "Ấp 3", Phone: "  "},
		"thiếu cả hai, xe ngoài": {Method: "outside"},
	} {
		d := f.shipDraft(a.ID, in)
		pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 209000})
		if pv.Blocked != sales.MsgShipMissing {
			t.Errorf("%s: xem trước Blocked = %q", name, pv.Blocked)
		}
		_, err := f.book(d.ID, 209000)
		var ie *sales.InputError
		if !errors.As(err, &ie) || ie.Msg != "Đơn giao cần địa chỉ và số điện thoại người nhận" {
			t.Errorf("%s: Lưu đơn đặt: %v", name, err)
		}
	}
	if f.count(`SELECT count(*) FROM sale_orders`)+f.count(`SELECT count(*) FROM bookings`) != 0 {
		t.Error("đơn thiếu thông tin giao vẫn được lưu")
	}
}

func TestGH1_6_HoanThanhTaoMotChuyen(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	in := giao
	in.Method, in.Carrier, in.CarrierFee = "outside", "Anh Tám · 0900 000 888", i64(60000)
	d := f.shipDraft(a.ID, in)
	if err := sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{
		Charges: []sales.ChargeInput{{Name: "Phụ xe", Amount: 80000}}}); err != nil {
		t.Fatal(err)
	}
	pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 289000})
	if !pv.Book || pv.Blocked != "" || pv.Order.Delivery == nil || pv.Order.Delivery.Address != giao.Address || pv.Order.AmountDue != 289000 {
		t.Errorf("xem trước: book %v, blocked %q, giao %+v, cần trả %d; muốn Lưu đơn đặt, 289.000", pv.Book, pv.Blocked, pv.Order.Delivery, pv.Order.AmountDue)
	}
	if f.count(`SELECT count(*) FROM runs`)+f.count(`SELECT count(*) FROM bookings`) != 0 {
		t.Error("xem trước mà để lại đơn đặt, chuyến")
	}
	b, err := f.book(d.ID, 289000)
	if err != nil {
		t.Fatal(err)
	}
	// FR-207: Xe thu không vào tiền khách cần trả; Phụ xe thì có.
	if b.AmountDue != 289000 {
		t.Errorf("khách cần trả %d, muốn 209.000 + phụ xe 80.000", b.AmountDue)
	}
	if b.Method != "outside" || b.Address != giao.Address || b.Phone != giao.Phone || b.ShipNote != giao.Note {
		t.Fatalf("thông tin giao: %+v", b)
	}
	var step, carrier string
	var fee *int64
	if err := f.tx.QueryRow(f.ctx, `SELECT r.step, r.carrier, r.carrier_fee FROM runs r JOIN parts p ON p.run_id = r.id
		WHERE p.booking_id = $1`, b.ID).Scan(&step, &carrier, &fee); err != nil {
		t.Fatal(err)
	}
	if step != "prep" || carrier != "Anh Tám · 0900 000 888" || fee == nil || *fee != 60000 {
		t.Errorf("chuyến: %s %q %v", step, carrier, fee)
	}
	if f.count(`SELECT count(*) FROM runs`) != 1 || f.count(`SELECT count(*) FROM sale_orders`) != 0 {
		t.Error("phải đúng một chuyến, chưa có hóa đơn")
	}
	// FR-203: sửa danh bạ sau đó không đổi thông tin giao của đơn đặt.
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, a.ID, customers.Input{Name: "Chủ nhà A", Phone: "0999 000 999", Address: "Ấp 9"}); err != nil {
		t.Fatal(err)
	}
	if g, _ := booking.Get(f.ctx, f.tx, b.ID); g.Address != giao.Address || g.Phone != giao.Phone {
		t.Errorf("sửa danh bạ làm đổi giao của đơn đặt: %+v", g)
	}
}

// Thanh toán hỏng (khách lẻ còn nợ) thì không có thông tin giao, không có chuyến.
func TestGH1_6_ThanhToanHongKhongCoChuyen(t *testing.T) {
	f := newFx(t)
	d := f.shipDraft(0, giao)
	if _, err := f.book(d.ID, 100000); err == nil {
		t.Fatal("khách lẻ trả thiếu mà vẫn lưu đơn đặt được")
	}
	if f.count(`SELECT count(*) FROM bookings`)+f.count(`SELECT count(*) FROM parts`)+f.count(`SELECT count(*) FROM runs`) != 0 {
		t.Error("lưu hỏng mà để lại đơn đặt, phần, chuyến")
	}
	// Khách lẻ trả đủ thì đơn giao được (quyết định 11).
	if _, err := f.book(d.ID, 209000); err != nil {
		t.Errorf("khách lẻ trả đủ: %v", err)
	}
}

func TestGH1_8_DoiVeKhachLayGiuO(t *testing.T) {
	f := newFx(t)
	d := f.shipDraft(0, giao)
	back := giao
	back.Method = "pickup"
	f.mustShip(d.ID, back)
	if s := f.draft(d.ID).Shipping; s.Method != "pickup" || s.Address != giao.Address || s.Phone != giao.Phone {
		t.Errorf("đổi về Khách lấy: %+v, muốn giữ các ô", s)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if o.Delivery != nil || f.count(`SELECT count(*) FROM deliveries`) != 0 {
		t.Errorf("Hoàn thành Khách lấy mà lưu giao: %+v", o.Delivery)
	}
}

func TestGH1_OGiaoSai(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	for name, in := range map[string]sales.ShippingInput{
		"cách giao lạ": {Method: "bike"},
		"địa chỉ dài":  {Method: "own", Address: strings.Repeat("a", 301)},
		"Xe thu âm":    {Method: "outside", CarrierFee: i64(-1)},
	} {
		wantInputErr(t, f.ship(d.ID, in), name)
	}
	// Ô giao lưu vào nháp: mỗi lần lưu tăng số lần sửa (xem trước cũ thành cũ).
	rev := f.draft(d.ID).Revision
	f.mustShip(d.ID, giao)
	if f.draft(d.ID).Revision != rev+1 {
		t.Error("lưu ô giao không tăng revision")
	}
}

// Chọn nhầm khách rồi đổi khách: ô giao còn đúng chữ tự điền của khách cũ thì điền lại theo khách mới; đã sửa
// tay thì giữ (tiêu chí 1.2).
func TestGH1_2_DoiKhachDienLai(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	b := f.custAt("Chủ nhà B", "0900 000 020", "Ấp 2")
	d := f.shipDraft(a.ID, sales.ShippingInput{Method: "own"})
	if s := d.Shipping; s.Address != "Ấp 1" {
		t.Fatalf("điền theo A: %+v", s)
	}
	if err := f.setCust(d.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if s := f.draft(d.ID).Shipping; s.Address != "Ấp 2" || s.Phone != "0900 000 020" {
		t.Errorf("đổi sang B: %+v, muốn theo B", s)
	}
	// Sửa tay số điện thoại rồi đổi về A: giữ.
	in := f.draft(d.ID).Shipping
	in.Phone = "0911"
	f.mustShip(d.ID, in)
	if err := f.setCust(d.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if s := f.draft(d.ID).Shipping; s.Phone != "0911" || s.Address != "Ấp 2" {
		t.Errorf("đã sửa tay mà bị điền lại: %+v", s)
	}
	// Bỏ khách: giữ các ô.
	if err := f.setCust(d.ID, 0); err != nil {
		t.Fatal(err)
	}
	if s := f.draft(d.ID).Shipping; s.Phone != "0911" {
		t.Errorf("bỏ khách mà mất ô giao: %+v", s)
	}
}

// specs/008-so-dia-chi-giao câu chuyện 1 tiêu chí 9, 10; FR-803, FR-804, FR-805 [GH-08].
func TestGH8_1_9_DonGiaoVaoSo(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	d := f.shipDraft(a.ID, giao)
	b1, err := f.book(d.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	list, err := delivery.Book(f.ctx, f.tx, a.ID, "")
	if err != nil || len(list) != 2 || list[0].Address != giao.Address || list[0].OrderCode != b1.Code || !list[1].FromCustomer {
		t.Fatalf("sổ sau đơn đặt giao: %+v %v", list, err)
	}
	// Đơn thứ hai cùng địa chỉ (khác hoa thường, khoảng trắng), số khác: không thêm dòng, đổi số, mã đơn.
	f.now = f.now.Add(time.Hour)
	d2 := f.shipDraft(a.ID, sales.ShippingInput{Method: "own", Address: "  ấp 3,  GẦN cầu sắt", Phone: "0900 000 088"})
	b2, err := f.book(d2.ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	list, _ = delivery.Book(f.ctx, f.tx, a.ID, "")
	if len(list) != 2 || list[0].OrderCode != b2.Code || list[0].Phone != "0900 000 088" {
		t.Errorf("sổ sau đơn thứ hai: %+v", list)
	}
	// Thêm địa chỉ mới (chưa dùng): điền sẵn vẫn theo đơn giao gần nhất (FR-805).
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a.ID, "Nhà con gái, ấp Bình Hòa", "0900 000 321"); err != nil {
		t.Fatal(err)
	}
	d3 := f.shipDraft(a.ID, sales.ShippingInput{Method: "own"})
	// Dòng sổ giữ cách viết đã lưu (lần đầu), số theo đơn gần nhất.
	if s := d3.Shipping; s.Address != giao.Address || s.Phone != "0900 000 088" {
		t.Errorf("điền sẵn sau khi thêm địa chỉ: %+v", s)
	}
	// Khách lẻ: không có sổ nào được ghi.
	d4 := f.shipDraft(0, sales.ShippingInput{Method: "own", Address: "Ấp lẻ", Phone: "0900"})
	if _, err := f.book(d4.ID, 209000); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM customer_addresses WHERE addr_key = addr_key('Ấp lẻ')`); n != 0 {
		t.Errorf("khách lẻ ghi vào sổ: %d", n)
	}
}

// Câu chuyện 1 tiêu chí 9: hóa đơn giao (không qua đơn đặt) cũng vào sổ; đơn khách lấy thì không.
func TestGH8_1_9_HoaDonGiaoVaoSo(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà B", "0900 000 020", "")
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := f.setCust(d.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if err := delivery.CreateForOrder(f.ctx, f.tx, f.staff.ID, f.now, o.ID, delivery.Info{Method: "own", Address: "Tổ 5, ấp Vĩnh Lợi", Phone: "0901", Date: f.now}, delivery.AssignInput{}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := delivery.LastUsed(f.ctx, f.tx, a.ID)
	if err != nil || !ok || got.Address != "Tổ 5, ấp Vĩnh Lợi" || got.OrderCode != o.Code {
		t.Errorf("sổ sau hóa đơn giao: %+v %v %v", got, ok, err)
	}
}

// specs/008-so-dia-chi-giao câu chuyện 2 tiêu chí 5: sửa, xóa dòng sổ không đổi đơn đặt đã ghi [GH-08].
func TestGH8_2_5_SuaXoaKhongDoiDon(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	b1, err := f.book(f.shipDraft(a.ID, giao).ID, 209000)
	if err != nil {
		t.Fatal(err)
	}
	list, err := delivery.Book(f.ctx, f.tx, a.ID, "")
	if err != nil || len(list) == 0 || list[0].OrderCode != b1.Code {
		t.Fatalf("sổ: %+v %v", list, err)
	}
	ship := func() (addr, phone string) {
		if err := f.tx.QueryRow(f.ctx, `SELECT ship_address, ship_phone FROM bookings WHERE code = $1`, b1.Code).Scan(&addr, &phone); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := delivery.UpdateAddress(f.ctx, f.tx, f.staff, a.ID, list[0].ID, "Ấp 3, sau cầu sắt", "0900 000 099"); err != nil {
		t.Fatal(err)
	}
	if ad, ph := ship(); ad != giao.Address || ph != giao.Phone {
		t.Errorf("sửa sổ mà đơn đặt đổi: %q %q", ad, ph)
	}
	if err := delivery.DeleteAddress(f.ctx, f.tx, f.staff, a.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if ad, ph := ship(); ad != giao.Address || ph != giao.Phone {
		t.Errorf("xóa sổ mà đơn đặt đổi: %q %q", ad, ph)
	}
}
