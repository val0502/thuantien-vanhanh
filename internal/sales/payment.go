package sales

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// Thu tiền và bán nợ (câu chuyện 4; FR-025–FR-029; research R7).

// Hình thức một khoản thu (data-model.md receipts.method).
const (
	MethodCash     = "cash"
	MethodTransfer = "transfer"
)

// Hình thức trả lúc bán của một đơn (tiêu chí 4.1, 4.2, 4.4).
const (
	PayNone     = ""     // chưa trả đồng nào (bán nợ toàn bộ)
	PayCash     = "cash" // chỉ tiền mặt
	PayTransfer = "transfer"
	PayMixed    = "mixed" // tiền mặt và chuyển khoản
)

// PaymentMethod là hình thức trả lúc bán, theo các khoản đã tính vào đơn.
func (o *Order) PaymentMethod() string {
	switch {
	case o.PaidCash > 0 && o.PaidTransfer > 0:
		return PayMixed
	case o.PaidCash > 0:
		return PayCash
	case o.PaidTransfer > 0:
		return PayTransfer
	}
	return PayNone
}

// applyPayment tính khoản trả lúc bán từ tiền mặt khách đưa và chuyển khoản (FR-025): chuyển khoản không
// vượt khách cần trả; tiền mặt dư thành tiền thối.
func applyPayment(o *Order, cash, transfer int64) error {
	if cash < 0 || transfer < 0 {
		return inputErr("Tiền khách trả không được âm")
	}
	if cash > maxAmount {
		return inputErr("Tiền mặt quá lớn, kiểm lại số tiền")
	}
	due := o.AmountDue
	if transfer > due {
		return inputErr("Chuyển khoản %s lớn hơn khách cần trả %s (chỉ tiền mặt mới có tiền thối)",
			money.Format(transfer), money.Format(due))
	}
	o.PaidTransfer, o.CashGiven = transfer, cash
	o.PaidCash = min(cash, due-transfer)
	o.ChangeGiven = cash - o.PaidCash
	return nil
}

// Receipt là một phiếu thu nợ gắn với một đơn (data-model.md receipts; FR-027).
type Receipt struct {
	ID            int64
	Code          string
	OrderID       int64
	Method        string
	Amount        int64
	CreatedAt     time.Time
	CreatedBy     int64
	CreatedByName string
	Courier       string // người giao của chuyến phiếu ghi (tài xế, Xe ngoài là người chở); "" = phiếu thường
}

// ReceiptInput là dữ liệu lập phiếu thu.
type ReceiptInput struct {
	Method string // MethodCash, MethodTransfer
	Amount int64  // > 0, ≤ còn nợ
	TripID *int64 // chuyến giao của đơn khi thu từ trang Chờ giao (004 R7: biết người giao); nil = không
	// BankAccountID: tài khoản nhận khi chuyển khoản (009 FR-903); nil = mặc định.
	BankAccountID *int64
}

// AddReceipt lập phiếu thu cho đơn orderID (FR-027): khóa đơn rồi mới đọc còn nợ (R7), nên nhiều người thu
// cùng lúc không vượt nợ; mã TN, ghi nhật ký. Cần quyền bán hàng. Số tiền sai hoặc quá nợ trả *InputError;
// không có đơn trả ErrNotFound.
func AddReceipt(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in ReceiptInput) (*Receipt, error) {
	if err := auth.Require(actor, auth.PermSell, "thu tiền"); err != nil {
		return nil, err
	}
	if in.Method != MethodCash && in.Method != MethodTransfer {
		return nil, inputErr("Hình thức thu phải là tiền mặt hoặc chuyển khoản")
	}
	if in.Amount <= 0 {
		return nil, inputErr("Số tiền thu phải lớn hơn 0 đồng")
	}
	r := &Receipt{OrderID: orderID, Method: in.Method, Amount: in.Amount, CreatedAt: now, CreatedBy: actor.ID,
		CreatedByName: actor.Username}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code string
		err := tx.QueryRow(ctx, `SELECT code FROM sale_orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&code)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var debt int64
		if err := tx.QueryRow(ctx, `SELECT debt FROM sale_order_balances WHERE order_id = $1`, orderID).Scan(&debt); err != nil {
			return err
		}
		if in.Amount > debt {
			if debt == 0 {
				return inputErr("Đơn %s không còn nợ", code)
			}
			return inputErr("Thu %s lớn hơn số còn nợ %s của đơn %s", money.Format(in.Amount), money.Format(debt), code)
		}
		if in.TripID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delivery_trips WHERE id = $1 AND order_id = $2)`, *in.TripID, orderID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return inputErr("Phiếu thu ghi chuyến của đơn khác, không lập được")
			}
		}
		var xfer int64
		if in.Method == MethodTransfer {
			xfer = in.Amount
		}
		acct, err := resolveAcct(ctx, tx, in.BankAccountID, xfer)
		if err != nil {
			return err
		}
		if r.Code, err = nextCode(ctx, tx, "TN"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO receipts (code, order_id, method, amount, created_at, created_by, trip_id, bank_account_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, r.Code, orderID, in.Method, in.Amount, now, actor.ID, in.TripID, acct).Scan(&r.ID); err != nil {
			return err
		}
		text := fmt.Sprintf("%s thu %s cho đơn %s (%s), còn nợ %s", r.Code, money.Format(in.Amount), code,
			methodText(in.Method), money.Format(debt-in.Amount))
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Receipt,
			EntityID: r.ID, New: audit.Snapshot(text, map[string]any{
				"code": r.Code, "order_id": orderID, "method": in.Method, "amount": in.Amount, "debt_before": debt,
			})})
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

func methodText(m string) string {
	if m == MethodTransfer {
		return "chuyển khoản"
	}
	return "tiền mặt"
}

// receipts đọc các phiếu thu của đơn, cũ trước.
func receipts(ctx context.Context, c db.Conn, orderID int64) ([]Receipt, error) {
	rows, err := c.Query(ctx, `SELECT r.id, r.code, r.order_id, r.method, r.amount, r.created_at, r.created_by, u.username,
			COALESCE(d.name, t.carrier, '')
		FROM receipts r JOIN users u ON u.id = r.created_by
		LEFT JOIN delivery_trips t ON t.id = r.trip_id LEFT JOIN employees d ON d.id = t.driver_id
		WHERE r.order_id = $1 ORDER BY r.id`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Receipt, error) {
		var r Receipt
		err := row.Scan(&r.ID, &r.Code, &r.OrderID, &r.Method, &r.Amount, &r.CreatedAt, &r.CreatedBy, &r.CreatedByName, &r.Courier)
		return r, err
	})
}

// DebtFilter lọc danh sách đơn còn nợ theo ngày bán, tính cả hai ngày đầu cuối; ngày tính theo múi giờ
// của From, To (trang web truyền giờ Việt Nam). Rỗng = không giới hạn phía đó.
type DebtFilter struct {
	From, To time.Time
}

// DebtRow là một đơn còn nợ (FR-028).
type DebtRow struct {
	OrderID   int64
	Code      string
	CreatedAt time.Time
	Seller    string
	AmountDue int64
	Paid      int64 // đã trả lúc bán + phiếu thu + tiền trả hàng trừ nợ
	Debt      int64
}

// DebtList là danh sách đơn còn nợ, mới nhất trước, và tổng còn nợ.
type DebtList struct {
	Rows  []DebtRow
	Total int64
}

// Debts đọc các đơn còn nợ (view sale_order_balances, debt > 0; FR-026, FR-028).
func Debts(ctx context.Context, c db.Conn, f DebtFilter) (*DebtList, error) {
	var from, to *time.Time
	if !f.From.IsZero() {
		d := dayStart(f.From)
		from = &d
	}
	if !f.To.IsZero() {
		d := dayStart(f.To).AddDate(0, 0, 1)
		to = &d
	}
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.created_at, coalesce(u.username, o.seller_name, ''), b.amount_due, b.amount_due - b.debt, b.debt
		FROM sale_order_balances b JOIN sale_orders o ON o.id = b.order_id LEFT JOIN users u ON u.id = o.seller_id
		WHERE b.debt > 0 AND ($1::timestamptz IS NULL OR o.created_at >= $1) AND ($2::timestamptz IS NULL OR o.created_at < $2)
		ORDER BY o.created_at DESC, o.id DESC`, from, to)
	if err != nil {
		return nil, err
	}
	l := &DebtList{}
	l.Rows, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (DebtRow, error) {
		var r DebtRow
		err := row.Scan(&r.OrderID, &r.Code, &r.CreatedAt, &r.Seller, &r.AmountDue, &r.Paid, &r.Debt)
		return r, err
	})
	if err != nil {
		return nil, err
	}
	for _, r := range l.Rows {
		l.Total += r.Debt
	}
	return l, nil
}

// dayStart là 0 giờ ngày của t, theo múi giờ của t.
func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
