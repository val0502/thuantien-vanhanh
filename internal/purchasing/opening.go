package purchasing

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// CreateOpening ghi nợ đầu kỳ của nhà cung cấp (specs/011-chuyen-du-lieu T7): một phiếu nhập không dòng hàng, tiền hàng
// = số nợ, ngày = ngày nợ; trả bằng phiếu chi trả NCC như phiếu nhập còn nợ. Chỉ chủ (quyền Sửa thiết lập); mỗi NCC
// một khoản chưa hủy.
func CreateOpening(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, supplierID int64, day time.Time, amount int64, note string) (*Purchase, error) {
	if err := auth.Require(actor, auth.PermAdmin, "nhập nợ đầu kỳ nhà cung cấp"); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	switch {
	case day.IsZero():
		return nil, inputErr("Chọn ngày nợ")
	case amount <= 0:
		return nil, inputErr("Số nợ phải lớn hơn 0")
	case amount > maxAmount:
		return nil, inputErr("Số nợ quá lớn")
	case utf8.RuneCountInString(note) > 300:
		return nil, inputErr("Ghi chú tối đa 300 chữ")
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var supCode string
		if err := tx.QueryRow(ctx, `SELECT code FROM suppliers WHERE id = $1 FOR UPDATE`, supplierID).Scan(&supCode); err != nil {
			if err == pgx.ErrNoRows {
				return inputErr("Chọn nhà cung cấp")
			}
			return err
		}
		var has bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchases WHERE supplier_id = $1 AND opening AND status = 'done')`, supplierID).Scan(&has); err != nil {
			return err
		}
		if has {
			return inputErr("Nhà cung cấp này đã có nợ đầu kỳ (hủy khoản cũ nếu cần nhập lại)")
		}
		code, err := sales.NextCode(ctx, tx, "PN")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO purchases (code, supplier_id, received_on, note, freight_mode, goods_total, opening,
				created_at, created_by) VALUES ($1, $2, $3, $4, 'total', $5, true, $6, $7) RETURNING id`,
			code, supplierID, day, note, amount, now, actor.ID).Scan(&id); err != nil {
			return err
		}
		text := fmt.Sprintf("%s nợ đầu kỳ của %s: %s", code, supCode, money.Format(amount))
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Purchase, EntityID: id,
			New: audit.Snapshot(text, map[string]any{"code": code, "supplier": supCode, "opening": true, "goods_total": amount})})
	})
	if err != nil {
		return nil, err
	}
	return GetPurchase(ctx, c, id)
}
