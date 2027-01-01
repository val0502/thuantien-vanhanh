// Package customers: danh bạ khách và thầu (specs/003-khach-hang). Khách và thầu chung một bảng, thầu có
// dấu IsContractor (research R1). Gói này không gọi sales: nợ, số đơn đọc thẳng bằng SQL.
package customers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/textnorm"
)

// Giới hạn độ dài (data-model.md customers), đếm ký tự sau khi bỏ khoảng trắng đầu cuối.
const (
	MaxName    = 120
	MaxPhone   = 30
	MaxAddress = 300
	// SearchLimit: số dòng tối đa của danh sách chọn ở ô Khách, ô Thầu.
	SearchLimit = 20
)

// ErrNotFound: không có khách với mã số đã cho.
var ErrNotFound = errors.New("không có khách này")

// Customer là một khách (hoặc thầu). Debt, DebtOrders, Orders, LastOrderAt tính từ các hóa đơn chưa hủy
// mà người này là khách.
type Customer struct {
	ID           int64
	Code         string
	Name         string
	Phone        string
	Address      string
	IsContractor bool
	CreatedAt    time.Time
	CreatedBy    int64

	Debt        int64
	DebtOrders  int
	Orders      int
	LastOrderAt *time.Time
}

// Input là thông tin nhập khi tạo, sửa khách.
type Input struct {
	Name         string
	Phone        string
	Address      string
	IsContractor bool
}

// InputError là lỗi dữ liệu nhập, Msg là lời báo cho người dùng.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// Lời báo về số điện thoại (specs/011-chuyen-du-lieu câu chuyện 1.3, 1.5).
const (
	MsgPhoneRequired = "Nhập số điện thoại khách. Khách không cho số thì bán khách lẻ"
	MsgPhoneForm     = "Số điện thoại phải 10 chữ số, mỗi khách một số"
)

// DuplicatePhoneError: số đã là của khách khác. Một số chỉ một khách (011 FR-1101): lỗi chặn, không lưu.
type DuplicatePhoneError struct {
	ID   int64
	Code string
	Name string
}

func (e *DuplicatePhoneError) Error() string {
	return "Số này là của " + e.Code + " " + e.Name
}

// NormalizePhone trả 10 chữ số của s (T11): bỏ khoảng trắng, chấm, gạch, ngoặc; "+84"/"84" + 9 số đổi thành
// "0" + 9 số. Trống trả "". Có dấu tách hai số (, ; /), chữ, hoặc không đúng "0" + 9 số: *InputError.
func NormalizePhone(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if strings.Trim(s, "0123456789 .-()+") != "" || strings.Count(s, "+") > 1 || strings.Contains(s[1:], "+") {
		return "", &InputError{MsgPhoneForm}
	}
	d := digits(s)
	if strings.HasPrefix(d, "84") && len(d) == 11 && (strings.HasPrefix(s, "+") || !strings.HasPrefix(d, "0")) {
		d = "0" + d[2:]
	}
	if len(d) != 10 || d[0] != '0' {
		return "", &InputError{MsgPhoneForm}
	}
	return d, nil
}

// phoneKey là chữ số của một số đã lưu, dạng +84 đổi về 0 (như phoneDigitsSQL); không kiểm dạng.
func phoneKey(s string) string {
	d := digits(s)
	if strings.HasPrefix(d, "84") && len(d) == 11 {
		return "0" + d[2:]
	}
	return d
}

// storedPhone là số lưu vào cơ sở dữ liệu: giữ cách gõ (khoảng trắng, chấm), riêng dạng +84/84 lưu dạng 0 để
// cột phone_digits so trùng đúng.
func storedPhone(typed, norm string) string {
	if norm == "" {
		return ""
	}
	if d := digits(typed); d != norm {
		return norm
	}
	return strings.TrimSpace(typed)
}

// clean bỏ khoảng trắng đầu cuối và kiểm độ dài.
func (in *Input) clean() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Address = strings.TrimSpace(in.Address)
	if in.Name == "" {
		return &InputError{"Nhập tên khách"}
	}
	for _, f := range []struct {
		what, v string
		max     int
	}{{"Tên khách", in.Name, MaxName}, {"Số điện thoại", in.Phone, MaxPhone}, {"Địa chỉ", in.Address, MaxAddress}} {
		if n := utf8.RuneCountInString(f.v); n > f.max {
			return &InputError{fmt.Sprintf("%s dài %d ký tự, tối đa %d", f.what, n, f.max)}
		}
	}
	return nil
}

// digits giữ chữ số của s (cùng luật với cột phone_digits).
func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// phoneDigitsSQL là chữ số của customers.phone đã đổi +84 → 0 (khách cũ nhập từ file có thể lưu dạng +84).
const phoneDigitsSQL = `(CASE WHEN c.phone_digits ~ '^84[0-9]{9}$' THEN '0' || substr(c.phone_digits, 3) ELSE c.phone_digits END)`

// checkPhone khóa số norm tới hết giao dịch (hai người tạo cùng số thì người sau chờ, rồi thấy trùng) và trả
// *DuplicatePhoneError nếu số đã là của khách khác (trừ khách except).
func checkPhone(ctx context.Context, tx pgx.Tx, norm string, except int64) error {
	if norm == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('customer_phone:' || $1))`, norm); err != nil {
		return err
	}
	var e DuplicatePhoneError
	err := tx.QueryRow(ctx, `SELECT c.id, c.code, c.name FROM customers c WHERE `+phoneDigitsSQL+` = $1 AND c.id <> $2
		ORDER BY c.code LIMIT 1`, norm, except).Scan(&e.ID, &e.Code, &e.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return &e
}

// nextCode lấy mã KH tiếp theo trong tx; dòng đếm khóa tới hết giao dịch nên tạo cùng lúc không trùng
// (research R2).
func nextCode(ctx context.Context, tx pgx.Tx) (string, error) {
	var n int64
	if err := tx.QueryRow(ctx, `UPDATE doc_counters SET last = last + 1 WHERE prefix = 'KH' RETURNING last`).Scan(&n); err != nil {
		return "", fmt.Errorf("bộ đếm mã khách: %w", err)
	}
	return fmt.Sprintf("KH%06d", n), nil
}

// snapshot là bản chép khách cho nhật ký tạo, xóa.
func snapshot(c *Customer) *audit.Value {
	return audit.Snapshot(c.Code+" "+c.Name, map[string]any{
		"code": c.Code, "name": c.Name, "phone": c.Phone, "address": c.Address, "is_contractor": c.IsContractor,
	})
}

// Create tạo khách (003 tiêu chí 1.1–1.2, 1.6; 011 câu chuyện 1): cần quyền bán hàng; mã KH tiếp theo; số
// bắt buộc, đúng dạng, chưa là của khách khác (*DuplicatePhoneError); ghi nhật ký cùng giao dịch.
func Create(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in Input) (*Customer, error) {
	if err := auth.Require(actor, auth.PermSell, "tạo khách"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	norm, err := NormalizePhone(in.Phone)
	if err != nil {
		return nil, err
	}
	if norm == "" {
		return nil, &InputError{MsgPhoneRequired}
	}
	in.Phone = storedPhone(in.Phone, norm)
	var id int64
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := checkPhone(ctx, tx, norm, 0); err != nil {
			return err
		}
		code, err := nextCode(ctx, tx)
		if err != nil {
			return err
		}
		cu := &Customer{Code: code, Name: in.Name, Phone: in.Phone, Address: in.Address, IsContractor: in.IsContractor}
		if err := tx.QueryRow(ctx, `INSERT INTO customers (code, name, phone, address, is_contractor, created_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			code, in.Name, in.Phone, in.Address, in.IsContractor, now, actor.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Customer,
			EntityID: id, New: snapshot(cu)})
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// selectCols đọc khách kèm số đơn, nợ, mua gần nhất (đơn chưa hủy người này là khách).
const selectCols = `SELECT c.id, c.code, c.name, c.phone, c.address, c.is_contractor, c.created_at, c.created_by,
	COALESCE(s.debt, 0), COALESCE(s.debt_orders, 0), COALESCE(s.orders, 0), s.last_at
	FROM customers c
	LEFT JOIN LATERAL (SELECT sum(b.debt)::bigint AS debt, count(*) FILTER (WHERE b.debt > 0) AS debt_orders,
		count(*) AS orders, max(o.created_at) AS last_at
		FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
		WHERE o.customer_id = c.id AND o.status = 'completed') s ON true`

func scan(row pgx.Row) (*Customer, error) {
	var cu Customer
	err := row.Scan(&cu.ID, &cu.Code, &cu.Name, &cu.Phone, &cu.Address, &cu.IsContractor, &cu.CreatedAt, &cu.CreatedBy,
		&cu.Debt, &cu.DebtOrders, &cu.Orders, &cu.LastOrderAt)
	return &cu, err
}

// Get đọc một khách kèm nợ; không có thì ErrNotFound.
func Get(ctx context.Context, c db.Conn, id int64) (*Customer, error) {
	cu, err := scan(c.QueryRow(ctx, selectCols+` WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return cu, nil
}

// SearchQuery là chữ gõ ở ô Khách / ô Thầu.
type SearchQuery struct {
	Text            string
	ContractorsOnly bool
	Limit           int // 0: SearchLimit
}

var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Search tìm khách (tiêu chí 1.4, 1.5; research R3): mã chứa chữ gõ, hoặc tên có mọi từ gõ ở đầu một từ
// (không dấu), hoặc số điện thoại chứa các chữ số gõ (khi chữ gõ chỉ gồm số, khoảng trắng, . - và có từ 3
// chữ số). Mua gần nhất trước, chưa mua thì mới tạo trước.
func Search(ctx context.Context, c db.Conn, q SearchQuery) ([]Customer, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = SearchLimit
	}
	f := buildFilter(q.Text, q.ContractorsOnly, false)
	// Gõ đủ một số (011 tiêu chí 1.1): khách giữ đúng số đó đứng đầu.
	var exact int64
	if norm, err := NormalizePhone(q.Text); err == nil && norm != "" {
		w := `WHERE ` + phoneDigitsSQL + ` = $1`
		if q.ContractorsOnly {
			w += ` AND c.is_contractor`
		}
		if err := c.QueryRow(ctx, `SELECT c.id FROM customers c `+w+` ORDER BY c.id LIMIT 1`, norm).Scan(&exact); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	// Bước 1: lọc, xếp, lấy mã số (mua gần nhất đọc bằng chỉ mục (customer_id, created_at)). Bước 2: đọc đủ
	// (kèm nợ) cho các khách đã chọn: nợ chỉ tính cho tối đa limit khách.
	ids, err := f.ids(ctx, c, limit, 0)
	if err != nil {
		return nil, err
	}
	if exact != 0 {
		rest := []int64{exact}
		for _, id := range ids {
			if id != exact && len(rest) < limit {
				rest = append(rest, id)
			}
		}
		ids = rest
	}
	return byIDs(ctx, c, ids)
}

// PhoneOf trả số đã chuẩn của s nếu s là đúng một số điện thoại (để ô Khách biết chữ gõ là số), không thì "".
func PhoneOf(s string) string {
	norm, err := NormalizePhone(s)
	if err != nil {
		return ""
	}
	return norm
}

// SamePhone: số đã lưu stored là số norm (đã chuẩn).
func SamePhone(stored, norm string) bool { return norm != "" && phoneKey(stored) == norm }

// filter là điều kiện WHERE (đã đánh số tham số) của tìm khách, danh sách khách.
type filter struct {
	where string
	args  []any
}

func buildFilter(text string, contractorsOnly, debtOnly bool) filter {
	text = strings.TrimSpace(text)
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	var where []string
	if text != "" {
		var or []string
		or = append(or, `upper(c.code) LIKE '%' || `+arg(strings.ToUpper(likeEscape.Replace(text)))+` || '%' ESCAPE '\'`)
		if words := textnorm.Words(text); len(words) > 0 {
			var and []string
			for _, w := range words {
				and = append(and, `c.name_fold LIKE '% ' || `+arg(likeEscape.Replace(w))+` || '%' ESCAPE '\'`)
			}
			or = append(or, "("+strings.Join(and, " AND ")+")")
		}
		if d := digits(text); len(d) >= 3 && strings.Trim(text, "0123456789 .-") == "" {
			or = append(or, `c.phone_digits LIKE '%' || `+arg(d)+` || '%'`)
		}
		where = append(where, "("+strings.Join(or, " OR ")+")")
	}
	if contractorsOnly {
		where = append(where, "c.is_contractor")
	}
	if debtOnly {
		where = append(where, `EXISTS (SELECT 1 FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
			WHERE o.customer_id = c.id AND o.status = 'completed' AND b.debt > 0)`)
	}
	f := filter{args: args}
	if len(where) > 0 {
		f.where = " WHERE " + strings.Join(where, " AND ")
	}
	return f
}

// ids: mã số các khách khớp, mua gần nhất trước (chưa mua thì mới tạo trước), lấy limit từ offset.
func (f filter) ids(ctx context.Context, c db.Conn, limit, offset int) ([]int64, error) {
	args := append(append([]any{}, f.args...), limit, offset)
	sql := `SELECT c.id FROM customers c` + f.where +
		` ORDER BY (SELECT max(o.created_at) FROM sale_orders o WHERE o.customer_id = c.id AND o.status = 'completed')
		DESC NULLS LAST, c.id DESC LIMIT ` + fmt.Sprintf("$%d OFFSET $%d", len(args)-1, len(args))
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// PerPage là số dòng một trang của trang Khách hàng, Thầu.
const PerPage = 50

// ListQuery là bộ lọc trang Khách hàng (tiêu chí 4.1), trang Thầu (5.1).
type ListQuery struct {
	Text            string
	ContractorsOnly bool
	DebtOnly        bool
	Page            int // từ 1; ngoài khoảng thì kẹp lại
	PerPage         int // 0: PerPage
}

// ListPage là một trang danh sách.
type ListPage struct {
	Rows        []Customer
	Total       int
	Page, Pages int
}

// List đọc một trang khách (cả thầu) theo bộ lọc, mua gần nhất trước.
func List(ctx context.Context, c db.Conn, q ListQuery) (*ListPage, error) {
	per := q.PerPage
	if per <= 0 {
		per = PerPage
	}
	f := buildFilter(q.Text, q.ContractorsOnly, q.DebtOnly)
	p := &ListPage{}
	if err := c.QueryRow(ctx, `SELECT count(*) FROM customers c`+f.where, f.args...).Scan(&p.Total); err != nil {
		return nil, err
	}
	p.Pages = max(1, (p.Total+per-1)/per)
	p.Page = max(1, min(q.Page, p.Pages))
	ids, err := f.ids(ctx, c, per, (p.Page-1)*per)
	if err != nil {
		return nil, err
	}
	if p.Rows, err = byIDs(ctx, c, ids); err != nil {
		return nil, err
	}
	return p, nil
}

// Led là số liệu thầu dẫn khách: số đơn chưa hủy có ghi thầu này, tổng còn nợ của các đơn đó (tiêu chí 5.1).
type Led struct {
	Orders int
	Debt   int64
}

// LedStats đọc số liệu dẫn khách của các khách ids (người không dẫn ai: số 0).
func LedStats(ctx context.Context, c db.Conn, ids []int64) (map[int64]Led, error) {
	out := make(map[int64]Led, len(ids))
	rows, err := c.Query(ctx, `SELECT o.contractor_id, count(*), COALESCE(sum(b.debt), 0)::bigint
		FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
		WHERE o.contractor_id = ANY($1) AND o.status = 'completed' GROUP BY o.contractor_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var l Led
		if err := rows.Scan(&id, &l.Orders, &l.Debt); err != nil {
			return nil, err
		}
		out[id] = l
	}
	return out, rows.Err()
}

// LedOrder là một đơn thầu đã dẫn khách còn nợ (tiêu chí 5.2), để thầu nhắc khách.
type LedOrder struct {
	OrderID      int64
	Code         string
	CustomerCode string
	CustomerName string
	Debt         int64
}

// LedDebtOrders: các đơn chưa hủy còn nợ có ghi thầu thauID, cũ trước.
func LedDebtOrders(ctx context.Context, c db.Conn, thauID int64) ([]LedOrder, error) {
	rows, err := c.Query(ctx, `SELECT o.id, o.code, COALESCE(o.customer_code, ''), COALESCE(o.customer_name, ''), b.debt
		FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
		WHERE o.contractor_id = $1 AND o.status = 'completed' AND b.debt > 0 ORDER BY o.created_at, o.id`, thauID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LedOrder, error) {
		var l LedOrder
		err := r.Scan(&l.OrderID, &l.Code, &l.CustomerCode, &l.CustomerName, &l.Debt)
		return l, err
	})
}

// byIDs đọc đủ các khách theo đúng thứ tự ids.
func byIDs(ctx context.Context, c db.Conn, ids []int64) ([]Customer, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := c.Query(ctx, selectCols+` WHERE c.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	got := map[int64]*Customer{}
	for rows.Next() {
		cu, err := scan(rows)
		if err != nil {
			return nil, err
		}
		got[cu.ID] = cu
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Customer, 0, len(ids))
	for _, id := range ids {
		if cu := got[id]; cu != nil {
			out = append(out, *cu)
		}
	}
	return out, nil
}

func yesNo(b bool) string {
	if b {
		return "có"
	}
	return "không"
}

// Update sửa tên, số điện thoại, địa chỉ, dấu thầu (tiêu chí 8.1): mọi tài khoản bán hàng; luật số như lúc
// tạo (trừ chính khách này), riêng khách đang không số được để trống (011 tiêu chí 1.7); mỗi trường đổi một dòng
// nhật ký cũ → mới; không đổi gì thì không ghi. Mã không đổi.
func Update(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in Input) (*Customer, error) {
	if err := auth.Require(actor, auth.PermSell, "sửa khách"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	norm, err := NormalizePhone(in.Phone)
	if err != nil {
		return nil, err
	}
	in.Phone = storedPhone(in.Phone, norm)
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var old Customer
		err := tx.QueryRow(ctx, `SELECT name, phone, address, is_contractor FROM customers WHERE id = $1 FOR UPDATE`, id).
			Scan(&old.Name, &old.Phone, &old.Address, &old.IsContractor)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if norm == "" && strings.TrimSpace(old.Phone) != "" {
			return &InputError{MsgPhoneRequired}
		}
		if norm != phoneKey(old.Phone) {
			if err := checkPhone(ctx, tx, norm, id); err != nil {
				return err
			}
		}
		changes := []struct{ field, o, n string }{
			{"name", old.Name, in.Name}, {"phone", old.Phone, in.Phone}, {"address", old.Address, in.Address},
			{"is_contractor", yesNo(old.IsContractor), yesNo(in.IsContractor)},
		}
		changed := false
		for _, ch := range changes {
			if ch.o == ch.n {
				continue
			}
			changed = true
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Customer,
				EntityID: id, Field: ch.field, Old: audit.Text(ch.o), New: audit.Text(ch.n)}); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE customers SET name = $2, phone = $3, address = $4, is_contractor = $5 WHERE id = $1`,
			id, in.Name, in.Phone, in.Address, in.IsContractor)
		return err
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// SetPhone thêm số cho khách (011 tiêu chí 1.6: chọn khách cũ không số, máy nhắc xin số): như Update chỉ đổi
// số, số bắt buộc.
func SetPhone(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, phone string) (*Customer, error) {
	if err := auth.Require(actor, auth.PermSell, "sửa khách"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(phone) == "" {
		return nil, &InputError{MsgPhoneRequired}
	}
	cu, err := Get(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return Update(ctx, c, actor, now, id, Input{Name: cu.Name, Phone: phone, Address: cu.Address, IsContractor: cu.IsContractor})
}

// InUse cho biết khách đã có hóa đơn, đơn đặt (làm khách hoặc thầu) hoặc nháp đang mở chưa: có thì không xóa được.
func InUse(ctx context.Context, c db.Conn, id int64) (bool, error) {
	var used bool
	err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_orders WHERE customer_id = $1 OR contractor_id = $1)
		OR EXISTS (SELECT 1 FROM sale_drafts WHERE status = 'open' AND (customer_id = $1 OR contractor_id = $1))
		OR EXISTS (SELECT 1 FROM bookings WHERE customer_id = $1 OR contractor_id = $1)`, id).Scan(&used)
	return used, err
}

// Delete xóa khách tạo nhầm (tiêu chí 8.2, 8.3): chỉ chủ (PermManageCustomers); khách đã có đơn, nháp đang
// mở thì *InputError. Nháp đã xóa mất khách. Nhật ký giữ bản chép.
func Delete(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64) error {
	if err := auth.Require(actor, auth.PermManageCustomers, "xóa khách"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		cu, err := scan(tx.QueryRow(ctx, selectCols+` WHERE c.id = $1 FOR UPDATE OF c`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		used, err := InUse(ctx, tx, id)
		if err != nil {
			return err
		}
		if used {
			return &InputError{"Khách đã có đơn, không xóa được"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM customers WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Customer,
			EntityID: id, Old: snapshot(cu)})
	})
}

// History là nhật ký của khách, cũ trước (tiêu chí 8.1).
func History(ctx context.Context, c db.Conn, id int64) ([]audit.Row, error) {
	return audit.List(ctx, c, audit.Customer, id)
}

// Ref là khách gắn trên nháp, hóa đơn: trên hóa đơn là bản chép lúc bán (FR-103).
type Ref struct {
	ID      int64
	Code    string
	Name    string
	Phone   string
	Address string
}

// Ref trả bản chép tên, số, địa chỉ hiện tại của khách.
func (c *Customer) Ref() Ref {
	return Ref{ID: c.ID, Code: c.Code, Name: c.Name, Phone: c.Phone, Address: c.Address}
}

// Debtor là một khách còn nợ ở trang Công nợ (specs/009-so-quy câu chuyện 6.1): số đơn còn nợ, tổng nợ, đơn còn nợ
// cũ nhất. Cùng cách tính với trang Khách (đơn chưa hủy, sale_order_balances).
type Debtor struct {
	ID           int64
	Code, Name   string
	Phone        string
	IsContractor bool
	Orders       int
	Debt         int64
	OldestID     int64
	OldestCode   string
	OldestAt     time.Time
}

// Debtors đọc mọi khách còn nợ, lọc theo text (mã, tên, SĐT như trang Khách); byTotal: tổng nợ lớn trước, không thì
// đơn nợ cũ nhất trước (6.2).
func Debtors(ctx context.Context, c db.Conn, text string, byTotal bool) ([]Debtor, error) {
	f := buildFilter(text, false, false)
	order := ` ORDER BY d.oldest_at, c.id`
	if byTotal {
		order = ` ORDER BY d.debt DESC, c.id`
	}
	rows, err := c.Query(ctx, `SELECT c.id, c.code, c.name, c.phone, c.is_contractor, d.n, d.debt, d.oldest_id, d.oldest_code, d.oldest_at
		FROM customers c
		JOIN LATERAL (SELECT count(*)::int AS n, sum(b.debt)::bigint AS debt,
				(array_agg(o.id ORDER BY o.created_at, o.id))[1] AS oldest_id,
				(array_agg(o.code ORDER BY o.created_at, o.id))[1] AS oldest_code, min(o.created_at) AS oldest_at
			FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
			WHERE o.customer_id = c.id AND o.status = 'completed' AND b.debt > 0) d ON d.n > 0`+f.where+order, f.args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Debtor, error) {
		var x Debtor
		return x, r.Scan(&x.ID, &x.Code, &x.Name, &x.Phone, &x.IsContractor, &x.Orders, &x.Debt, &x.OldestID, &x.OldestCode, &x.OldestAt)
	})
}
