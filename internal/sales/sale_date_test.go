package sales_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Câu chuyện 9 của specs/003-khach-hang: chọn ngày bán để nhập đơn ngày cũ (quyết định 14–18; FR-108,
// FR-109) [BH-01]. f.now = 18/12/2026 9:30; SH-3X6-12 giá lẻ 209.000 đ/cây.

var ict = time.FixedZone("ICT", 7*3600)

func day(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, ict) }

// sellOn lập nháp 1 cây SH-3X6-12, chọn ngày bán on (zero = không chọn), thanh toán đủ tiền mặt.
func (f *fx) sellOn(actor *auth.User, on time.Time) *sales.Order {
	f.t.Helper()
	d := f.newDraft(actor)
	f.addLine(actor, d.ID, "SH-3X6-12", "cây", "1")
	if !on.IsZero() {
		if err := sales.SetDraftSaleDate(f.ctx, f.tx, actor, f.now, d.ID, on); err != nil {
			f.t.Fatalf("chọn ngày bán %s: %v", on.Format("02/01"), err)
		}
	}
	o, err := f.pay(actor, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		f.t.Fatalf("thanh toán: %v", err)
	}
	return o
}

func (f *fx) docCodes(q sales.DocQuery) string {
	f.t.Helper()
	l, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	var c []string
	for _, r := range l.Rows {
		c = append(c, r.Code)
	}
	return strings.Join(c, ",")
}

func inputMsg(err error) string {
	var ie *sales.InputError
	if errors.As(err, &ie) {
		return ie.Msg
	}
	return ""
}

func TestKH9_2_LuiNgay(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d.ID, day(12, 14)); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).SaleDate; !got.Equal(day(12, 14)) {
		t.Errorf("nháp giữ ngày bán %v, muốn 14/12", got)
	}
	// Xem trước cũng ra ngày đã chọn (khung ghi "Đơn ngày 14/12").
	if pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 209000}); !pv.Order.CreatedAt.Equal(time.Date(2026, 12, 14, 23, 59, 0, 0, ict)) {
		t.Errorf("xem trước ngày bán %v", pv.Order.CreatedAt)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 14, 23, 59, 0, 0, ict); !o.CreatedAt.Equal(want) {
		t.Errorf("ngày bán %v, muốn 14/12 23:59", o.CreatedAt)
	}
	if o.EnteredAt == nil || !o.EnteredAt.Equal(f.now) || !o.Backdated() {
		t.Errorf("lúc nhập %v, lùi ngày %v; muốn giờ thật %v", o.EnteredAt, o.Backdated(), f.now)
	}
	if o.Seller != f.staff.Username {
		t.Errorf("người nhập %q", o.Seller)
	}
	// Tiền thu lúc bán thuộc ngày 14/12: đơn không còn nợ, lọc ngày 14/12 ra đơn, lọc hôm nay không ra.
	if o.Debt != 0 || o.PaidCash != 209000 {
		t.Errorf("tiền mặt %d, nợ %d", o.PaidCash, o.Debt)
	}
	on14 := sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeRange, From: day(12, 14), To: day(12, 14)}
	if got := f.docCodes(on14); got != o.Code {
		t.Errorf("lọc 14/12: %q, muốn %s", got, o.Code)
	}
	if got := f.docCodes(sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeToday}); got != "" {
		t.Errorf("lọc hôm nay ra %q, đơn lùi ngày không thuộc hôm nay", got)
	}
}

// Chọn đúng hôm nay, hoặc không chọn: đơn thường, giờ thật, không tính lùi ngày.
func TestKH9_1_HomNayNhuDonThuong(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d.ID, day(12, 18)); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).SaleDate; !got.IsZero() {
		t.Errorf("chọn hôm nay thì nháp không giữ ngày (để qua đêm vẫn là hôm nay): %v", got)
	}
	for _, o := range []*sales.Order{f.sellOn(f.staff, day(12, 18)), f.sellOn(f.staff, time.Time{})} {
		if !o.CreatedAt.Equal(f.now) || o.EnteredAt != nil || o.Backdated() {
			t.Errorf("%s: ngày bán %v, lúc nhập %v; muốn đơn thường lúc %v", o.Code, o.CreatedAt, o.EnteredAt, f.now)
		}
	}
	// Bỏ ngày đã chọn (zero) thì về hôm nay.
	d2 := f.newDraft(f.staff)
	_ = sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d2.ID, day(12, 10))
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d2.ID, time.Time{}); err != nil || !f.draft(d2.ID).SaleDate.IsZero() {
		t.Errorf("bỏ ngày bán: %v, %v", err, f.draft(d2.ID).SaleDate)
	}
}

func TestKH9_4_GioiHan(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	const msg = "Ngày bán phải từ 18/11/2026 tới hôm nay"
	for _, c := range []struct {
		name string
		on   time.Time
		ok   bool
	}{
		{"ngày mai", day(12, 19), false},
		{"31 ngày trước", day(11, 17), false},
		{"đúng 30 ngày", day(11, 18), true},
		{"hôm qua", day(12, 17), true},
	} {
		err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d.ID, c.on)
		if c.ok && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !c.ok && inputMsg(err) != msg {
			t.Errorf("%s: lỗi %v, muốn %q", c.name, err, msg)
		}
	}
	// Ngày không hợp lệ thì nháp vẫn giữ ngày hợp lệ cuối.
	if got := f.draft(d.ID).SaleDate; !got.Equal(day(12, 17)) {
		t.Errorf("nháp giữ %v, muốn 17/12", got)
	}

	// Chủ đặt 0: không cho lùi, áp dụng ngay, kể cả nháp đã chọn ngày từ trước (kiểm lại lúc thanh toán).
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyBackdateDays, "0"); err != nil {
		t.Fatal(err)
	}
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, f.newDraft(f.staff).ID, day(12, 17)); inputMsg(err) != "Ngày bán phải là hôm nay" {
		t.Errorf("0 ngày: %v", err)
	}
	if _, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000}); inputMsg(err) != "Ngày bán phải là hôm nay" {
		t.Errorf("thanh toán nháp đã chọn hôm qua khi không cho lùi: %v", err)
	}
	if _, err := sales.PreviewPay(f.ctx, f.tx, f.staff, f.now, d.ID, sales.Payment{Cash: 209000}); inputMsg(err) != "Ngày bán phải là hôm nay" {
		t.Errorf("xem trước cũng phải báo: %v", err)
	}
	if got := f.draft(d.ID); got.Status != sales.DraftOpen {
		t.Errorf("bị từ chối mà nháp %s", got.Status)
	}
}

// Nháp chọn ngày đúng biên 30 ngày rồi để qua đêm: lúc thanh toán đã quá 31 ngày, không cho; ngày đã chọn giữ.
func TestKH9_4_QuaDem(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d.ID, day(11, 18)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(24 * time.Hour)
	if _, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000}); inputMsg(err) != "Ngày bán phải từ 19/11/2026 tới hôm nay" {
		t.Errorf("thanh toán qua đêm: %v", err)
	}
	if got := f.draft(d.ID).SaleDate; !got.Equal(day(11, 18)) {
		t.Errorf("nháp giữ %v", got)
	}
	// Nháp chọn hôm qua (17/12), để qua đêm sang 19/12: vẫn là ngày 17/12, không tự thành hôm nay.
	f.now = f.now.Add(-24 * time.Hour)
	d2 := f.newDraft(f.staff)
	f.addLine(f.staff, d2.ID, "SH-3X6-12", "cây", "1")
	_ = sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d2.ID, day(12, 17))
	f.now = f.now.Add(24 * time.Hour)
	o, err := f.pay(f.staff, d2.ID, sales.Payment{Cash: 209000})
	if err != nil || !o.CreatedAt.Equal(time.Date(2026, 12, 17, 23, 59, 0, 0, ict)) {
		t.Errorf("nháp qua đêm: %v, ngày bán %v", err, o)
	}
}

// Mã BH theo thứ tự nhập, không theo ngày bán.
func TestKH9_2_MaTheoThuTuNhap(t *testing.T) {
	f := newFx(t)
	a := f.sellOn(f.staff, time.Time{})
	f.now = f.now.Add(time.Minute)
	b := f.sellOn(f.staff, day(12, 1))
	if b.Code <= a.Code {
		t.Errorf("đơn nhập sau (lùi ngày) %s phải có mã sau %s", b.Code, a.Code)
	}
}

func TestKH9_5_HanTraTheoNgayBan(t *testing.T) {
	f := newFx(t)
	old := f.sellOn(f.staff, day(12, 10)) // 8 ngày trước, quá hạn 7 ngày
	fresh := f.sellOn(f.staff, day(12, 12))
	ret := func(o *sales.Order) error {
		_, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("1")}}, RefundCash: 209000})
		return err
	}
	if err := ret(old); !strings.Contains(inputMsg(err), "quá 7 ngày") {
		t.Errorf("trả đơn bán 10/12 (nhập 18/12) không lý do: %v; muốn báo quá 7 ngày", err)
	}
	if err := ret(fresh); err != nil {
		t.Errorf("trả đơn bán 12/12: %v", err)
	}
}

func TestKH9_6_LocLuiNgay(t *testing.T) {
	f := newFx(t)
	normal := f.sellOn(f.staff, time.Time{})
	back := f.sellOn(f.owner, day(12, 5))
	all := sales.DocQuery{Kind: sales.KindAll, Time: sales.TimeAny}
	if got := f.docCodes(all); !strings.Contains(got, normal.Code) || !strings.Contains(got, back.Code) {
		t.Fatalf("không lọc: %q", got)
	}
	all.Backdated = true
	if got := f.docCodes(all); got != back.Code {
		t.Errorf("lọc lùi ngày: %q, muốn chỉ %s (không nháp, không đơn thường)", got, back.Code)
	}
}
