package purchasing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/bankacct"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// PayInput là phiếu chi trả NCC đang lập: PurchaseID 0 = trừ phiếu nhập cũ nhất trước.
type PayInput struct {
	SupplierID int64
	PurchaseID int64
	Amount     int64
	Method     string
	Note       string
	// BankAccountID: tài khoản chi khi chuyển khoản (009 FR-903); nil = mặc định.
	BankAccountID *int64
}

// Allocation là phần phiếu chi trừ vào một phiếu nhập.
type Allocation struct {
	PurchaseID   int64
	PurchaseCode string
	Amount       int64
}

// Payout là một phiếu chi đã lập.
type Payout struct {
	ID          int64
	Code        string
	Amount      int64
	Method      string
	Note        string
	Allocations []Allocation
}

// Pay lập phiếu chi trả NCC (câu chuyện 3, FR-409): số tiền > 0, không quá số đang nợ (của NCC, hoặc của phiếu đã
// chọn); trừ cũ nhất trước theo ngày nhập, hoặc đúng phiếu đã chọn; phiếu đã hủy không nhận. Khóa các phiếu nhập của
// NCC (thứ tự mã phiếu tăng dần) nên hai phiếu chi cùng lúc không trả quá.
func Pay(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in PayInput) (*Payout, error) {
	if err := auth.Require(actor, auth.PermPurchase, "lập phiếu chi"); err != nil {
		return nil, err
	}
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.SupplierID == 0:
		return nil, inputErr("Chọn nhà cung cấp")
	case in.Amount <= 0:
		return nil, inputErr("Số tiền trả phải lớn hơn 0")
	case in.Amount > maxAmount:
		return nil, inputErr("Số tiền trả quá lớn")
	case !validMethod(in.Method):
		return nil, inputErr("Chọn tiền mặt hay chuyển khoản")
	case utf8.RuneCountInString(in.Note) > 300:
		return nil, inputErr("Ghi chú tối đa 300 chữ")
	}
	out := &Payout{Amount: in.Amount, Method: in.Method, Note: in.Note}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM purchases WHERE supplier_id = $1 ORDER BY id FOR UPDATE`, in.SupplierID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT p.id, p.code, p.status, `+purchaseDebt+`
			FROM purchases p WHERE p.supplier_id = $1 ORDER BY p.received_on, p.id`, in.SupplierID)
		if err != nil {
			return err
		}
		type owed struct {
			id     int64
			code   string
			status string
			debt   int64
		}
		var list []owed
		var total int64
		for rows.Next() {
			var o owed
			if err := rows.Scan(&o.id, &o.code, &o.status, &o.debt); err != nil {
				rows.Close()
				return err
			}
			if o.status == "done" {
				total += o.debt
			}
			list = append(list, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if in.PurchaseID != 0 {
			var pick *owed
			for i := range list {
				if list[i].id == in.PurchaseID {
					pick = &list[i]
				}
			}
			switch {
			case pick == nil:
				return inputErr("Phiếu nhập không thuộc nhà cung cấp này")
			case pick.status != "done":
				return inputErr("%s đã hủy, không trừ tiền vào được", pick.code)
			case in.Amount > pick.debt:
				return inputErr("%s chỉ còn nợ %s", pick.code, money.Format(pick.debt))
			}
			out.Allocations = []Allocation{{PurchaseID: pick.id, PurchaseCode: pick.code, Amount: in.Amount}}
		} else {
			if total == 0 {
				return inputErr("Không còn nợ nhà cung cấp này")
			}
			if in.Amount > total {
				return inputErr("Số tiền trả %s lớn hơn số đang nợ %s", money.Format(in.Amount), money.Format(total))
			}
			left := in.Amount
			for _, o := range list {
				if left == 0 {
					break
				}
				if o.status != "done" || o.debt <= 0 {
					continue
				}
				a := min(left, o.debt)
				out.Allocations = append(out.Allocations, Allocation{PurchaseID: o.id, PurchaseCode: o.code, Amount: a})
				left -= a
			}
		}
		id, code, err := insertPayout(ctx, tx, actor.ID, now, payout{kind: "supplier", supplierID: in.SupplierID,
			amount: in.Amount, method: in.Method, note: in.Note, acct: in.BankAccountID})
		if err != nil {
			return err
		}
		out.ID, out.Code = id, code
		for _, a := range out.Allocations {
			if _, err := tx.Exec(ctx, `INSERT INTO payout_allocations (payout_id, purchase_id, amount) VALUES ($1, $2, $3)`,
				id, a.PurchaseID, a.Amount); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// payout là một phiếu chi sắp ghi: trả NCC (kind "supplier") hoặc tiền xe của phiếu nhập (kind "freight").
type payout struct {
	kind       string
	supplierID int64
	purchaseID int64
	payee      string
	amount     int64
	method     string
	note       string
	acct       *int64 // tài khoản chi chuyển khoản đã chọn; nil = mặc định
}

// insertPayout ghi phiếu chi mã PC (research R6) và nhật ký; phần chia vào phiếu nhập do nơi gọi ghi.
func insertPayout(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, p payout) (int64, string, error) {
	var xfer int64
	if p.method == MethodTransfer {
		xfer = p.amount
	}
	acct, err := bankacct.Resolve(ctx, tx, p.acct, xfer)
	var ie *bankacct.InputError
	if errors.As(err, &ie) {
		return 0, "", inputErr("%s", ie.Msg)
	}
	if err != nil {
		return 0, "", err
	}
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
	if err := tx.QueryRow(ctx, `INSERT INTO payouts (code, kind, supplier_id, purchase_id, payee, amount, method, note, created_at, created_by, bank_account_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		code, p.kind, sup, pur, strings.TrimSpace(p.payee), p.amount, p.method, strings.TrimSpace(p.note), now, actor, acct).Scan(&id); err != nil {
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
