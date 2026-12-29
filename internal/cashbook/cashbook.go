// Package cashbook là sổ quỹ (specs/009-so-quy câu chuyện 2, FR-905, FR-909): mỗi quỹ (tiền mặt, mỗi tài khoản
// ngân hàng, chuyển khoản chưa rõ tài khoản) đọc từ view cash_entries (mọi nguồn tiền), số dư đầu fund_openings.
package cashbook

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

var vnZone = time.FixedZone("ICT", 7*3600)

// MaxDays là khoảng ngày dài nhất một lần xem sổ (đặc tả, trường hợp biên).
const MaxDays = 93

// InputError là lỗi dữ liệu người dùng nhập (báo lại, không lưu).
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, a ...any) error { return &InputError{fmt.Sprintf(format, a...)} }

// Fund là một quỹ: Cash là két tiền mặt; không Cash thì AccountID là tài khoản ngân hàng, 0 là "chuyển khoản chưa rõ
// tài khoản" (T5: chuyển khoản trước 0.10.0 hoặc khi cửa hàng chưa có tài khoản).
type Fund struct {
	Cash      bool
	AccountID int64
}

var (
	Cash    = Fund{Cash: true}
	Unknown = Fund{}
)

// Account là quỹ của tài khoản ngân hàng id.
func Account(id int64) Fund { return Fund{AccountID: id} }

// Key là tên quỹ trên đường dẫn: "cash", "unknown" hoặc mã tài khoản.
func (f Fund) Key() string {
	switch {
	case f.Cash:
		return "cash"
	case f.AccountID == 0:
		return "unknown"
	}
	return strconv.FormatInt(f.AccountID, 10)
}

// ParseFund đọc Key; trống là tiền mặt.
func ParseFund(s string) (Fund, error) {
	switch s {
	case "", "cash":
		return Cash, nil
	case "unknown":
		return Unknown, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return Fund{}, inputErr("Quỹ %q không có", s)
	}
	return Account(id), nil
}

// where là điều kiện chọn dòng cash_entries (bí danh e) của quỹ; tham số $1 là mã tài khoản.
func (f Fund) where() (string, []any) {
	switch {
	case f.Cash:
		return "e.is_cash", nil
	case f.AccountID == 0:
		return "NOT e.is_cash AND e.account_id IS NULL", nil
	}
	return "NOT e.is_cash AND e.account_id = $1", []any{f.AccountID}
}

// Entry là một dòng sổ quỹ. Kind theo cash_entries (sale, receipt, booking, booking_refund, return, return_refund,
// cancel, supplier, freight, expense, other_in, transfer_out, transfer_in) hoặc "opening" (số dư đầu, T4).
type Entry struct {
	At         time.Time
	Amount     int64 // dương là thu, âm là chi
	Kind       string
	DocType    string
	DocID      int64
	Code       string
	Ref        int64 // chứng từ cha: đơn của phiếu thu, đơn đặt của phiếu đơn đặt, NCC hoặc phiếu nhập của phiếu chi
	CategoryID *int64
	Category   string
	Detail     string
	Actor      string
	Voided     bool
	VoidReason string
	Balance    int64 // tồn sau khoản (phiếu hủy không cộng)
}

// In là số thu của dòng (0 nếu chi).
func (e Entry) In() int64 { return max(e.Amount, 0) }

// Out là số chi của dòng (0 nếu thu).
func (e Entry) Out() int64 { return max(-e.Amount, 0) }

// Filter chọn sổ: quỹ, từ ngày tới ngày (lấy ngày theo giờ Việt Nam, cả hai đầu), lọc theo Kind hoặc loại thu chi.
type Filter struct {
	Fund     Fund
	From, To time.Time
	Kind     string
	Category int64
}

// Opening là số dư đầu một quỹ.
type Opening struct {
	Fund   Fund
	Amount int64
	AsOf   time.Time
}

// Book là sổ một quỹ trong khoảng ngày: tồn đầu, cuối tính trên cả quỹ; In, Out cộng các dòng đang hiện (theo lọc,
// không tính phiếu hủy).
type Book struct {
	Filter    Filter
	Opening   int64
	In, Out   int64
	Closing   int64
	Entries   []Entry
	NoOpening bool // quỹ chưa nhập số dư đầu (tồn tính từ 0)
	Start     *Opening
}

// dayStart là 0 giờ (giờ Việt Nam) của ngày chứa t.
func dayStart(t time.Time) time.Time {
	t = t.In(vnZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, vnZone)
}

// Today là ngày hôm nay (0 giờ, giờ Việt Nam) lúc now.
func Today(now time.Time) time.Time { return dayStart(now) }

// canView kiểm quyền xem sổ: Quản lý quỹ xem mọi quỹ, mọi ngày; Lập phiếu thu chi chỉ két tiền mặt hôm nay (2.6).
func canView(u *auth.User, now time.Time, f Filter) error {
	if auth.Can(u, auth.PermManageCash) {
		return nil
	}
	today := dayStart(now)
	if auth.Can(u, auth.PermCashSlip) && f.Fund == Cash && dayStart(f.From).Equal(today) && dayStart(f.To).Equal(today) {
		return nil
	}
	if auth.Can(u, auth.PermCashSlip) {
		return &auth.ForbiddenError{Perm: auth.PermManageCash, Action: "xem quỹ này hoặc ngày khác (chỉ xem két tiền mặt hôm nay)"}
	}
	return &auth.ForbiddenError{Perm: auth.PermCashSlip, Action: "xem sổ quỹ"}
}

// checkFund báo lỗi nếu quỹ là tài khoản không có.
func checkFund(ctx context.Context, c db.Conn, f Fund) error {
	if f.Cash || f.AccountID == 0 {
		return nil
	}
	if _, err := bankacct.Get(ctx, c, f.AccountID); errors.Is(err, bankacct.ErrNotFound) {
		return inputErr("Quỹ tài khoản ngân hàng này không có")
	} else if err != nil {
		return err
	}
	return nil
}

func openingOf(ctx context.Context, c db.Conn, f Fund) (*Opening, error) {
	if !f.Cash && f.AccountID == 0 {
		return nil, nil
	}
	o := &Opening{Fund: f}
	err := c.QueryRow(ctx, `SELECT amount, as_of FROM fund_openings WHERE coalesce(account_id, 0) = $1`, f.AccountID).Scan(&o.Amount, &o.AsOf)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return o, err
}

// Load đọc sổ quỹ theo f lúc now (2.2–2.7).
func Load(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, f Filter) (*Book, error) {
	if err := canView(actor, now, f); err != nil {
		return nil, err
	}
	from, to := dayStart(f.From), dayStart(f.To)
	if to.Before(from) {
		return nil, inputErr("Từ ngày phải trước đến ngày")
	}
	if to.Sub(from) > (MaxDays-1)*24*time.Hour {
		return nil, inputErr("Xem tối đa %d ngày một lần", MaxDays)
	}
	if err := checkFund(ctx, c, f.Fund); err != nil {
		return nil, err
	}
	end := to.AddDate(0, 0, 1)
	b := &Book{Filter: f}
	var err error
	if b.Start, err = openingOf(ctx, c, f.Fund); err != nil {
		return nil, err
	}
	b.NoOpening = b.Start == nil
	since := time.Time{}
	if b.Start != nil {
		since = b.Start.AsOf
	}
	cond, args := f.Fund.where()
	n := len(args)
	args = append(args, since, from, end)
	pSince, pFrom, pEnd := fmt.Sprintf("$%d", n+1), fmt.Sprintf("$%d", n+2), fmt.Sprintf("$%d", n+3)

	// Tồn đầu kỳ: số dư đầu (nếu trước kỳ) + các khoản từ lúc số dư đầu tới đầu kỳ.
	if err := c.QueryRow(ctx, `SELECT coalesce(sum(e.amount), 0)::bigint FROM cash_entries e
		WHERE `+cond+` AND NOT e.voided AND e.at >= `+pSince+` AND e.at < `+pFrom, args[:n+2]...).Scan(&b.Opening); err != nil {
		return nil, err
	}
	if b.Start != nil && !b.Start.AsOf.After(from) {
		b.Opening += b.Start.Amount
	}
	rows, err := c.Query(ctx, `SELECT e.at, e.amount, e.kind, e.doc_type, e.doc_id, e.code, e.category_id, coalesce(k.name, ''),
			e.detail, coalesce(u.username, ''), e.voided, coalesce(v.reason, ''),
			coalesce(rc.order_id, bp.booking_id, po.supplier_id, po.purchase_id, 0)
		FROM cash_entries e
		LEFT JOIN receipts rc ON e.doc_type = 'receipt' AND rc.id = e.doc_id
		LEFT JOIN booking_payments bp ON e.doc_type = 'booking_payment' AND bp.id = e.doc_id
		LEFT JOIN payouts po ON e.doc_type = 'payout' AND po.id = e.doc_id
		LEFT JOIN users u ON u.id = e.actor_id
		LEFT JOIN cash_categories k ON k.id = e.category_id
		LEFT JOIN cash_voids v ON v.doc_type = e.doc_type AND v.doc_id = e.doc_id
		WHERE `+cond+` AND e.at >= `+pSince+` AND e.at >= `+pFrom+` AND e.at < `+pEnd+`
		ORDER BY e.at, e.doc_type, e.doc_id, e.amount`, args...)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := r.Scan(&e.At, &e.Amount, &e.Kind, &e.DocType, &e.DocID, &e.Code, &e.CategoryID, &e.Category,
			&e.Detail, &e.Actor, &e.Voided, &e.VoidReason, &e.Ref)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	if s := b.Start; s != nil && s.AsOf.After(from) && s.AsOf.Before(end) {
		all = append([]Entry{{At: s.AsOf, Amount: s.Amount, Kind: "opening", Detail: "Số dư đầu"}}, all...)
	}
	bal := b.Opening
	filtered := f.Kind != "" || f.Category != 0
	for _, e := range all {
		if !e.Voided {
			bal += e.Amount
		}
		e.Balance = bal
		if filtered && (e.Kind == "opening" || f.Kind != "" && e.Kind != f.Kind ||
			f.Category != 0 && (e.CategoryID == nil || *e.CategoryID != f.Category)) {
			continue
		}
		if !e.Voided && e.Kind != "opening" {
			b.In += e.In()
			b.Out += e.Out()
		}
		b.Entries = append(b.Entries, e)
	}
	b.Closing = bal
	return b, nil
}

// FundBalance là thẻ một quỹ: tồn hiện tại.
type FundBalance struct {
	Fund      Fund
	Name      string
	Amount    int64
	Active    bool // tài khoản còn dùng (tiền mặt, chưa rõ: luôn true)
	Default   bool
	NoOpening bool
	QR        bool
}

// Summary là các thẻ quỹ và tổng.
type Summary struct {
	Funds []FundBalance
	Total int64
}

// Balances đọc tồn hiện tại mỗi quỹ (2.1): Tiền mặt, mỗi tài khoản đang dùng (thôi dùng mà tồn khác 0 vẫn hiện),
// "chưa rõ tài khoản" nếu có khoản. Người chỉ có quyền Lập phiếu thu chi: chỉ thẻ tiền mặt.
func Balances(ctx context.Context, c db.Conn, actor *auth.User) (*Summary, error) {
	if !auth.Can(actor, auth.PermCashSlip) && !auth.Can(actor, auth.PermManageCash) {
		return nil, &auth.ForbiddenError{Perm: auth.PermCashSlip, Action: "xem sổ quỹ"}
	}
	type sum struct {
		amount int64
		rows   int64
	}
	sums := map[Fund]sum{}
	rows, err := c.Query(ctx, `SELECT e.is_cash, coalesce(e.account_id, 0), coalesce(sum(e.amount) FILTER (WHERE NOT e.voided), 0)::bigint, count(*)
		FROM cash_entries e
		LEFT JOIN fund_openings o ON e.is_cash AND o.account_id IS NULL OR NOT e.is_cash AND o.account_id = e.account_id
		WHERE o.as_of IS NULL OR e.at >= o.as_of
		GROUP BY 1, 2`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var cash bool
		var id int64
		var s sum
		if err := rows.Scan(&cash, &id, &s.amount, &s.rows); err != nil {
			rows.Close()
			return nil, err
		}
		if cash {
			id = 0
		}
		sums[Fund{Cash: cash, AccountID: id}] = s
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	opens := map[Fund]int64{}
	orows, err := c.Query(ctx, `SELECT account_id, amount FROM fund_openings`)
	if err != nil {
		return nil, err
	}
	for orows.Next() {
		var id *int64
		var amount int64
		if err := orows.Scan(&id, &amount); err != nil {
			orows.Close()
			return nil, err
		}
		if id == nil {
			opens[Cash] = amount
		} else {
			opens[Account(*id)] = amount
		}
	}
	if err := orows.Err(); err != nil {
		return nil, err
	}
	bal := func(f Fund) (int64, bool) {
		o, ok := opens[f]
		return o + sums[f].amount, !ok
	}
	out := &Summary{}
	add := func(fb FundBalance) {
		fb.Amount, fb.NoOpening = bal(fb.Fund)
		if fb.Fund == Unknown {
			fb.NoOpening = false
		}
		out.Funds = append(out.Funds, fb)
		out.Total += fb.Amount
	}
	add(FundBalance{Fund: Cash, Name: "Tiền mặt", Active: true})
	if !auth.Can(actor, auth.PermManageCash) {
		out.Total = out.Funds[0].Amount
		return out, nil
	}
	list, err := bankacct.List(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		f := Account(a.ID)
		if amount, _ := bal(f); !a.Active && amount == 0 {
			continue
		}
		add(FundBalance{Fund: f, Name: a.Display(), Active: a.Active, Default: a.Default, QR: a.QR()})
	}
	if sums[Unknown].rows > 0 {
		add(FundBalance{Fund: Unknown, Name: "Chuyển khoản chưa rõ tài khoản", Active: true})
	}
	return out, nil
}

// Openings là số dư đầu đã nhập của mọi quỹ.
func Openings(ctx context.Context, c db.Conn) ([]Opening, error) {
	rows, err := c.Query(ctx, `SELECT account_id, amount, as_of FROM fund_openings ORDER BY account_id NULLS FIRST`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Opening, error) {
		var id *int64
		var o Opening
		if err := r.Scan(&id, &o.Amount, &o.AsOf); err != nil {
			return o, err
		}
		o.Fund = Cash
		if id != nil {
			o.Fund = Account(*id)
		}
		return o, nil
	})
}

// SetOpening nhập hoặc sửa số dư đầu quỹ f (T4; quyền Sửa thiết lập): amount ≥ 0 tính từ lúc asOf; nhật ký ghi.
func SetOpening(ctx context.Context, c db.Conn, actor *auth.User, f Fund, amount int64, asOf time.Time) error {
	if err := auth.Require(actor, auth.PermAdmin, "nhập số dư đầu quỹ"); err != nil {
		return err
	}
	if !f.Cash && f.AccountID == 0 {
		return inputErr("Quỹ chuyển khoản chưa rõ tài khoản không có số dư đầu")
	}
	if amount < 0 {
		return inputErr("Số dư đầu không được âm")
	}
	if asOf.IsZero() {
		return inputErr("Chưa chọn ngày tính số dư đầu")
	}
	if err := checkFund(ctx, c, f); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var acct *int64
		if !f.Cash {
			acct = &f.AccountID
		}
		old, err := openingOf(ctx, tx, f)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fund_openings (account_id, amount, as_of, set_by) VALUES ($1, $2, $3, $4)
			ON CONFLICT ((coalesce(account_id, 0))) DO UPDATE SET amount = EXCLUDED.amount, as_of = EXCLUDED.as_of,
				set_at = now(), set_by = EXCLUDED.set_by`, acct, amount, asOf, actor.ID); err != nil {
			return err
		}
		name := "tiền mặt"
		if !f.Cash {
			name = "tài khoản " + f.Key()
		}
		text := fmt.Sprintf("Số dư đầu quỹ %s: %s từ %s", name, money.Format(amount), asOf.In(vnZone).Format("02/01/2006 15:04"))
		e := audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.FundOpening, EntityID: entityID(f),
			New: audit.Snapshot(text, map[string]any{"fund": f.Key(), "amount": amount, "as_of": asOf})}
		if old != nil {
			e.Action = audit.Update
			e.Old = audit.Snapshot(fmt.Sprintf("%s từ %s", money.Format(old.Amount), old.AsOf.In(vnZone).Format("02/01/2006 15:04")),
				map[string]any{"amount": old.Amount, "as_of": old.AsOf})
		}
		return audit.Record(ctx, tx, e)
	})
}

// entityID là mã đối tượng nhật ký của quỹ: tài khoản ngân hàng, tiền mặt là -1 (nhật ký cần mã khác 0).
func entityID(f Fund) int64 {
	if f.Cash {
		return -1
	}
	return f.AccountID
}
