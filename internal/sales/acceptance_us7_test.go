package sales_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/sales"
)

// Tiêu chí nghiệm thu câu chuyện 7, hủy đơn (spec.md; FR-016, FR-044; data-model.md sale_orders; BH-02).

func (f *fx) cancel(actor *auth.User, id int64, in sales.CancelInput) (*sales.Order, error) {
	return sales.Cancel(f.ctx, f.tx, actor, f.now, id, in)
}

func wantInputError(t *testing.T, what string, err error, contains ...string) {
	t.Helper()
	var ie *sales.InputError
	if !errors.As(err, &ie) {
		t.Fatalf("%s: muốn *sales.InputError, có %v", what, err)
	}
	for _, c := range contains {
		if !strings.Contains(ie.Msg, c) {
			t.Errorf("%s: thông báo %q thiếu %q", what, ie.Msg, c)
		}
	}
}

// 7.1: chủ hủy có lý do → "Đã hủy", mã giữ, mã không dùng lại, ra khỏi danh sách nợ.
func TestUS7_AC1_ChuHuy(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 0, 0)) // nợ hết
	if _, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "  "}); err == nil {
		t.Fatal("hủy không lý do mà được")
	} else {
		wantInputError(t, "không lý do", err, "lý do")
	}
	got, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: " lập sai hàng "})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != sales.StatusCancelled || got.Code != o.Code || got.Debt != 0 || got.CancelReason != "lập sai hàng" ||
		got.CancelledByName != f.owner.Username || got.CancelledAt == nil || !got.CancelledAt.Equal(f.now) || got.CancelRefund != 0 {
		t.Errorf("sau hủy = %+v", got)
	}
	if findDebt(f.debts(f.now.AddDate(0, 0, -1), f.now), o.Code) != nil {
		t.Error("đơn hủy vẫn trong danh sách nợ")
	}
	if l := f.list(sales.ListQuery{Status: sales.StatusCancelled}); !sameCodes(codes(l), o.Code) {
		t.Errorf("lọc đã hủy = %v, muốn %s", codes(l), o.Code)
	}
	if n := f.mustCreate(f.staff, due1284500(f, 0, 0)); n.Code == o.Code {
		t.Errorf("mã %s bị dùng lại", o.Code)
	}
	if _, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "lần hai"}); err == nil {
		t.Error("hủy lần hai mà được")
	} else {
		wantInputError(t, "hủy lần hai", err, o.Code, "đã hủy")
	}
	var log *audit.Row
	for i := range got.Log {
		if got.Log[i].Action == audit.Cancel {
			log = &got.Log[i]
		}
	}
	if log == nil || !strings.Contains(log.NewText(), "lập sai hàng") {
		t.Errorf("nhật ký thiếu dòng hủy có lý do: %+v", got.Log)
	}
	if _, err := f.cancel(f.owner, 987654321, sales.CancelInput{Reason: "x"}); !errors.Is(err, sales.ErrNotFound) {
		t.Errorf("đơn không có: %v", err)
	}
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1000}); err == nil {
		t.Error("thu tiền đơn đã hủy mà được")
	}
}

// 7.2: nhân viên hủy bị từ chối, đơn giữ nguyên.
func TestUS7_AC2_NhanVienBiTuChoi(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 0, 0))
	_, err := f.cancel(f.staff, o.ID, sales.CancelInput{Reason: "lập sai"})
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) {
		t.Fatalf("muốn *auth.ForbiddenError, có %v", err)
	}
	if got := f.get(o.ID); got.Status != sales.StatusCompleted {
		t.Errorf("bị từ chối mà đơn thành %s", got.Status)
	}
}

// 7.3: đơn đã có phiếu trả thì không hủy được (phiếu trả tạo bằng SQL; trả hàng làm ở câu chuyện 6).
func TestUS7_AC3_CoPhieuTra(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 0, 0))
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct,
		fee_amount, refund_total, applied_to_debt) VALUES ('TR000001', $1, $2, 100000, 0, 0, 0, 100000, 100000)`, o.ID, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	_, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "lập sai"})
	wantInputError(t, "có phiếu trả", err, o.Code, "phiếu trả")
	if got := f.get(o.ID); got.Status != sales.StatusCompleted {
		t.Errorf("bị từ chối mà đơn thành %s", got.Status)
	}
}

// 7.4: đơn đã thu (lúc bán + phiếu thu) → ghi tiền phải hoàn và hình thức hoàn.
func TestUS7_AC4_TienPhaiHoan(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 300000, 200000))
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"", "the"} {
		_, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "lập sai", RefundMethod: m})
		wantInputError(t, "hình thức hoàn "+m, err, "600.000")
	}
	got, err := f.cancel(f.owner, o.ID, sales.CancelInput{Reason: "lập sai", RefundMethod: sales.MethodTransfer})
	if err != nil {
		t.Fatal(err)
	}
	if got.CancelRefund != 600000 || got.CancelRefundMethod != sales.MethodTransfer {
		t.Errorf("phải hoàn %d %q, muốn 600.000 chuyển khoản", got.CancelRefund, got.CancelRefundMethod)
	}
	// Chưa thu đồng nào: không hỏi hình thức, phải hoàn 0.
	n := f.mustCreate(f.staff, due1284500(f, 0, 0))
	got, err = f.cancel(f.owner, n.ID, sales.CancelInput{Reason: "lập sai", RefundMethod: sales.MethodCash})
	if err != nil {
		t.Fatal(err)
	}
	if got.CancelRefund != 0 || got.CancelRefundMethod != "" {
		t.Errorf("chưa thu: phải hoàn %d %q, muốn 0, không hình thức", got.CancelRefund, got.CancelRefundMethod)
	}
}

// 7.5, SC-004: đơn đã lưu không sửa được, kể cả gửi lệnh thẳng vào cơ sở dữ liệu.
func TestUS7_AC5_KhongSuaDuoc(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, due1284500(f, 300000, 0))
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1000}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cancel(f.owner, f.mustCreate(f.staff, due1284500(f, 0, 0)).ID, sales.CancelInput{Reason: "lập sai"}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE sale_orders SET note = 'sửa' WHERE id = $1`,
		`UPDATE sale_orders SET amount_due = amount_due - 1 WHERE id = $1`,
		`DELETE FROM sale_orders WHERE id = $1`,
		`UPDATE sale_lines SET qty = qty + 1 WHERE order_id = $1`,
		`DELETE FROM sale_lines WHERE order_id = $1`,
		`UPDATE sale_charges SET amount = 0 WHERE order_id = $1`,
		`UPDATE receipts SET amount = 1 WHERE order_id = $1`,
		`DELETE FROM receipts WHERE order_id = $1`,
		`UPDATE sale_orders SET status = 'completed', cancelled_at = NULL, cancelled_by = NULL, cancel_reason = NULL,
			cancel_refund = NULL WHERE status = 'cancelled' AND $1 > 0`,
		`UPDATE sale_orders SET cancel_reason = 'đổi lý do' WHERE status = 'cancelled' AND $1 > 0`,
	} {
		sp, err := f.tx.Begin(f.ctx) // điểm lưu: lệnh bị từ chối không làm hỏng giao dịch test
		if err != nil {
			t.Fatal(err)
		}
		if tag, err := sp.Exec(f.ctx, sql, o.ID); err == nil {
			t.Errorf("cơ sở dữ liệu nhận lệnh sửa (%d dòng): %s", tag.RowsAffected(), sql)
		}
		_ = sp.Rollback(f.ctx)
	}
}
