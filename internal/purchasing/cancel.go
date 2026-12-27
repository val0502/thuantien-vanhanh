package purchasing

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/textnorm"
)

// CancelPurchase hủy phiếu nhập id (câu chuyện 4, đề xuất 17, FR-410): chỉ khi chưa có phiếu chi (trả NCC hay tiền xe),
// có lý do. Trừ lại tồn từng dòng; hàng nào sau phiếu này chưa nhập thêm (phiếu khác còn hiệu lực) thì giá vốn bình
// quân về như trước lần nhập (research R4), đã nhập thêm thì giữ giá vốn và nhật ký ghi rõ.
func CancelPurchase(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, reason string) (*Purchase, error) {
	if err := auth.Require(actor, auth.PermCancelPurchase, "hủy phiếu nhập"); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "":
		return nil, inputErr("Ghi lý do hủy phiếu nhập")
	case utf8.RuneCountInString(reason) > 300:
		return nil, inputErr("Lý do hủy tối đa 300 chữ")
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code, status string
		err := tx.QueryRow(ctx, `SELECT code, status FROM purchases WHERE id = $1 FOR UPDATE`, id).Scan(&code, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "done" {
			return inputErr("%s đã hủy", code)
		}
		paid, err := PaidBy(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(paid) > 0 {
			return inputErr("Không hủy được %s: đã trả tiền: %s", code, strings.Join(paid, ", "))
		}
		rows, err := tx.Query(ctx, `SELECT m.id, m.product_id, l.product_code, m.qty, m.unit_cost, m.avg_before, l.id
			FROM stock_moves m JOIN purchase_lines l ON l.id = m.purchase_line_id
			WHERE l.purchase_id = $1 AND m.kind = 'purchase' ORDER BY m.id DESC`, id)
		if err != nil {
			return err
		}
		type orig struct {
			move, product, line int64
			code                string
			qty, cost, avg      db.Decimal
		}
		var origs []orig
		var ids []int64
		for rows.Next() {
			var o orig
			if err := rows.Scan(&o.move, &o.product, &o.code, &o.qty, &o.cost, &o.avg, &o.line); err != nil {
				rows.Close()
				return err
			}
			origs = append(origs, o)
			ids = append(ids, o.product)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// Khóa tồn trước khi xem có lần nhập sau không: phiếu nhập khác cùng lúc phải chờ.
		if err := inventory.Lock(ctx, tx, ids); err != nil {
			return err
		}
		moves := make([]inventory.Move, len(origs)) // dòng sau trước: giá vốn lùi dần về trước cả phiếu
		var restored, kept []string
		for i, o := range origs {
			var later bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_moves m JOIN purchase_lines l ON l.id = m.purchase_line_id
					JOIN purchases p ON p.id = l.purchase_id
				WHERE m.kind = 'purchase' AND m.product_id = $1 AND m.id > $2 AND l.purchase_id <> $3 AND p.status = 'done')`,
				o.product, o.move, id).Scan(&later); err != nil {
				return err
			}
			m := inventory.Move{ProductID: o.product, Kind: inventory.KindPurchaseCancel, Qty: new(big.Rat).Neg(o.qty.Rat),
				UnitCost: o.cost.Rat, PurchaseLineID: o.line}
			if !later {
				m.ResetAvg = true
				if o.avg.Valid {
					m.AvgTo = o.avg.Rat
				}
				restored = appendOnce(restored, o.code)
			} else {
				kept = appendOnce(kept, o.code)
			}
			moves[i] = m
		}
		if _, err := inventory.Apply(ctx, tx, actor.ID, moves); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE purchases SET status = 'cancelled', cancel_reason = $2, cancelled_at = $3, cancelled_by = $4
			WHERE id = $1`, id, reason, now, actor.ID); err != nil {
			return err
		}
		text := fmt.Sprintf("Hủy %s: %s", code, reason)
		if len(restored) > 0 {
			text += "; giá vốn về trước lần nhập: " + strings.Join(restored, ", ")
		}
		if len(kept) > 0 {
			text += "; giữ giá vốn (đã nhập thêm sau): " + strings.Join(kept, ", ")
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Cancel, EntityType: audit.Purchase, EntityID: id,
			Old: audit.Text("done"), New: audit.Snapshot(text, map[string]any{"status": "cancelled", "reason": reason,
				"avg_restored": restored, "avg_kept": kept})})
	})
	if err != nil {
		return nil, err
	}
	return GetPurchase(ctx, c, id)
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// PaidBy trả mã các phiếu chi đã trừ vào phiếu nhập id (trả NCC) hoặc trả tiền xe của phiếu đó, theo mã.
func PaidBy(ctx context.Context, c db.Conn, id int64) ([]string, error) {
	rows, err := c.Query(ctx, `SELECT code FROM payouts WHERE purchase_id = $1
		UNION SELECT o.code FROM payout_allocations a JOIN payouts o ON o.id = a.payout_id WHERE a.purchase_id = $1
		ORDER BY 1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// PurchaseQuery lọc danh sách phiếu nhập (câu chuyện 4 tiêu chí 1). Status: "" mọi phiếu, "owe" còn nợ, "paid" đã trả
// hết (hai lọc sau bỏ phiếu đã hủy). Q: mã phiếu, số hóa đơn NCC hoặc tên hàng (gõ không dấu được).
type PurchaseQuery struct {
	SupplierID int64
	Status     string
	Q          string
	Limit      int // 0 = 200
}

// ListPurchases: phiếu nhập mới nhất trước.
func ListPurchases(ctx context.Context, c db.Conn, q PurchaseQuery) ([]PurchaseRow, error) {
	where := []string{"true"}
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if q.SupplierID != 0 {
		where = append(where, "p.supplier_id = "+arg(q.SupplierID))
	}
	switch q.Status {
	case "owe":
		where = append(where, "p.status = 'done' AND "+purchaseDebt+" > 0")
	case "paid":
		where = append(where, "p.status = 'done' AND "+purchaseDebt+" <= 0")
	}
	if t := strings.TrimSpace(q.Q); t != "" {
		like := arg("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(t) + "%")
		cond := "p.code ILIKE " + like + " OR p.supplier_invoice ILIKE " + like
		if words := textnorm.Words(t); len(words) > 0 {
			pats := make([]string, len(words))
			for i, w := range words {
				pats[i] = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(w) + "%"
			}
			cond += " OR EXISTS (SELECT 1 FROM purchase_lines l JOIN products pr ON pr.id = l.product_id WHERE l.purchase_id = p.id AND pr.search_text LIKE ALL(" + arg(pats) + "))"
		}
		where = append(where, "("+cond+")")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.received_on, p.goods_total, p.goods_total - `+purchaseDebt+`, `+purchaseDebt+`,
			p.freight_total, p.status, p.supplier_id, s.code, s.name
		FROM purchases p JOIN suppliers s ON s.id = p.supplier_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY p.received_on DESC, p.id DESC LIMIT `+fmt.Sprint(limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PurchaseRow
	for rows.Next() {
		var r PurchaseRow
		if err := rows.Scan(&r.ID, &r.Code, &r.ReceivedOn, &r.GoodsTotal, &r.Paid, &r.Debt, &r.FreightTotal, &r.Status,
			&r.SupplierID, &r.SupplierCode, &r.SupplierName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
