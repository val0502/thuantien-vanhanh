package booking_test

import (
	"fmt"
	"errors"
	"math/big"
	"testing"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/catalog"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// draft: nháp 10 cây SH-3X6-12 (giá lẻ 209.000 → 2.090.000) của khách cust (0 = khách lẻ), ô giao ship.
func (f *fx) draft(cust int64, ship sales.ShippingInput) int64 {
	f.t.Helper()
	d, err := sales.NewDraft(f.ctx, f.tx, f.owner, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	p, err := catalog.GetProductByCode(f.ctx, f.tx, "SH-3X6-12")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := sales.AddDraftLine(f.ctx, f.tx, f.owner, f.now, d.ID, sales.DraftLineAdd{ProductID: p.ID, Qty: units.MustDecimal("10")}); err != nil {
		f.t.Fatal(err)
	}
	if cust != 0 {
		if err := sales.SetDraftCustomer(f.ctx, f.tx, f.owner, f.now, d.ID, cust); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := sales.SetDraftShipping(f.ctx, f.tx, f.owner, f.now, d.ID, ship); err != nil {
		f.t.Fatal(err)
	}
	return d.ID
}

func (f *fx) customer() int64 {
	f.t.Helper()
	f.nCust++ // 011: một số một khách, mỗi khách một số giả
	c, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: "Khách đặt", Phone: fmt.Sprintf("0900 000 %03d", 11+f.nCust)})
	if err != nil {
		f.t.Fatal(err)
	}
	return c.ID
}

var xeNha = sales.ShippingInput{Method: "own", Address: "Ấp 3, gần cầu sắt", Phone: "0900 000 077"}

func (f *fx) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// 1.1: nháp có giao (Xe nhà, Xe ngoài, Hẹn lấy) lưu đơn đặt được; Hoàn thành bị chặn. Lấy ngay: ngược lại.
func TestDD1_1_CoGiaoLaDonDat(t *testing.T) {
	f := newFx(t)
	cust := f.customer()
	for _, ship := range []sales.ShippingInput{xeNha, {Method: "outside", Address: "Kênh 7", Phone: "0900", Carrier: "Chú Bảy"}, {Method: "later"}} {
		d := f.draft(cust, ship)
		if _, err := sales.Pay(f.ctx, f.tx, f.owner, f.now, d, sales.Payment{Cash: 2090000}); err == nil {
			t.Errorf("%s: Hoàn thành đơn có giao được; muốn bị chặn", ship.Method)
		} else if ie := (*sales.InputError)(nil); !errors.As(err, &ie) || ie.Msg != sales.MsgMustBook {
			t.Errorf("%s: lỗi %v; muốn %q", ship.Method, err, sales.MsgMustBook)
		}
		if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{}); err != nil {
			t.Errorf("%s: lưu đơn đặt: %v", ship.Method, err)
		}
	}
	d := f.draft(cust, sales.ShippingInput{Method: "pickup"})
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{}); err == nil {
		t.Error("Lấy ngay lưu đơn đặt được; muốn bị chặn")
	}
	if _, err := sales.Pay(f.ctx, f.tx, f.owner, f.now, d, sales.Payment{Cash: 2090000}); err != nil {
		t.Errorf("Lấy ngay Hoàn thành: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM sale_orders`); n != 1 {
		t.Errorf("%d hóa đơn; muốn 1 (chỉ đơn Lấy ngay)", n)
	}
}

// 1.2: dòng, giá lúc đặt, giảm, phụ thu, thông tin giao chép đủ; nháp sang đã thanh toán, nối đơn đặt; đổi bảng
// giá sau đó không đổi giá đơn đặt; lưu hai lần một nháp chỉ ra một đơn đặt.
func TestDD1_2_ChepDuNhap(t *testing.T) {
	f := newFx(t)
	cust := f.customer()
	d := f.draft(cust, sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 077", Note: "đổ trước cổng"})
	if err := sales.UpdateDraftOrder(f.ctx, f.tx, f.owner, f.now, d, sales.DraftOrderEdit{OrderDisc: i64(90000),
		Charges: []sales.ChargeInput{{Name: "Phụ xe", Amount: 50000}}}); err != nil {
		t.Fatal(err)
	}
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	if b.AmountDue != 2090000-90000+50000 || b.Method != "own" || b.Address != "Ấp 3" || b.ShipNote != "đổ trước cổng" ||
		len(b.Lines) != 1 || b.Lines[0].UnitPrice != 209000 || b.Lines[0].Qty.RatString() != "10" || b.Status != "open" {
		t.Fatalf("đơn đặt: %+v", b)
	}
	if b.CustomerID == nil || *b.CustomerID != cust || b.CustomerCode == "" {
		t.Errorf("khách: %v %q", b.CustomerID, b.CustomerCode)
	}
	if n := f.count(`SELECT count(*) FROM booking_charges WHERE booking_id = $1 AND name = 'Phụ xe' AND amount = 50000`, b.ID); n != 1 {
		t.Errorf("phụ thu: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM sale_drafts WHERE id = $1 AND status = 'paid' AND booking_id = $2`, d, b.ID); n != 1 {
		t.Error("nháp chưa sang đã thanh toán, nối đơn đặt")
	}
	f.tx.Exec(f.ctx, `UPDATE price_list_items SET price = 250000 WHERE product_id = (SELECT id FROM products WHERE code = 'SH-3X6-12')`)
	again, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{})
	if err != nil || again.ID != b.ID {
		t.Fatalf("lưu lần hai: %v, %v; muốn đúng đơn đặt cũ", again, err)
	}
	if got, _ := booking.Get(f.ctx, f.tx, b.ID); got.Lines[0].UnitPrice != 209000 {
		t.Errorf("giá đơn đặt đổi theo bảng giá: %d", got.Lines[0].UnitPrice)
	}
	if n := f.count(`SELECT count(*) FROM bookings`); n != 1 {
		t.Errorf("%d đơn đặt; muốn 1", n)
	}
	if err := booking.CheckBalance(f.ctx, f.tx, b.ID); err != nil {
		t.Error(err)
	}
}

// 1.3: trả trước tiền mặt + chuyển khoản → hai phiếu thu đơn đặt (mã TN); tiền mặt đưa dư thì chỉ ghi phần cần.
func TestDD1_3_TraTruoc(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), xeNha)
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 500000, Transfer: 1000000})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM booking_payments WHERE booking_id = $1 AND kind = 'in' AND code ~ '^TN'
		AND ((method = 'cash' AND amount = 500000) OR (method = 'transfer' AND amount = 1000000))`, b.ID); n != 2 {
		t.Errorf("phiếu thu đơn đặt: %d; muốn 2", n)
	}
	d2 := f.draft(f.customer(), xeNha)
	b2, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d2, booking.BookInput{Cash: 3000000})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT COALESCE(sum(amount), 0) FROM booking_payments WHERE booking_id = $1`, b2.ID); n != 2090000 {
		t.Errorf("đưa 3.000.000 cho đơn 2.090.000: ghi %d; muốn 2.090.000", n)
	}
	d3 := f.draft(f.customer(), xeNha)
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d3, booking.BookInput{Transfer: 2090001}); err == nil {
		t.Error("chuyển khoản quá tổng tiền mà được")
	}
}

// 1.4: khách lẻ trả thiếu không lưu được; trả đủ thì được.
func TestDD1_4_KhachLePhaiTraDu(t *testing.T) {
	f := newFx(t)
	d := f.draft(0, xeNha)
	_, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 2089999})
	if ie := (*booking.InputError)(nil); !errors.As(err, &ie) || ie.Msg != booking.MsgRetailPrepay {
		t.Fatalf("khách lẻ trả thiếu 1 đồng: %v; muốn %q", err, booking.MsgRetailPrepay)
	}
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 2090000}); err != nil {
		t.Errorf("khách lẻ trả đủ: %v", err)
	}
}

// 1.5: nháp đã chọn xe + tài xế → một chuyến chờ chứa phần giao; không chọn ai → phần ở cột Đơn đặt, không chuyến.
func TestDD1_5_ChonNguoiLucBanTaoChuyen(t *testing.T) {
	f := newFx(t)
	car, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: "67C-678.90", Name: "Xe ba gác", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	tai, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Tài", Active: true})
	hau, _ := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: "Hậu", Active: true})
	ship := xeNha
	ship.VehicleID, ship.DriverID, ship.Helpers = &car.ID, &tai.ID, []int64{hau.ID}
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), ship), booking.BookInput{})
	if err != nil {
		t.Fatal(err)
	}
	ps, _ := booking.Parts(f.ctx, f.tx, b.ID)
	if len(ps) != 1 || ps[0].Col != booking.ColPrep || ps[0].RunID == nil || ps[0].Ready {
		t.Fatalf("phần: %+v; muốn một phần Soạn hàng, chưa soạn xong, trên chuyến", ps)
	}
	if n := f.count(`SELECT count(*) FROM runs r WHERE r.id = $1 AND r.step = 'prep' AND r.method = 'own' AND r.vehicle_id = $2
		AND r.driver_id = $3 AND EXISTS (SELECT 1 FROM run_helpers h WHERE h.run_id = r.id AND h.courier_id = $4)`,
		*ps[0].RunID, car.ID, tai.ID, hau.ID); n != 1 {
		t.Error("chuyến không đúng xe, tài xế, phụ")
	}
	b2, _ := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), xeNha), booking.BookInput{})
	ps2, _ := booking.Parts(f.ctx, f.tx, b2.ID)
	if len(ps2) != 1 || ps2[0].Col != booking.ColOrder || ps2[0].RunID != nil || ps2[0].Qty[b2.Lines[0].ID].RatString() != "10" {
		t.Fatalf("không chọn người: %+v; muốn một phần ở Đơn đặt đủ 10 cây", ps2)
	}
	if n := f.count(`SELECT count(*) FROM runs`); n != 1 {
		t.Errorf("%d chuyến; muốn 1", n)
	}
	hk, _ := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(f.customer(), sales.ShippingInput{Method: "later", VehicleID: &car.ID}), booking.BookInput{})
	if ps3, _ := booking.Parts(f.ctx, f.tx, hk.ID); len(ps3) != 1 || ps3[0].RunID != nil {
		t.Errorf("hẹn lấy mà lên chuyến: %+v", ps3)
	}
}

// 1.7: lưu đơn đặt không đổi nợ khách (nợ chỉ tính hóa đơn phần).
func TestDD1_7_KhongDoiNoKhach(t *testing.T) {
	f := newFx(t)
	cust := f.customer()
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(cust, xeNha), booking.BookInput{}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT COALESCE(sum(b.debt), 0) FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id WHERE o.customer_id = $1`, cust); n != 0 {
		t.Errorf("nợ khách %d; muốn 0", n)
	}
}

func i64(v int64) *int64 { return &v }

var _ = big.NewRat

// Xem trước nháp có giao (tiêu chí 1.1, 1.4): khung như hóa đơn, có khối giao, nút là Lưu đơn đặt; khách lẻ trả
// thiếu thì báo ngay ở xem trước. Nháp đã lưu đơn đặt: xem trước, Thanh toán trả lại đơn đặt đó, không lập gì.
func TestDD1_XemTruocVaBamLai(t *testing.T) {
	f := newFx(t)
	cust := f.customer()
	d := f.draft(cust, sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 077"})
	pv, err := sales.PreviewPay(f.ctx, f.tx, f.owner, f.now, d, sales.Payment{Cash: 500000})
	if err != nil {
		t.Fatal(err)
	}
	if !pv.Book || pv.Blocked != "" || pv.Order.Delivery == nil || pv.Order.Delivery.Address != "Ấp 3" || pv.Order.Delivery.Method != "own" {
		t.Errorf("xem trước đơn đặt: book %v, blocked %q, giao %+v", pv.Book, pv.Blocked, pv.Order.Delivery)
	}
	if n := f.count(`SELECT count(*) FROM deliveries`) + f.count(`SELECT count(*) FROM bookings`); n != 0 {
		t.Errorf("xem trước mà để lại %d dòng", n)
	}
	later := f.draft(cust, sales.ShippingInput{Method: "later"})
	if pv, _ := sales.PreviewPay(f.ctx, f.tx, f.owner, f.now, later, sales.Payment{}); !pv.Book || pv.Order.Delivery == nil || pv.Order.Delivery.Method != "pickup" {
		t.Errorf("xem trước hẹn lấy: %+v", pv)
	}
	retail := f.draft(0, sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 077"})
	if pv, _ := sales.PreviewPay(f.ctx, f.tx, f.owner, f.now, retail, sales.Payment{Cash: 1000}); pv.Blocked != booking.MsgRetailPrepay {
		t.Errorf("khách lẻ trả thiếu: blocked %q", pv.Blocked)
	}
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 500000})
	if err != nil {
		t.Fatal(err)
	}
	if pv, err := sales.PreviewPay(f.ctx, f.tx, f.owner, f.now, d, sales.Payment{}); err != nil || pv.PaidBookingID != b.ID {
		t.Errorf("xem trước nháp đã lưu: %+v, %v; muốn đơn đặt %d", pv, err, b.ID)
	}
	if _, err := sales.Pay(f.ctx, f.tx, f.owner, f.now, d, sales.Payment{}); !errors.Is(err, sales.ErrDraftBooked) {
		t.Errorf("Thanh toán nháp đã lưu đơn đặt: %v", err)
	}
}

// Khung xem trước đã hiện số khác lúc lưu (qua nửa đêm, đổi làm tròn): như Hoàn thành, không lưu (003 tiêu chí 3.10).
func TestDD1_XemTruocCu(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), sales.ShippingInput{Method: "own", Address: "Ấp 3", Phone: "0900 000 077"})
	due := int64(1)
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{AmountDue: &due}); !errors.Is(err, sales.ErrDraftChanged) {
		t.Errorf("số khác xem trước: %v", err)
	}
	if _, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Day: "2000-01-01"}); !errors.Is(err, sales.ErrDraftChanged) {
		t.Errorf("ngày khác xem trước: %v", err)
	}
	if f.count(`SELECT count(*) FROM bookings`) != 0 {
		t.Error("xem trước cũ mà vẫn lưu")
	}
}

// Số chuyến tăng theo ngày lập chuyến giờ Việt Nam (data-model runs.no), máy chủ chạy giờ UTC cũng vậy; màu xoay 1..5.
func TestDD1_5_SoChuyenTheoNgayVietNam(t *testing.T) {
	f := newFx(t)
	v := f.id(`INSERT INTO vehicles (plate, name, active) VALUES ('67C-999.99', 'Xe thử', true) RETURNING id`)
	crew := xeNha
	crew.VehicleID = &v
	f.now = time.Date(2026, 12, 24, 17, 30, 0, 0, time.UTC) // 0 giờ 30 ngày 25/12 giờ Việt Nam
	var days []string
	for i := 0; i < 2; i++ {
		b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, f.draft(0, crew), booking.BookInput{Cash: 2090000})
		if err != nil {
			t.Fatal(err)
		}
		var day string
		var no, color int
		if err := f.tx.QueryRow(f.ctx, `SELECT r.run_date::text, r.no, r.color FROM runs r JOIN parts p ON p.run_id = r.id
			WHERE p.booking_id = $1`, b.ID).Scan(&day, &no, &color); err != nil {
			t.Fatal(err)
		}
		if no != i+1 || color != i+1 {
			t.Errorf("chuyến %d: số %d màu %d", i+1, no, color)
		}
		days = append(days, day)
	}
	if days[0] != "2026-12-25" || days[1] != "2026-12-25" {
		t.Errorf("ngày chuyến %v, muốn 2026-12-25 (giờ Việt Nam)", days)
	}
}
