package sales

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Trả hàng, đổi hàng (câu chuyện 6; FR-040–FR-043; research R5; data-model.md sale_returns, return_lines).

// ReturnLineInput là một dòng trả: dòng của đơn gốc và số lượng trả (đơn vị của dòng đó).
type ReturnLineInput struct {
	SaleLineID int64
	Qty        *big.Rat
}

// ReturnInput là dữ liệu lập phiếu trả. Phần dư sau khi trừ nợ đơn gốc chia vào tiền mặt, chuyển khoản,
// giữ để trừ vào đơn mới (Credit); cả ba bằng 0 thì hoàn hết bằng tiền mặt.
type ReturnInput struct {
	Lines          []ReturnLineInput
	RefundCash     int64
	RefundTransfer int64
	Credit         int64
	Reason         string // bắt buộc khi quá số ngày được trả
}

// Return là một phiếu trả.
type Return struct {
	ID             int64
	Code           string
	OrderID        int64
	OrderCode      string
	OrderCreatedAt time.Time
	CreatedAt      time.Time
	CreatedByName  string
	GoodsAmount    int64
	RoundingAdj    int64
	FeePct         *big.Rat
	FeeAmount      int64
	RefundTotal    int64
	AppliedToDebt  int64
	RefundCash     int64
	RefundTransfer int64
	CreditAmount   int64
	Late           bool
	Reason         string
	Lines          []ReturnLine
}

// ReturnLine là một dòng phiếu trả; UnitPrice là giá bán thực (FR-020) một đơn vị, làm tròn đồng.
type ReturnLine struct {
	SaleLineID  int64
	ProductCode string
	ProductName string
	UnitName    string
	Qty         *big.Rat
	UnitPrice   int64
	Amount      int64
}

// Returnable là số còn trả được của dòng (số bán − đã trả).
func (l Line) Returnable() *big.Rat {
	r := new(big.Rat).Set(l.Qty)
	if l.ReturnedQty != nil {
		r.Sub(r, l.ReturnedQty)
	}
	return r
}

// soldLine là dòng đơn gốc đọc lúc trả hàng (đã khóa đơn).
type soldLine struct {
	qty, returned       *big.Rat
	net, returnedAmount int64 // thành tiền − phần chia giảm đơn; tiền đã trả của dòng
}

// CreateReturn lập phiếu trả cho đơn orderID. Khóa đơn trước khi đọc số đã trả, còn nợ (R7), nên hai
// người trả cùng lúc không vượt số đã bán, và không lọt vào đơn đang bị hủy.
func CreateReturn(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in ReturnInput) (*Return, error) {
	if err := auth.Require(actor, auth.PermSell, "trả hàng"); err != nil {
		return nil, err
	}
	if in.RefundCash < 0 || in.RefundTransfer < 0 || in.Credit < 0 {
		return nil, inputErr("Tiền hoàn không được âm")
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code, status string
		var soldAt time.Time
		err := tx.QueryRow(ctx, `SELECT code, status, created_at FROM sale_orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&code, &status, &soldAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == StatusCancelled {
			return inputErr("Đơn %s đã hủy, không trả hàng được", code)
		}
		cfg, err := settings.Sales(ctx, tx)
		if err != nil {
			return err
		}
		if cfg.ReturnWho != settings.ReturnSellers {
			if err := auth.Require(actor, auth.PermReturnAny, "trả hàng (chỉ chủ)"); err != nil {
				return err
			}
		}
		reason := strings.TrimSpace(in.Reason)
		late := daysBetween(soldAt, now) > cfg.ReturnDays
		if late {
			if err := auth.Require(actor, auth.PermReturnAny, "trả hàng quá hạn"); err != nil {
				return err
			}
			if reason == "" {
				return inputErr("Đơn %s bán quá %d ngày: phải ghi lý do trả hàng", code, cfg.ReturnDays)
			}
		}

		lines, err := soldLines(ctx, tx, orderID)
		if err != nil {
			return err
		}
		want, order, err := groupReturnLines(in.Lines, lines, code)
		if err != nil {
			return err
		}
		amounts := map[int64]int64{}
		var goods int64
		for _, lid := range order {
			l, q := lines[lid], want[lid]
			if q.Cmp(new(big.Rat).Sub(l.qty, l.returned)) == 0 { // trả hết phần còn lại: đúng số còn lại (R5)
				amounts[lid] = l.net - l.returnedAmount
			} else {
				share := new(big.Rat).Mul(new(big.Rat).SetInt64(l.net), q)
				amounts[lid] = money.Round(share.Quo(share, l.qty))
			}
			goods += amounts[lid]
		}
		rounded, err := money.RoundTo(goods, cfg.RoundingStep, cfg.RoundingMode)
		if err != nil {
			return err
		}
		feeRat := new(big.Rat).Mul(new(big.Rat).SetInt64(rounded), cfg.ReturnFeePct)
		fee := money.Round(feeRat.Quo(feeRat, big.NewRat(100, 1)))
		total := rounded - fee

		var debt int64
		if err := tx.QueryRow(ctx, `SELECT debt FROM sale_order_balances WHERE order_id = $1`, orderID).Scan(&debt); err != nil {
			return err
		}
		applied := min(total, debt)
		rest := total - applied
		cash, transfer, credit := in.RefundCash, in.RefundTransfer, in.Credit
		if cash == 0 && transfer == 0 && credit == 0 {
			cash = rest
		} else if cash+transfer+credit != rest {
			return inputErr("Tiền hoàn (tiền mặt %s, chuyển khoản %s, giữ cho đơn mới %s) phải cộng đúng %s",
				money.Format(cash), money.Format(transfer), money.Format(credit), money.Format(rest))
		}

		rcode, err := nextCode(ctx, tx, "TR")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO sale_returns (code, order_id, created_at, created_by, goods_amount,
				rounding_adj, fee_pct, fee_amount, refund_total, applied_to_debt, refund_cash, refund_transfer,
				credit_amount, late, reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) RETURNING id`,
			rcode, orderID, now, actor.ID, goods, rounded-goods, db.Dec(cfg.ReturnFeePct), fee, total, applied,
			cash, transfer, credit, late, reason).Scan(&id); err != nil {
			return err
		}
		for _, lid := range order {
			if _, err := tx.Exec(ctx, `INSERT INTO return_lines (return_id, sale_line_id, qty, amount) VALUES ($1, $2, $3, $4)`,
				id, lid, db.Dec(want[lid]), amounts[lid]); err != nil {
				return err
			}
		}
		text := fmt.Sprintf("%s trả hàng đơn %s: tiền trả %s (trừ nợ %s, tiền mặt %s, chuyển khoản %s, giữ cho đơn mới %s)",
			rcode, code, money.Format(total), money.Format(applied), money.Format(cash), money.Format(transfer), money.Format(credit))
		if fee > 0 {
			text += ", phí " + money.Format(fee)
		}
		if late {
			text += ", quá hạn, lý do: " + reason
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.SaleReturn,
			EntityID: id, New: audit.Snapshot(text, map[string]any{
				"code": rcode, "order_id": orderID, "goods_amount": goods, "fee_amount": fee, "refund_total": total,
				"applied_to_debt": applied, "refund_cash": cash, "refund_transfer": transfer, "credit_amount": credit,
				"late": late, "reason": reason,
			})})
	})
	if err != nil {
		return nil, err
	}
	return GetReturn(ctx, c, id)
}

// daysBetween: số ngày lịch từ lúc bán tới now, theo múi giờ của now.
func daysBetween(soldAt, now time.Time) int {
	y1, m1, d1 := soldAt.In(now.Location()).Date()
	y2, m2, d2 := now.Date()
	a, b := time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC), time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// soldLines đọc các dòng đơn gốc cùng số, tiền đã trả.
func soldLines(ctx context.Context, tx pgx.Tx, orderID int64) (map[int64]*soldLine, error) {
	rows, err := tx.Query(ctx, `SELECT l.id, l.qty, l.amount - l.order_discount_share,
			COALESCE(sum(r.qty), 0), COALESCE(sum(r.amount), 0)
		FROM sale_lines l LEFT JOIN return_lines r ON r.sale_line_id = l.id
		WHERE l.order_id = $1 GROUP BY l.id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*soldLine{}
	for rows.Next() {
		var id int64
		var qty, returned db.Decimal
		l := &soldLine{}
		if err := rows.Scan(&id, &qty, &l.net, &returned, &l.returnedAmount); err != nil {
			return nil, err
		}
		l.qty, l.returned = qty.Rat, returned.Rat
		out[id] = l
	}
	return out, rows.Err()
}

// groupReturnLines cộng các dòng trả theo dòng đơn gốc (giữ thứ tự gặp) và kiểm số lượng.
func groupReturnLines(in []ReturnLineInput, lines map[int64]*soldLine, code string) (map[int64]*big.Rat, []int64, error) {
	if len(in) == 0 {
		return nil, nil, inputErr("Chưa chọn hàng trả")
	}
	want := map[int64]*big.Rat{}
	var order []int64
	for _, li := range in {
		if _, ok := lines[li.SaleLineID]; !ok {
			return nil, nil, inputErr("Dòng %d không thuộc đơn %s", li.SaleLineID, code)
		}
		if err := checkQty(li.Qty); err != nil {
			return nil, nil, inputErr("Số lượng trả: %v", err)
		}
		if want[li.SaleLineID] == nil {
			want[li.SaleLineID] = new(big.Rat)
			order = append(order, li.SaleLineID)
		}
		want[li.SaleLineID].Add(want[li.SaleLineID], li.Qty)
	}
	for _, lid := range order {
		l := lines[lid]
		left := new(big.Rat).Sub(l.qty, l.returned)
		if want[lid].Cmp(left) > 0 {
			return nil, nil, inputErr("Trả %s lớn hơn số còn trả được %s của dòng %d đơn %s",
				ratText(want[lid]), ratText(left), lid, code)
		}
	}
	return want, order, nil
}

// GetReturn đọc phiếu trả id.
func GetReturn(ctx context.Context, c db.Conn, id int64) (*Return, error) {
	r := &Return{ID: id}
	var pct db.Decimal
	err := c.QueryRow(ctx, `SELECT r.code, r.order_id, o.code, o.created_at, r.created_at, u.username, r.goods_amount,
			r.rounding_adj, r.fee_pct, r.fee_amount, r.refund_total, r.applied_to_debt, r.refund_cash, r.refund_transfer,
			r.credit_amount, r.late, r.reason
		FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id JOIN users u ON u.id = r.created_by
		WHERE r.id = $1`, id).Scan(&r.Code, &r.OrderID, &r.OrderCode, &r.OrderCreatedAt, &r.CreatedAt, &r.CreatedByName,
		&r.GoodsAmount, &r.RoundingAdj, &pct, &r.FeeAmount, &r.RefundTotal, &r.AppliedToDebt, &r.RefundCash,
		&r.RefundTransfer, &r.CreditAmount, &r.Late, &r.Reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.FeePct = pct.Rat
	rows, err := c.Query(ctx, `SELECT rl.sale_line_id, l.product_code, l.product_name, l.unit_name, rl.qty, rl.amount,
			l.amount - l.order_discount_share, l.qty
		FROM return_lines rl JOIN sale_lines l ON l.id = rl.sale_line_id WHERE rl.return_id = $1 ORDER BY l.position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l ReturnLine
		var qty, sold db.Decimal
		var net int64
		if err := rows.Scan(&l.SaleLineID, &l.ProductCode, &l.ProductName, &l.UnitName, &qty, &l.Amount, &net, &sold); err != nil {
			return nil, err
		}
		l.Qty = qty.Rat
		l.UnitPrice = money.Round(new(big.Rat).Quo(new(big.Rat).SetInt64(net), sold.Rat))
		r.Lines = append(r.Lines, l)
	}
	return r, rows.Err()
}

// useReturnCredit trừ tiền giữ ở phiếu trả code vào đơn o (đổi hàng, tiêu chí 6.8). Khóa phiếu trả để hai
// đơn cùng lúc không trừ một phiếu. Phiếu chỉ trừ vào một đơn chưa hủy, trừ trọn số giữ, không vượt khách
// cần trả.
func useReturnCredit(ctx context.Context, tx pgx.Tx, o *Order, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil
	}
	var id, credit int64
	err := tx.QueryRow(ctx, `SELECT id, credit_amount FROM sale_returns WHERE code = $1 FOR UPDATE`, code).Scan(&id, &credit)
	if errors.Is(err, pgx.ErrNoRows) {
		return inputErr("Không có phiếu trả %s", code)
	}
	if err != nil {
		return err
	}
	if credit == 0 {
		return inputErr("Phiếu trả %s không giữ tiền để trừ vào đơn mới", code)
	}
	var used string
	err = tx.QueryRow(ctx, `SELECT code FROM sale_orders WHERE return_credit_id = $1 AND status = 'completed'`, id).Scan(&used)
	if err == nil {
		return inputErr("Phiếu trả %s đã trừ vào đơn %s", code, used)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if credit > o.AmountDue {
		return inputErr("Tiền giữ ở phiếu trả %s là %s, lớn hơn khách cần trả %s", code, money.Format(credit), money.Format(o.AmountDue))
	}
	o.PaidReturnCredit, o.ReturnCreditID, o.ReturnCreditCode = credit, &id, code
	return nil
}

// ratText viết số lượng kiểu Việt Nam (17,5).
func ratText(r *big.Rat) string {
	s, _ := units.FormatDecimal(r)
	return s
}
