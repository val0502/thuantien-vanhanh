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
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/inventory"
	"thuantien/internal/money"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Phiếu đổi trả (câu chuyện 6 sửa 20/12/2026; FR-040–FR-043; research R5; data-model.md sale_returns,
// return_lines, sale_lines.return_id). Đơn gốc giữ nguyên; phiếu ghi hàng trả, hàng mới, chênh.

// ReturnLineInput là một dòng trả: dòng của đơn gốc (hoặc hàng mới của phiếu trước) và số lượng trả.
type ReturnLineInput struct {
	SaleLineID int64
	Qty        *big.Rat
}

// ReturnInput là dữ liệu lập phiếu đổi trả. NewLines là hàng mới lấy (có thể không có). Chênh dương: khách
// trả thêm bằng Cash (tiền mặt khách đưa, dư thì thối) và Transfer. Chênh âm: số hoàn trừ nợ đơn gốc
// trước, phần dư chia vào RefundCash, RefundTransfer; cả hai bằng 0 thì hoàn hết bằng tiền mặt.
type ReturnInput struct {
	Lines          []ReturnLineInput
	NewLines       []LineInput
	Cash           int64
	Transfer       int64
	RefundCash     int64
	RefundTransfer int64
	Reason         string // bắt buộc khi có dòng trả quá số ngày được trả
	// BankAccountID: tài khoản nhận trả thêm, chi hoàn chuyển khoản (009 FR-903); nil = mặc định.
	BankAccountID *int64
}

// Return là một phiếu đổi trả.
type Return struct {
	ID             int64
	Code           string
	OrderID        int64
	OrderCode      string
	OrderCreatedAt time.Time
	Customer       *customers.Ref // bản chép khách lúc bán của đơn gốc; nil = khách lẻ (003 câu chuyện 7)
	CreatedAt      time.Time
	CreatedByName  string
	GoodsAmount    int64 // tiền hàng trả trước phần chặn
	RoundingAdj    int64 // phần chặn (≤ 0, FR-041)
	FeePct         *big.Rat
	FeeAmount      int64
	RefundTotal    int64 // tiền trả = tiền hàng trả + phần chặn − phí
	NewGoodsTotal  int64 // tiền hàng mới
	// Chênh dương (FR-042): khách trả thêm (làm tròn), đã trả lúc lập phiếu.
	ExtraDue         int64
	ExtraRoundingAdj int64
	PaidCash         int64
	PaidTransfer     int64
	CashGiven        int64
	ChangeGiven      int64
	// Chênh âm: số hoàn chia vào trừ nợ đơn gốc, tiền mặt, chuyển khoản.
	AppliedToDebt  int64
	RefundCash     int64
	RefundTransfer int64
	Late           bool
	Reason         string
	Lines          []ReturnLine
	NewLines       []Line
	// Blocked: chỉ khi xem trước (PreviewReturn), lý do không lưu được (khách lẻ trả thiếu, đặc tả 003 câu
	// chuyện 10); lưu thật thì là lỗi nhập.
	Blocked string
}

// MsgRetailExchange: khách lẻ đổi hàng phải trả đủ phần trả thêm (đặc tả 003 quyết định 20, FR-104).
const MsgRetailExchange = "Khách lẻ phải trả đủ %s mới lưu được phiếu đổi trả"

// CustomerOwes là số khách còn thiếu cửa hàng sau phiếu này (phần trả thêm chưa trả; đặc tả 003 tiêu chí 10.1).
func (r *Return) CustomerOwes() int64 { return max(0, r.ExtraDue-r.PaidCash-r.PaidTransfer) }

// ShopOwes là số cửa hàng còn thiếu (phải hoàn) khách trong phiếu này.
func (r *Return) ShopOwes() int64 { return r.RefundCash + r.RefundTransfer }

// Diff là chênh = tiền hàng mới − tiền trả (FR-042).
func (r *Return) Diff() int64 { return r.NewGoodsTotal - r.RefundTotal }

// Refund là số hoàn khách (chênh âm), gồm phần trừ nợ đơn gốc.
func (r *Return) Refund() int64 { return r.AppliedToDebt + r.RefundCash + r.RefundTransfer }

// ReturnLine là một dòng trả; UnitPrice là giá bán thực (FR-020) một đơn vị, làm tròn đồng.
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

// ReturnableLines đọc mọi dòng trả được của đơn orderID: dòng của đơn, rồi hàng mới của các phiếu đổi trả
// (tiêu chí 6.12), cùng số đã trả.
func ReturnableLines(ctx context.Context, c db.Conn, orderID int64) ([]Line, error) {
	return readLines(ctx, c, "order_id = $1", orderID)
}

// soldLine là dòng trả được của đơn gốc đọc lúc lập phiếu (đã khóa đơn).
type soldLine struct {
	qty, returned       *big.Rat
	net, returnedAmount int64     // thành tiền − phần chia giảm đơn; tiền đã trả của dòng
	soldAt              time.Time // ngày bán: của đơn, hoặc của phiếu đã lấy hàng mới này (FR-043)
	product             int64
}

// CreateReturn lập phiếu đổi trả cho đơn orderID. Khóa đơn trước khi đọc số đã trả, còn nợ (R7), nên hai
// người lập cùng lúc không vượt số đã bán, không trừ nợ hai lần, không lọt vào đơn đang bị hủy.
func CreateReturn(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in ReturnInput) (*Return, error) {
	return createReturn(ctx, c, actor, now, orderID, in, retOpts{})
}

// retOpts là tùy chọn nội bộ của createReturn.
type retOpts struct {
	trial bool // xem trước: khách lẻ trả thiếu thì ghi r.Blocked thay vì báo lỗi
	// noTake: nút Khách không lấy (specs/004-giao-hang quyết định 19, 23): thu ngân bấm được dù thiết lập chỉ chủ
	// trả hàng, không phí trả hàng, không chặn theo số ngày được trả (hàng chưa rời cửa hàng).
	noTake bool
	// transfer: tiền hoàn mặc định (khi không ghi số) là chuyển khoản thay vì tiền mặt.
	transfer bool
}

// createReturn lập phiếu theo o.
func createReturn(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in ReturnInput, o retOpts) (*Return, error) {
	if err := auth.Require(actor, auth.PermSell, "trả hàng"); err != nil {
		return nil, err
	}
	if in.RefundCash < 0 || in.RefundTransfer < 0 {
		return nil, inputErr("Tiền hoàn không được âm")
	}
	var id int64
	var blocked string
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code, status string
		var retail bool
		err := tx.QueryRow(ctx, `SELECT code, status, customer_id IS NULL FROM sale_orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&code, &status, &retail)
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
		if cfg.ReturnWho != settings.ReturnSellers && !o.noTake {
			if err := auth.Require(actor, auth.PermReturnAny, "trả hàng (chỉ chủ)"); err != nil {
				return err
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
		reason := strings.TrimSpace(in.Reason)
		late := false
		for _, lid := range order {
			late = late || !o.noTake && daysBetween(lines[lid].soldAt, now) > cfg.ReturnDays
		}
		if late {
			if err := auth.Require(actor, auth.PermReturnAny, "trả hàng quá hạn"); err != nil {
				return err
			}
			if reason == "" {
				return inputErr("Đơn %s có hàng bán quá %d ngày: phải ghi lý do trả hàng", code, cfg.ReturnDays)
			}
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
		// Phần chặn (FR-041): tổng tiền hàng trả của mọi phiếu không vượt (khách cần trả − thu khác) của đơn
		// gốc + tiền hàng mới của các phiếu trước.
		var limit, before int64
		if err := tx.QueryRow(ctx, `SELECT o.amount_due - o.charges_total + COALESCE(sum(x.new_goods_total), 0),
				COALESCE(sum(x.goods_amount + x.rounding_adj), 0)
			FROM sale_orders o LEFT JOIN sale_returns x ON x.order_id = o.id WHERE o.id = $1 GROUP BY o.id`, orderID).
			Scan(&limit, &before); err != nil {
			return err
		}
		capAdj := min(0, limit-before-goods)
		returned := goods + capAdj
		feePct := cfg.ReturnFeePct
		if o.noTake {
			feePct = new(big.Rat)
		}
		feeRat := new(big.Rat).Mul(new(big.Rat).SetInt64(returned), feePct)
		fee := money.Round(feeRat.Quo(feeRat, big.NewRat(100, 1)))
		total := returned - fee

		var newLines []Line
		var newTotal int64
		if len(in.NewLines) > 0 {
			if newLines, newTotal, err = buildLines(ctx, tx, in.NewLines); err != nil {
				return err
			}
			tmp := &Order{Lines: newLines}
			if err := checkFloor(tmp, actor, cfg); err != nil {
				return err
			}
		}

		r := &Return{GoodsAmount: goods, RoundingAdj: capAdj, FeeAmount: fee, RefundTotal: total, NewGoodsTotal: newTotal}
		var step int64 = 1
		mode := money.Down
		if diff := r.Diff(); diff > 0 {
			if in.RefundCash != 0 || in.RefundTransfer != 0 {
				return inputErr("Khách phải trả thêm %s, không có tiền hoàn", money.Format(diff))
			}
			step, mode = cfg.RoundingStep, cfg.RoundingMode
			if r.ExtraDue, err = money.RoundTo(diff, step, mode); err != nil {
				return err
			}
			r.ExtraRoundingAdj = r.ExtraDue - diff
			pay := &Order{AmountDue: r.ExtraDue}
			if err := applyPayment(pay, in.Cash, in.Transfer); err != nil {
				return err
			}
			r.PaidCash, r.PaidTransfer, r.CashGiven, r.ChangeGiven = pay.PaidCash, pay.PaidTransfer, pay.CashGiven, pay.ChangeGiven
			if retail && r.CustomerOwes() > 0 {
				if !o.trial {
					return inputErr(MsgRetailExchange, money.Format(r.ExtraDue))
				}
				blocked = fmt.Sprintf(MsgRetailExchange, money.Format(r.ExtraDue))
			}
		} else {
			if in.Cash != 0 || in.Transfer != 0 {
				return inputErr("Phiếu này hoàn khách %s, khách không phải trả thêm", money.Format(-diff))
			}
			// Hóa đơn phần của đơn đặt (005 research R3): phần đã trừ trả trước cũng trả về đơn đặt, không chi tiền.
			var debt int64
			if err := tx.QueryRow(ctx, `SELECT debt + booking_applied FROM sale_order_balances WHERE order_id = $1`, orderID).Scan(&debt); err != nil {
				return err
			}
			refund := -diff
			r.AppliedToDebt = min(refund, debt)
			rest := refund - r.AppliedToDebt
			r.RefundCash, r.RefundTransfer = in.RefundCash, in.RefundTransfer
			if r.RefundCash == 0 && r.RefundTransfer == 0 {
				if o.transfer {
					r.RefundTransfer = rest
				} else {
					r.RefundCash = rest
				}
			} else if r.RefundCash+r.RefundTransfer != rest {
				return inputErr("Tiền hoàn (tiền mặt %s, chuyển khoản %s) phải cộng đúng %s",
					money.Format(r.RefundCash), money.Format(r.RefundTransfer), money.Format(rest))
			}
		}

		acct, err := resolveAcct(ctx, tx, in.BankAccountID, r.PaidTransfer+r.RefundTransfer)
		if err != nil {
			return err
		}
		rcode, err := nextCode(ctx, tx, "TR")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO sale_returns (code, order_id, created_at, created_by, goods_amount,
				rounding_adj, fee_pct, fee_amount, refund_total, new_goods_total, extra_due, extra_rounding_step,
				extra_rounding_mode, extra_rounding_adj, paid_cash, paid_transfer, cash_given, change_given,
				applied_to_debt, refund_cash, refund_transfer, late, reason, bank_account_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
			RETURNING id`,
			rcode, orderID, now, actor.ID, goods, capAdj, db.Dec(feePct), fee, total, newTotal, r.ExtraDue, step,
			string(mode), r.ExtraRoundingAdj, r.PaidCash, r.PaidTransfer, r.CashGiven, r.ChangeGiven, r.AppliedToDebt,
			r.RefundCash, r.RefundTransfer, late, reason, acct).Scan(&id); err != nil {
			return err
		}
		// Khóa tồn mọi hàng của phiếu (trả và lấy mới) một lần, theo mã tăng dần (006 plan "Thứ tự khóa").
		stockIDs := make([]int64, 0, len(order)+len(newLines))
		for _, lid := range order {
			stockIDs = append(stockIDs, lines[lid].product)
		}
		for _, l := range newLines {
			stockIDs = append(stockIDs, l.ProductID)
		}
		if err := inventory.Lock(ctx, tx, stockIDs); err != nil {
			return err
		}
		for _, lid := range order {
			if _, err := tx.Exec(ctx, `INSERT INTO return_lines (return_id, sale_line_id, qty, amount) VALUES ($1, $2, $3, $4)`,
				id, lid, db.Dec(want[lid]), amounts[lid]); err != nil {
				return err
			}
		}
		if err := restockReturn(ctx, tx, actor.ID, id); err != nil {
			return err
		}
		if err := insertLines(ctx, tx, actor.ID, orderID, &id, newLines); err != nil {
			return err
		}
		// Trả hết hàng của đơn có giao: nhật ký chuyến (004 quyết định 24); thẻ rời trang Chờ giao.
		var left bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_lines l WHERE l.order_id = $1 AND l.qty >
				COALESCE((SELECT sum(r.qty) FROM return_lines r WHERE r.sale_line_id = l.id), 0))`, orderID).Scan(&left); err != nil {
			return err
		}
		if !left {
			label := "Đã trả hết hàng · " + rcode
			if o.noTake {
				label = "Khách không lấy · " + rcode + " · " + reason
			}
			if err := delivery.LogGoodsGone(ctx, tx, actor.ID, orderID, label, now); err != nil {
				return err
			}
		}
		text := fmt.Sprintf("%s đổi trả đơn %s: tiền trả %s", rcode, code, money.Format(total))
		if newTotal > 0 {
			text += fmt.Sprintf(", hàng mới %s", money.Format(newTotal))
		}
		if r.ExtraDue > 0 {
			text += fmt.Sprintf(", khách trả thêm %s (tiền mặt %s, chuyển khoản %s)", money.Format(r.ExtraDue),
				money.Format(r.PaidCash), money.Format(r.PaidTransfer))
		} else {
			text += fmt.Sprintf(", hoàn %s (trừ nợ %s, tiền mặt %s, chuyển khoản %s)", money.Format(r.Refund()),
				money.Format(r.AppliedToDebt), money.Format(r.RefundCash), money.Format(r.RefundTransfer))
		}
		if fee > 0 {
			text += ", phí " + money.Format(fee)
		}
		if late {
			text += ", quá hạn, lý do: " + reason
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.SaleReturn,
			EntityID: id, New: audit.Snapshot(text, map[string]any{
				"code": rcode, "order_id": orderID, "goods_amount": goods, "rounding_adj": capAdj, "fee_amount": fee,
				"refund_total": total, "new_goods_total": newTotal, "new_lines": len(newLines), "extra_due": r.ExtraDue,
				"paid_cash": r.PaidCash, "paid_transfer": r.PaidTransfer, "applied_to_debt": r.AppliedToDebt,
				"refund_cash": r.RefundCash, "refund_transfer": r.RefundTransfer, "late": late, "reason": reason,
			})})
	})
	if err != nil {
		return nil, err
	}
	out, err := GetReturn(ctx, c, id)
	if err != nil {
		return nil, err
	}
	out.Blocked = blocked
	return out, nil
}

// daysBetween: số ngày lịch từ lúc bán tới now, theo múi giờ của now.
// DaysSince như daysBetween, cho màn hình (khung chọn hóa đơn ghi "quá N ngày").
func DaysSince(soldAt, now time.Time) int { return daysBetween(soldAt, now) }

func daysBetween(soldAt, now time.Time) int {
	y1, m1, d1 := soldAt.In(now.Location()).Date()
	y2, m2, d2 := now.Date()
	a, b := time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC), time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// soldLines đọc các dòng trả được của đơn gốc (dòng đơn và hàng mới của các phiếu) cùng số, tiền đã trả,
// ngày bán.
func soldLines(ctx context.Context, tx pgx.Tx, orderID int64) (map[int64]*soldLine, error) {
	rows, err := tx.Query(ctx, `SELECT l.id, l.qty, l.amount - l.order_discount_share,
			COALESCE(sum(r.qty), 0), COALESCE(sum(r.amount), 0), COALESCE(x.created_at, o.created_at), l.product_id
		FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id LEFT JOIN sale_returns x ON x.id = l.return_id
			LEFT JOIN return_lines r ON r.sale_line_id = l.id
		WHERE l.order_id = $1 GROUP BY l.id, x.created_at, o.created_at`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*soldLine{}
	for rows.Next() {
		var id int64
		var qty, returned db.Decimal
		l := &soldLine{}
		if err := rows.Scan(&id, &qty, &l.net, &returned, &l.returnedAmount, &l.soldAt, &l.product); err != nil {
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

// GetReturn đọc phiếu đổi trả id.
func GetReturn(ctx context.Context, c db.Conn, id int64) (*Return, error) {
	r := &Return{ID: id}
	var pct db.Decimal
	var custID *int64
	var cc, cn, cp, ca *string
	err := c.QueryRow(ctx, `SELECT r.code, r.order_id, o.code, o.created_at, r.created_at, u.username, r.goods_amount,
			r.rounding_adj, r.fee_pct, r.fee_amount, r.refund_total, r.new_goods_total, r.extra_due, r.extra_rounding_adj,
			r.paid_cash, r.paid_transfer, r.cash_given, r.change_given, r.applied_to_debt, r.refund_cash, r.refund_transfer,
			r.late, r.reason, o.customer_id, o.customer_code, o.customer_name, o.customer_phone, o.customer_address
		FROM sale_returns r JOIN sale_orders o ON o.id = r.order_id JOIN users u ON u.id = r.created_by
		WHERE r.id = $1`, id).Scan(&r.Code, &r.OrderID, &r.OrderCode, &r.OrderCreatedAt, &r.CreatedAt, &r.CreatedByName,
		&r.GoodsAmount, &r.RoundingAdj, &pct, &r.FeeAmount, &r.RefundTotal, &r.NewGoodsTotal, &r.ExtraDue,
		&r.ExtraRoundingAdj, &r.PaidCash, &r.PaidTransfer, &r.CashGiven, &r.ChangeGiven, &r.AppliedToDebt, &r.RefundCash,
		&r.RefundTransfer, &r.Late, &r.Reason, &custID, &cc, &cn, &cp, &ca)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.FeePct = pct.Rat
	if custID != nil && cc != nil {
		r.Customer = &customers.Ref{ID: *custID, Code: *cc, Name: *cn, Phone: *cp, Address: *ca}
	}
	rows, err := c.Query(ctx, `SELECT rl.sale_line_id, l.product_code, l.product_name, l.unit_name, rl.qty, rl.amount,
			l.amount - l.order_discount_share, l.qty
		FROM return_lines rl JOIN sale_lines l ON l.id = rl.sale_line_id WHERE rl.return_id = $1 ORDER BY rl.id`, id)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	r.NewLines, err = readLines(ctx, c, "return_id = $1", id)
	return r, err
}

// ratText viết số lượng kiểu Việt Nam (17,5).
func ratText(r *big.Rat) string {
	s, _ := units.FormatDecimal(r)
	return s
}
