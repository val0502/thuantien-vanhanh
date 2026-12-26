package purchasing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// payout là một phiếu chi sắp ghi: trả NCC (kind "supplier") hoặc tiền xe của phiếu nhập (kind "freight").
type payout struct {
	kind       string
	supplierID int64
	purchaseID int64
	payee      string
	amount     int64
	method     string
	note       string
}

// insertPayout ghi phiếu chi mã PC (research R6) và nhật ký; phần chia vào phiếu nhập do nơi gọi ghi.
func insertPayout(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, p payout) (int64, string, error) {
	code, err := sales.NextCode(ctx, tx, "PC")
	if err != nil {
		return 0, "", err
	}
	var sup, pur *int64
	if p.supplierID != 0 {
		sup = &p.supplierID
	}
	if p.purchaseID != 0 {
		pur = &p.purchaseID
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO payouts (code, kind, supplier_id, purchase_id, payee, amount, method, note, created_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		code, p.kind, sup, pur, strings.TrimSpace(p.payee), p.amount, p.method, strings.TrimSpace(p.note), now, actor).Scan(&id); err != nil {
		return 0, "", err
	}
	what := "trả nhà cung cấp"
	if p.kind == "freight" {
		what = "tiền xe"
	}
	text := fmt.Sprintf("%s %s %s (%s)", code, what, money.Format(p.amount), methodText(p.method))
	return id, code, audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Create, EntityType: audit.Payout, EntityID: id,
		New: audit.Snapshot(text, map[string]any{"code": code, "kind": p.kind, "supplier_id": p.supplierID,
			"purchase_id": p.purchaseID, "payee": p.payee, "amount": p.amount, "method": p.method, "note": p.note})})
}

func methodText(m string) string {
	if m == MethodTransfer {
		return "chuyển khoản"
	}
	return "tiền mặt"
}
