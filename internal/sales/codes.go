// Package sales: đơn bán, đơn nháp, phiếu thu, phiếu đổi trả, hủy đơn (specs/002-ban-hang-tai-quay).
package sales

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/bankacct"
)

// nextCode lấy mã chứng từ tiếp theo của prefix (BH, TN, TR) trong giao dịch tx (research R6). Dòng
// đếm bị khóa tới hết giao dịch nên hai người lưu cùng lúc không trùng; giao dịch hỏng thì số quay lại.
func nextCode(ctx context.Context, tx pgx.Tx, prefix string) (string, error) {
	var n int64
	err := tx.QueryRow(ctx, `UPDATE doc_counters SET last = last + 1 WHERE prefix = $1 RETURNING last`, prefix).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("không có bộ đếm mã %q", prefix)
	}
	if err != nil {
		return "", err
	}
	return fmtCode(prefix, n), nil
}

// fmtCode viết mã: tiền tố + số, ít nhất 6 chữ số (BH000001).
func fmtCode(prefix string, n int64) string { return fmt.Sprintf("%s%06d", prefix, n) }

// NextCode lấy mã kế tiếp của bộ đếm prefix trong giao dịch tx (BH, TN, TR…). Gói booking dùng để đơn đặt, phiếu
// thu đơn đặt chung bộ đếm với hóa đơn, phiếu thu (specs/005-don-dat research R1).
func NextCode(ctx context.Context, tx pgx.Tx, prefix string) (string, error) { return nextCode(ctx, tx, prefix) }

// resolveAcct chọn tài khoản cho transfer đồng chuyển khoản (bankacct.Resolve); lỗi tài khoản thành InputError.
func resolveAcct(ctx context.Context, tx pgx.Tx, id *int64, transfer int64) (*int64, error) {
	a, err := bankacct.Resolve(ctx, tx, id, transfer)
	var ie *bankacct.InputError
	if errors.As(err, &ie) {
		return nil, inputErr("%s", ie.Msg)
	}
	return a, err
}
