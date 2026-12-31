package sales

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// Xem, tìm đơn (câu chuyện 9; FR-060, FR-061).

// StatusDebt là bộ lọc "còn nợ" của danh sách đơn (đơn hoàn thành, còn nợ > 0).
const StatusDebt = "debt"

// DefaultPageSize là số đơn mỗi trang khi không nói rõ.
const DefaultPageSize = 50

// ListQuery là bộ lọc danh sách đơn. Trống = không lọc. Ngày tính cả hai ngày đầu cuối, theo múi giờ
// của From, To.
type ListQuery struct {
	Code     string // một phần mã đơn, không phân biệt hoa thường
	From, To time.Time
	Seller   string // tên đăng nhập người bán
	Status   string // StatusCompleted, StatusCancelled, StatusDebt
	Product  string // mã hàng có trong đơn (mã lúc bán hoặc mã hiện tại của hàng)
	Page     int    // từ 1
	PageSize int
}

// OrderRow là một đơn trong danh sách.
type OrderRow struct {
	ID        int64
	Code      string
	CreatedAt time.Time
	Seller    string
	AmountDue int64
	Paid      int64 // khách cần trả − còn nợ (đơn hủy: đã trả lúc bán + phiếu thu)
	Debt      int64
	Status    string
}

// OrderList là một trang danh sách đơn, mới nhất trước, và tổng số đơn khớp bộ lọc.
type OrderList struct {
	Rows  []OrderRow
	Total int
}

// List tìm đơn theo bộ lọc (tiêu chí 9.1), mới nhất trước, chia trang.
func List(ctx context.Context, c db.Conn, q ListQuery) (*OrderList, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if s := strings.TrimSpace(q.Code); s != "" {
		where = append(where, "upper(o.code) LIKE '%' || upper("+arg(s)+") || '%'")
	}
	if !q.From.IsZero() {
		where = append(where, "o.created_at >= "+arg(dayStart(q.From)))
	}
	if !q.To.IsZero() {
		where = append(where, "o.created_at < "+arg(dayStart(q.To).AddDate(0, 0, 1)))
	}
	if s := strings.TrimSpace(q.Seller); s != "" {
		where = append(where, "u.username = "+arg(s))
	}
	switch q.Status {
	case "":
	case StatusCompleted, StatusCancelled:
		where = append(where, "o.status = "+arg(q.Status))
	case StatusDebt:
		where = append(where, "b.debt > 0")
	default:
		return nil, inputErr("Trạng thái %q không có", q.Status)
	}
	if s := strings.TrimSpace(q.Product); s != "" {
		p := arg(s)
		where = append(where, `EXISTS (SELECT 1 FROM sale_lines l LEFT JOIN products p ON p.id = l.product_id
			WHERE l.order_id = o.id AND (upper(l.product_code) = upper(`+p+`) OR upper(p.code) = upper(`+p+`)))`)
	}
	from := `FROM sale_orders o LEFT JOIN users u ON u.id = o.seller_id JOIN sale_order_balances b ON b.order_id = o.id`
	if len(where) > 0 {
		from += " WHERE " + strings.Join(where, " AND ")
	}
	l := &OrderList{}
	if err := c.QueryRow(ctx, "SELECT count(*) "+from, args...).Scan(&l.Total); err != nil {
		return nil, err
	}
	size := q.PageSize
	if size <= 0 {
		size = DefaultPageSize
	}
	page := max(q.Page, 1)
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.created_at, coalesce(u.username, o.seller_name, ''), o.amount_due,
			b.paid_at_sale + b.receipts_total + b.returns_to_debt, b.debt, o.status `+from+
		fmt.Sprintf(" ORDER BY o.created_at DESC, o.id DESC LIMIT %d OFFSET %d", size, (page-1)*size), args...)
	if err != nil {
		return nil, err
	}
	l.Rows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (OrderRow, error) {
		var o OrderRow
		return o, r.Scan(&o.ID, &o.Code, &o.CreatedAt, &o.Seller, &o.AmountDue, &o.Paid, &o.Debt, &o.Status)
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}

// ReturnRef là một phiếu đổi trả của đơn, phần hiện ở trang xem đơn (chi tiết ở câu chuyện 6).
type ReturnRef struct {
	ID            int64
	Code          string
	CreatedAt     time.Time
	CreatedByName string
	RefundTotal   int64
	NewGoodsTotal int64
	ExtraDue      int64 // khách trả thêm (chênh dương)
	ExtraPaid     int64 // đã trả của phần trả thêm lúc lập phiếu
	Refund        int64 // số hoàn (chênh âm), gồm phần trừ nợ
	AppliedToDebt int64
}

// loadHistory đọc phiếu đổi trả và nhật ký của đơn (nhật ký đơn và các phiếu thu, cũ trước) vào o.
func loadHistory(ctx context.Context, c db.Conn, o *Order) error {
	rows, err := c.Query(ctx, `SELECT r.id, r.code, r.created_at, u.username, r.refund_total, r.new_goods_total,
			r.extra_due, r.paid_cash + r.paid_transfer, r.applied_to_debt + r.refund_cash + r.refund_transfer, r.applied_to_debt
		FROM sale_returns r JOIN users u ON u.id = r.created_by WHERE r.order_id = $1 ORDER BY r.id`, o.ID)
	if err != nil {
		return err
	}
	if o.Returns, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReturnRef, error) {
		var x ReturnRef
		return x, r.Scan(&x.ID, &x.Code, &x.CreatedAt, &x.CreatedByName, &x.RefundTotal, &x.NewGoodsTotal, &x.ExtraDue,
			&x.ExtraPaid, &x.Refund, &x.AppliedToDebt)
	}); err != nil {
		return err
	}
	if o.Log, err = audit.List(ctx, c, audit.SaleOrder, o.ID); err != nil {
		return err
	}
	for _, r := range o.Receipts {
		rl, err := audit.List(ctx, c, audit.Receipt, r.ID)
		if err != nil {
			return err
		}
		o.Log = append(o.Log, rl...)
	}
	for _, r := range o.Returns {
		rl, err := audit.List(ctx, c, audit.SaleReturn, r.ID)
		if err != nil {
			return err
		}
		o.Log = append(o.Log, rl...)
	}
	sort.SliceStable(o.Log, func(i, j int) bool { return o.Log[i].At.Before(o.Log[j].At) })
	return nil
}

// Loại chứng từ tìm theo mã (FindDoc).
const (
	DocSale   = "sale"
	DocReturn = "return"
)

var docCodeRe = regexp.MustCompile(`^(BH|TR)?(\d{1,6})$`)

// FindDoc tìm hóa đơn (BH…) hoặc phiếu đổi trả (TR…) theo mã gõ ở ô Mở đơn (AC 11.9): không phân biệt hoa
// thường, bỏ khoảng trắng; bỏ số 0 đầu được (bh12 = BH000012); chỉ có số thì là hóa đơn. Không có: ErrNotFound.
func FindDoc(ctx context.Context, c db.Conn, code string) (kind string, id int64, err error) {
	m := docCodeRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(code)))
	if m == nil {
		return "", 0, ErrNotFound
	}
	prefix, table := "BH", "sale_orders"
	kind = DocSale
	if m[1] == "TR" {
		prefix, table, kind = "TR", "sale_returns", DocReturn
	}
	full := prefix + strings.Repeat("0", 6-len(m[2])) + m[2]
	err = c.QueryRow(ctx, `SELECT id FROM `+table+` WHERE code = $1`, full).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return kind, id, err
}
