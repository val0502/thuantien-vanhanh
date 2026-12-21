package sales_test

import (
	"strings"
	"testing"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Giới hạn ghi chú (spec.md FR-011, FR-013, trường hợp biên; chốt 21/12/2026): dòng ≤ 250 ký tự, đơn ≤ 500.
// Bắt: đếm byte thay vì ký tự (chữ có dấu 2–3 byte); đếm cả khoảng trắng đầu cuối sẽ bị cắt; quên kiểm ở
// một đường lưu (nháp, đơn, hàng mới của phiếu đổi trả); lời báo không nêu giới hạn.
func TestGhiChu_GioiHan(t *testing.T) {
	f := newFx(t)
	line250 := strings.Repeat("ữ", 250) // 750 byte
	line251 := line250 + "a"
	order500 := strings.Repeat("ạ", 500)
	order501 := order500 + "a"

	mk := func(lineNote, orderNote string) error {
		ln := f.line("SH-3X6-12", "cây", "1")
		ln.Note = lineNote
		_, err := sales.Create(f.ctx, f.tx, f.staff, f.now, sales.OrderInput{Lines: []sales.LineInput{ln}, Note: orderNote})
		return err
	}
	if err := mk("  "+line250+"  ", order500); err != nil {
		t.Errorf("ghi chú dòng 250 (có khoảng trắng đầu cuối), đơn 500: %v", err)
	}
	wantInputError(t, "ghi chú dòng 251", mk(line251, ""), "250", "251")
	wantInputError(t, "ghi chú đơn 501", mk("", order501), "500", "501")

	// Nháp: sửa dòng, sửa phần đơn; bị từ chối thì nháp giữ nguyên.
	d := f.newDraft(f.staff)
	l := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("1"), Note: line250}); err != nil {
		t.Errorf("nháp, ghi chú dòng 250: %v", err)
	}
	wantInputError(t, "nháp, ghi chú dòng 251", f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("1"), Note: line251}), "250")
	wantInputError(t, "nháp, ghi chú đơn 501", sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{Note: order501}), "500")
	if got := f.draft(d.ID); got.Lines[0].Note != line250 || got.Note != "" {
		t.Error("bị từ chối mà nháp đổi ghi chú")
	}

	// Hàng mới của phiếu đổi trả.
	o := sh22(f, 4400000, nil)
	nl := f.newLine("1", 100000)
	nl.Note = line251
	_, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}, NewLines: []sales.LineInput{nl}})
	wantInputError(t, "phiếu đổi trả, hàng mới ghi chú 251", err, "250")
}
