package sales_test

import (
	"errors"
	"testing"

	"thuantien/internal/sales"
)

// Xem trước phiếu đổi trả cho tab đổi trả ở màn hình bán hàng (spec.md tiêu chí 11.11) [BH-07]: số tiền tính
// đúng như lúc lưu thật, nhưng không ghi gì (không phiếu, không tốn mã TR, nợ đơn gốc giữ nguyên).
func TestPreviewReturn_KhongGhiGi(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 1000000, nil) // nợ 3.400.000
	in := sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("5")}}}

	p, debtAfter, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p.RefundTotal != 1000000 || p.AppliedToDebt != 1000000 || p.RefundCash != 0 || debtAfter != 2400000 {
		t.Errorf("xem trước: tiền trả %d, trừ nợ %d, hoàn tiền mặt %d, nợ sau %d; muốn 1000000, 1000000, 0, 2400000",
			p.RefundTotal, p.AppliedToDebt, p.RefundCash, debtAfter)
	}
	if len(p.Lines) != 1 || p.Lines[0].Amount != 1000000 {
		t.Errorf("dòng trả xem trước = %+v", p.Lines)
	}
	if got := f.get(o.ID); len(got.Returns) != 0 || got.Debt != 3400000 {
		t.Errorf("sau xem trước: %d phiếu, nợ %d; muốn 0 phiếu, nợ 3400000", len(got.Returns), got.Debt)
	}

	// Lưu thật sau đó: mã TR000001 (xem trước không tốn mã), số như xem trước.
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != "TR000001" || r.RefundTotal != p.RefundTotal || r.AppliedToDebt != p.AppliedToDebt {
		t.Errorf("lưu thật: %s, %d, %d; muốn TR000001 và số như xem trước", r.Code, r.RefundTotal, r.AppliedToDebt)
	}
	if got := f.get(o.ID); got.Debt != debtAfter {
		t.Errorf("nợ sau lưu thật %d, xem trước báo %d", got.Debt, debtAfter)
	}
}

// Chênh dương, khách chưa trả: nợ sau phiếu xem trước khớp nợ sau khi lưu thật.
func TestPreviewReturn_KhachTraThem(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	ln := f.line("SH-3X6-12", "cây", "3")
	ln.Price = i64(250000)
	in := sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("2")}},
		NewLines: []sales.LineInput{ln}}
	p, debtAfter, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p.ExtraDue != 350000 || p.NewGoodsTotal != 750000 || p.RefundTotal != 400000 {
		t.Errorf("xem trước: trả thêm %d, hàng mới %d, tiền trả %d; muốn 350000, 750000, 400000", p.ExtraDue, p.NewGoodsTotal, p.RefundTotal)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in); err != nil {
		t.Fatal(err)
	}
	if got := f.get(o.ID); got.Debt != debtAfter {
		t.Errorf("nợ sau lưu thật %d, xem trước báo %d", got.Debt, debtAfter)
	}
}

// Nhập sai (trả quá số đã bán): xem trước trả lỗi nhập như lưu thật, không ghi gì.
func TestPreviewReturn_LoiNhap(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	_, _, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID,
		sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("23")}}})
	var ie *sales.InputError
	if !errors.As(err, &ie) {
		t.Fatalf("trả 23/22: lỗi %v, muốn lỗi nhập", err)
	}
	if got := f.get(o.ID); len(got.Returns) != 0 {
		t.Errorf("lỗi nhập mà có %d phiếu", len(got.Returns))
	}
}
