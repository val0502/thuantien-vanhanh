package sales_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Tiêu chí nghiệm thu câu chuyện 6, trả hàng (spec.md; FR-040–FR-043; research R5; data-model.md sale_returns,
// return_lines; BH-07).

// sh22 là đơn 22 cây SH-3X6-12 giá bán 200.000 (tiêu chí 6.1): khách cần trả 4.400.000 (+ thu khác).
func sh22(f *fx, cash int64, orderDisc *int64, charges ...sales.ChargeInput) *sales.Order {
	f.t.Helper()
	ln := f.line("SH-3X6-12", "cây", "22")
	ln.Price = i64(200000)
	return f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, OrderDisc: orderDisc, Charges: charges, Cash: cash})
}

func (f *fx) ret(actor *auth.User, o *sales.Order, qty string, in sales.ReturnInput) (*sales.Return, error) {
	in.Lines = []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat(qty)}}
	return sales.CreateReturn(f.ctx, f.tx, actor, f.now, o.ID, in)
}

func (f *fx) mustRet(actor *auth.User, o *sales.Order, qty string, in sales.ReturnInput) *sales.Return {
	f.t.Helper()
	r, err := f.ret(actor, o, qty, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *fx) set(key, value string) {
	f.t.Helper()
	if err := settings.Set(f.ctx, f.tx, f.owner, key, value); err != nil {
		f.t.Fatal(err)
	}
}

// 6.1: chủ trả 5/22 cây → TR000001 gắn đơn gốc, 1.000.000, còn trả được 17; nhật ký có phiếu trả.
func TestUS6_AC1_TraMotPhan(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	r := f.mustRet(f.owner, o, "5", sales.ReturnInput{})
	if r.Code != "TR000001" || r.OrderID != o.ID || r.OrderCode != o.Code || r.GoodsAmount != 1000000 || r.RefundTotal != 1000000 ||
		r.FeeAmount != 0 || r.AppliedToDebt != 0 || r.RefundCash != 1000000 || r.Late || r.CreatedByName != f.owner.Username {
		t.Errorf("phiếu trả = %+v", r)
	}
	if len(r.Lines) != 1 || r.Lines[0].ProductCode != "SH-3X6-12" || !ratEq(r.Lines[0].Qty, rat("5")) || r.Lines[0].Amount != 1000000 {
		t.Errorf("dòng trả = %+v", r.Lines)
	}
	got := f.get(o.ID)
	if !ratEq(got.Lines[0].Returnable(), rat("17")) {
		t.Errorf("còn trả được %v, muốn 17", got.Lines[0].Returnable())
	}
	if len(got.Returns) != 1 || got.Returns[0].Code != "TR000001" {
		t.Errorf("đơn gốc không thấy phiếu trả: %+v", got.Returns)
	}
	again, err := sales.GetReturn(f.ctx, f.tx, r.ID)
	if err != nil || again.Code != r.Code || again.RefundCash != r.RefundCash {
		t.Errorf("đọc lại phiếu trả: %+v %v", again, err)
	}
	logged := false
	for _, l := range got.Log {
		logged = logged || l.Action == audit.Create && l.NewText() != "" && strings.Contains(l.NewText(), "TR000001")
	}
	if !logged {
		t.Errorf("nhật ký đơn thiếu phiếu trả: %+v", got.Log)
	}
}

// 6.2: trả quá số còn trả được, số lượng 0, dòng của đơn khác, không có dòng: không lưu.
func TestUS6_AC2_TraQuaSo(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	other := sh22(f, 4400000, nil)
	f.mustRet(f.owner, o, "5", sales.ReturnInput{})
	for _, c := range []struct {
		what string
		in   []sales.ReturnLineInput
	}{
		{"quá số còn lại", []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("17.001")}}},
		{"số lượng 0", []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("0")}}},
		{"dòng đơn khác", []sales.ReturnLineInput{{SaleLineID: other.Lines[0].ID, Qty: rat("1")}}},
		{"hai lần một dòng vượt", []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("10")}, {SaleLineID: o.Lines[0].ID, Qty: rat("8")}}},
		{"không dòng", nil},
	} {
		_, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReturnInput{Lines: c.in})
		wantInputErr(t, err, c.what)
	}
	if got := f.get(o.ID); len(got.Returns) != 1 || !ratEq(got.Lines[0].Returnable(), rat("17")) {
		t.Errorf("bị từ chối mà đơn đổi: %d phiếu, còn %v", len(got.Returns), got.Lines[0].Returnable())
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, 987654321, sales.ReturnInput{}); !errors.Is(err, sales.ErrNotFound) {
		t.Errorf("đơn không có: %v", err)
	}
}

// 6.3: đơn còn nợ: trừ nợ trước, phần dư hoàn khách theo cách chọn.
func TestUS6_AC3_TruNoTruoc(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4000000, nil) // nợ 400.000
	r := f.mustRet(f.owner, o, "5", sales.ReturnInput{RefundTransfer: 600000})
	if r.AppliedToDebt != 400000 || r.RefundTransfer != 600000 || r.RefundCash != 0 {
		t.Errorf("phiếu trả: trừ nợ %d, chuyển khoản %d, tiền mặt %d; muốn 400.000, 600.000, 0", r.AppliedToDebt, r.RefundTransfer, r.RefundCash)
	}
	if got := f.get(o.ID); got.Debt != 0 {
		t.Errorf("còn nợ %d, muốn 0", got.Debt)
	}
	// Chia sai tổng: từ chối.
	_, err := f.ret(f.owner, o, "1", sales.ReturnInput{RefundCash: 150000, RefundTransfer: 100000}) // 250.000 ≠ 200.000
	wantInputErr(t, err, "chia hoàn sai tổng")
	// Trả hết nợ không đủ: toàn bộ trừ nợ.
	d := sh22(f, 0, nil)
	if r := f.mustRet(f.owner, d, "1", sales.ReturnInput{}); r.AppliedToDebt != 200000 || r.RefundCash != 0 {
		t.Errorf("đơn nợ hết: %+v", r)
	}
}

// 6.4: quá số ngày được trả: chỉ chủ, bắt lý do. Đúng ngày thứ 7 vẫn trong hạn.
func TestUS6_AC4_QuaHan(t *testing.T) {
	f := newFx(t)
	f.set(settings.KeyReturnWho, settings.ReturnSellers)
	o := sh22(f, 4400000, nil)
	sold := f.now
	f.now = sold.AddDate(0, 0, 7).Add(10 * time.Hour)
	if r := f.mustRet(f.staff, o, "1", sales.ReturnInput{}); r.Late {
		t.Error("ngày thứ 7 bị tính quá hạn")
	}
	f.now = sold.AddDate(0, 0, 8)
	_, err := f.ret(f.staff, o, "1", sales.ReturnInput{Reason: "khách xin"})
	wantForbidden(t, err, "nhân viên trả quá hạn")
	_, err = f.ret(f.owner, o, "1", sales.ReturnInput{Reason: " "})
	wantInputErr(t, err, "quá hạn không lý do")
	r := f.mustRet(f.owner, o, "1", sales.ReturnInput{Reason: "hàng lỗi"})
	if !r.Late || r.Reason != "hàng lỗi" {
		t.Errorf("quá hạn: late %v, lý do %q", r.Late, r.Reason)
	}
}

// 6.5: "chỉ chủ" (mặc định): nhân viên bị từ chối; "mọi tài khoản bán hàng": nhân viên trả được.
func TestUS6_AC5_AiDuocTra(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	_, err := f.ret(f.staff, o, "1", sales.ReturnInput{})
	wantForbidden(t, err, "nhân viên, chỉ chủ")
	f.set(settings.KeyReturnWho, settings.ReturnSellers)
	if r := f.mustRet(f.staff, o, "1", sales.ReturnInput{}); r.CreatedByName != f.staff.Username {
		t.Errorf("người lập %q", r.CreatedByName)
	}
}

// 6.6: phí 10%: 1.000.000 hàng → phí 100.000, tiền trả 900.000.
func TestUS6_AC6_PhiTra(t *testing.T) {
	f := newFx(t)
	f.set(settings.KeyReturnFeePct, "10")
	o := sh22(f, 4400000, nil)
	r := f.mustRet(f.owner, o, "5", sales.ReturnInput{})
	if r.GoodsAmount != 1000000 || r.FeeAmount != 100000 || r.RefundTotal != 900000 || r.RefundCash != 900000 || !ratEq(r.FeePct, rat("10")) {
		t.Errorf("phí: hàng %d, phí %d (%v%%), trả %d", r.GoodsAmount, r.FeeAmount, r.FeePct, r.RefundTotal)
	}
}

// 6.7: thu khác không hoàn; giảm đơn chia theo tỷ lệ được trừ; trả hết dòng qua nhiều lần không vượt số
// đã thu (R5); tổng làm tròn theo thiết lập (mặc định xuống 100 đ).
func TestUS6_AC7_GiamDonThuKhac(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4350000, i64(100000), sales.ChargeInput{Name: "Phí giao", Amount: 50000}) // 4.300.000 + 50.000
	r1 := f.mustRet(f.owner, o, "5", sales.ReturnInput{})
	// (4.400.000 − 100.000) × 5/22 = 977.272,7 → 977.273; làm tròn xuống 100 → 977.200.
	if r1.GoodsAmount != 977273 || r1.RoundingAdj != -73 || r1.RefundTotal != 977200 {
		t.Errorf("lần 1: hàng %d, làm tròn %d, trả %d; muốn 977.273, −73, 977.200", r1.GoodsAmount, r1.RoundingAdj, r1.RefundTotal)
	}
	r2 := f.mustRet(f.owner, o, "17", sales.ReturnInput{})
	if r1.GoodsAmount+r2.GoodsAmount != 4300000 {
		t.Errorf("trả hết dòng: tổng tiền hàng %d, muốn đúng 4.300.000 (không gồm phí giao)", r1.GoodsAmount+r2.GoodsAmount)
	}
	if r1.RefundTotal+r2.RefundTotal > 4300000 {
		t.Errorf("tổng tiền trả %d vượt tiền hàng đã thu", r1.RefundTotal+r2.RefundTotal)
	}
	if got := f.get(o.ID); got.Lines[0].Returnable().Sign() != 0 {
		t.Errorf("trả hết mà còn %v", got.Lines[0].Returnable())
	}
	_, err := f.ret(f.owner, o, "0.001", sales.ReturnInput{})
	wantInputErr(t, err, "trả thêm khi đã hết")

	// Từng cây một: 4.300.000/22 = 195.454,5 → 195.455 mỗi lần; làm tròn từng lần thì 3 × 195.455 +
	// 3.713.636 vượt 1 đồng; lần trả hết lấy đúng phần còn lại 3.713.635.
	p := sh22(f, 4350000, i64(100000), sales.ChargeInput{Name: "Phí giao", Amount: 50000})
	var sum int64
	for _, q := range []string{"1", "1", "1", "19"} {
		sum += f.mustRet(f.owner, p, q, sales.ReturnInput{}).GoodsAmount
	}
	if sum != 4300000 {
		t.Errorf("trả từng cây rồi hết: tổng %d, muốn đúng 4.300.000", sum)
	}
}

// Đơn đã hủy thì không trả hàng được; đơn có phiếu trả thì không hủy được (tiêu chí 7.3).
func TestUS6_DonDaHuy(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, o.ID, sales.CancelInput{Reason: "lập sai", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	_, err := f.ret(f.owner, o, "1", sales.ReturnInput{})
	wantInputErr(t, err, "trả đơn đã hủy")
}
