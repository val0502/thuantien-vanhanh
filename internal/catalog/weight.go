package catalog

import (
	"context"
	"errors"
	"math/big"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// ErrHasWeight: hàng đã có trọng lượng; sửa ở trang hàng hóa, không ghi từ phiếu nhập.
var ErrHasWeight = errors.New("hàng đã có trọng lượng")

// SetWeight ghi trọng lượng kg trên 1 đơn vị cơ bản cho hàng chưa có trọng lượng, từ kg gõ trên phiếu nhập
// (specs/006-nhap-hang FR-418, đề xuất 21); có nhật ký. Hàng đã có trọng lượng thì ErrHasWeight.
func SetWeight(ctx context.Context, c db.Conn, op Op, productID int64, kg *big.Rat) error {
	if kg == nil || kg.Sign() <= 0 {
		return errors.New("trọng lượng phải lớn hơn 0")
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var old db.Decimal
		err := tx.QueryRow(ctx, `SELECT weight_kg FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, productID).Scan(&old)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if old.Valid {
			return ErrHasWeight
		}
		if _, err := tx.Exec(ctx, `UPDATE products SET weight_kg = $2, updated_by = $3, updated_at = now() WHERE id = $1`,
			productID, db.Dec(kg), op.ActorID); err != nil {
			return err
		}
		return op.record(ctx, tx, audit.Entry{Action: audit.Update, EntityType: audit.Product, EntityID: productID,
			Field: "weight_kg", Old: audit.Text(""), New: audit.Text(DecimalText(kg))})
	})
}
