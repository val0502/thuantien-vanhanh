package sales

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// Thu nợ theo khách (specs/003-khach-hang câu chuyện 4, tiêu chí 4.3–4.5; research R7).

// DebtOrder là một đơn còn nợ của khách.
type DebtOrder struct {
	ID        int64
	Code      string
	CreatedAt time.Time
	Debt      int64
}

// Allocation là phần tiền trừ vào một đơn.
type Allocation struct {
	OrderID int64
	Code    string
	Amount  int64
}

// CustomerReceiptInput là phiếu thu theo khách: Orders là các đơn đã tick (trống = mọi đơn còn nợ).
type CustomerReceiptInput struct {
	Method string
	Amount int64
	Orders []int64
	// Expect: PlanKey của cách chia đang hiện ("Sẽ trừ…"); khác cách chia lúc lưu thì ErrPlanChanged. Trống:
	// không kiểm (đặc tả 003 tiêu chí 4.7).
	Expect string
	// BankAccountID: tài khoản nhận khi chuyển khoản (specs/009-so-quy FR-903); nil = mặc định.
	BankAccountID *int64
}

// ErrPlanChanged: nợ của khách vừa đổi (người khác vừa thu), cách chia khác cái đã hiện.
var ErrPlanChanged = errors.New("Nợ của khách vừa đổi, xem lại")

// PlanKey viết cách chia thành chữ để so: "đơn:số,đơn:số".
func PlanKey(plan []Allocation) string {
	s := make([]string, len(plan))
	for i, a := range plan {
		s[i] = strconv.FormatInt(a.OrderID, 10) + ":" + strconv.FormatInt(a.Amount, 10)
	}
	return strings.Join(s, ",")
}

// CustomerDebtOrders: các đơn chưa hủy còn nợ mà khách custID đứng tên, cũ trước.
func CustomerDebtOrders(ctx context.Context, c db.Conn, custID int64) ([]DebtOrder, error) {
	return debtOrders(ctx, c, custID, false)
}

func debtOrders(ctx context.Context, c db.Conn, custID int64, lock bool) ([]DebtOrder, error) {
	if lock {
		// Khóa các đơn của khách theo thứ tự lập rồi mới đọc nợ: hai người thu cùng lúc không trừ quá nợ.
		if _, err := c.Exec(ctx, `SELECT id FROM sale_orders WHERE customer_id = $1 AND status <> $2
			ORDER BY created_at, id FOR UPDATE`, custID, StatusCancelled); err != nil {
			return nil, err
		}
	}
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.created_at, b.debt FROM sale_orders o
		JOIN sale_order_balances b ON b.order_id = o.id
		WHERE o.customer_id = $1 AND o.status <> $2 AND b.debt > 0 ORDER BY o.created_at, o.id`, custID, StatusCancelled)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DebtOrder, error) {
		var d DebtOrder
		err := r.Scan(&d.ID, &d.Code, &d.CreatedAt, &d.Debt)
		return d, err
	})
}

// PlanCustomerReceipt chia amount vào các đơn còn nợ orders (cũ trước): picked trống thì mọi đơn, có thì chỉ
// các đơn đó, vẫn theo thứ tự cũ trước. Mỗi đơn trừ tối đa số còn nợ của nó. Hàm thuần: khung thu nợ dùng để
// ghi "Sẽ trừ…", AddCustomerReceipt dùng để lập phiếu, nên hai bên khớp nhau.
func PlanCustomerReceipt(orders []DebtOrder, picked []int64, amount int64) ([]Allocation, error) {
	if amount <= 0 {
		return nil, inputErr("Số tiền thu phải lớn hơn 0 đồng")
	}
	use := orders
	if len(picked) > 0 {
		want := map[int64]bool{}
		for _, id := range picked {
			want[id] = true
		}
		use = nil
		for _, o := range orders {
			if want[o.ID] {
				use = append(use, o)
				delete(want, o.ID)
			}
		}
		if len(want) > 0 {
			return nil, inputErr("Đơn đã chọn không còn nợ")
		}
	}
	var total int64
	for _, o := range use {
		total += o.Debt
	}
	if total == 0 {
		return nil, inputErr("Không còn nợ để thu")
	}
	if amount > total {
		of := ""
		if len(picked) > 0 {
			of = " của các đơn đã chọn"
		}
		return nil, inputErr("Thu %s lớn hơn số còn nợ %s%s", money.Format(amount), money.Format(total), of)
	}
	var plan []Allocation
	for _, o := range use {
		if amount == 0 {
			break
		}
		a := min(amount, o.Debt)
		plan = append(plan, Allocation{OrderID: o.ID, Code: o.Code, Amount: a})
		amount -= a
	}
	return plan, nil
}

// AddCustomerReceipt thu nợ khách custID: khóa các đơn của khách, chia tiền như PlanCustomerReceipt, mỗi đơn
// được trừ một phiếu TN (AddReceipt của 002), cùng lúc, cùng hình thức, trong một giao dịch: một phiếu lỗi thì
// không phiếu nào được lưu. Không có khách: customers.ErrNotFound; dữ liệu sai: *InputError.
func AddCustomerReceipt(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, custID int64, in CustomerReceiptInput) ([]Receipt, error) {
	if err := auth.Require(actor, auth.PermSell, "thu tiền"); err != nil {
		return nil, err
	}
	if in.Method != MethodCash && in.Method != MethodTransfer {
		return nil, inputErr("Hình thức thu phải là tiền mặt hoặc chuyển khoản")
	}
	if in.Amount <= 0 {
		return nil, inputErr("Số tiền thu phải lớn hơn 0 đồng")
	}
	var out []Receipt
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code string
		err := tx.QueryRow(ctx, `SELECT code FROM customers WHERE id = $1`, custID).Scan(&code)
		if errors.Is(err, pgx.ErrNoRows) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		debts, err := debtOrders(ctx, tx, custID, true)
		if err != nil {
			return err
		}
		have := map[int64]bool{}
		for _, d := range debts {
			have[d.ID] = true
		}
		for _, id := range in.Orders {
			if have[id] {
				continue
			}
			var oc string
			if err := tx.QueryRow(ctx, `SELECT code FROM sale_orders WHERE id = $1`, id).Scan(&oc); errors.Is(err, pgx.ErrNoRows) {
				return inputErr("Không có đơn đã chọn")
			} else if err != nil {
				return err
			}
			return inputErr("%s không phải đơn còn nợ của %s", oc, code)
		}
		if len(debts) == 0 {
			return inputErr("Khách %s không còn nợ", code)
		}
		plan, err := PlanCustomerReceipt(debts, in.Orders, in.Amount)
		if err != nil {
			if in.Expect != "" {
				return ErrPlanChanged // đã hiện cách chia được mà giờ không chia được: nợ vừa đổi
			}
			return err
		}
		if in.Expect != "" && in.Expect != PlanKey(plan) {
			return ErrPlanChanged
		}
		for _, a := range plan {
			r, err := AddReceipt(ctx, tx, actor, now, a.OrderID, ReceiptInput{Method: in.Method, Amount: a.Amount, BankAccountID: in.BankAccountID})
			if err != nil {
				return err
			}
			out = append(out, *r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
