package cashbook

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// ErrNotFound: không có phiếu mã này.
var ErrNotFound = errors.New("không có phiếu này")

// Loại phiếu (SlipInput.Kind, Category.Kind).
const (
	KindOut = "out" // phiếu chi
	KindIn  = "in"  // phiếu thu khác
)

// Cần chọn gì theo loại (cash_categories.needs).
const (
	NeedsNone       = "none"
	NeedsVehicle    = "vehicle"
	NeedsEmployee   = "employee"
	NeedsContractor = "contractor"
)

// NegativeError: phiếu chi tiền mặt làm tồn két trên sổ âm (3.5); gửi lại với AllowNegative để lưu.
type NegativeError struct{ After int64 }

func (e *NegativeError) Error() string {
	return "Quỹ tiền mặt trên sổ sẽ âm (" + money.Format(e.After) + "). Vẫn lưu?"
}

// SlipInput là phiếu chi (Kind "out") hoặc phiếu thu khác ("in") người dùng nhập (specs/009-so-quy câu chuyện 3).
type SlipInput struct {
	Kind                                string
	CategoryID                          int64
	Amount                              int64
	Fund                                Fund
	VehicleID, EmployeeID, ContractorID int64
	Party                               string // người nhận (phiếu chi), người nộp (phiếu thu)
	Note                                string
	AllowNegative                       bool
}

// Slip là một phiếu chi chung hoặc phiếu thu khác đã lưu.
type Slip struct {
	ID         int64
	Code       string
	Kind       string
	CategoryID int64
	Category   string
	Amount     int64
	Fund       Fund
	FundName   string
	Vehicle    string
	Employee   string
	Contractor string
	Party      string
	Note       string
	CreatedAt  time.Time
	CreatedBy  string
	Voided     bool
	VoidReason string
	VoidedBy   string
	VoidedAt   *time.Time
}

// Title là tên phiếu ("Phiếu chi", "Phiếu thu").
func (s *Slip) Title() string {
	if s.Kind == KindIn {
		return "Phiếu thu"
	}
	return "Phiếu chi"
}

// Category là một loại thu chi.
type Category struct {
	ID     int64
	Kind   string
	Name   string
	Needs  string
	Active bool
}

// CategoryInput là loại thu chi chủ thêm ở Thiết lập (3.9).
type CategoryInput struct{ Kind, Name, Needs string }

func kindWord(kind string) string {
	if kind == KindIn {
		return "thu"
	}
	return "chi"
}

// CreateSlip lập phiếu chi hoặc phiếu thu khác lúc now (3.1–3.6): quyền Lập phiếu thu chi; mã PC (chung bộ đếm phiếu
// chi trả NCC) hoặc PT; vào sổ ngay, nhật ký ghi. Quản lý quỹ không kèm quyền lập phiếu (đặc tả T6).
func CreateSlip(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in SlipInput) (*Slip, error) {
	if err := auth.Require(actor, auth.PermCashSlip, "lập phiếu thu chi"); err != nil {
		return nil, err
	}
	if in.Kind != KindOut && in.Kind != KindIn {
		return nil, inputErr("Loại phiếu không đúng")
	}
	in.Party, in.Note = strings.TrimSpace(in.Party), strings.TrimSpace(in.Note)
	if len([]rune(in.Party)) > 120 {
		return nil, inputErr("Tên người nhận, người nộp dài quá 120 chữ")
	}
	if len([]rune(in.Note)) > 300 {
		return nil, inputErr("Ghi chú dài quá 300 chữ")
	}
	var cat Category
	err := c.QueryRow(ctx, `SELECT id, kind, name, needs, active FROM cash_categories WHERE id = $1 AND kind = $2 AND active`,
		in.CategoryID, in.Kind).Scan(&cat.ID, &cat.Kind, &cat.Name, &cat.Needs, &cat.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, inputErr("Chưa chọn loại %s", kindWord(in.Kind))
	} else if err != nil {
		return nil, err
	}
	if in.Amount <= 0 {
		return nil, inputErr("Số tiền phải lớn hơn 0")
	}
	if err := checkNeeds(ctx, c, cat, in); err != nil {
		return nil, err
	}
	if !in.Fund.Cash && in.Fund.AccountID == 0 {
		return nil, inputErr("Chọn quỹ: tiền mặt hoặc một tài khoản ngân hàng")
	}
	if !in.Fund.Cash {
		a, err := bankacct.Get(ctx, c, in.Fund.AccountID)
		if errors.Is(err, bankacct.ErrNotFound) {
			return nil, inputErr("Quỹ tài khoản ngân hàng này không có")
		} else if err != nil {
			return nil, err
		}
		if !a.Active {
			return nil, inputErr("Tài khoản %s đã thôi dùng, chọn quỹ khác", a.Display())
		}
	}
	if in.Kind == KindOut && !auth.Can(actor, auth.PermManageCash) {
		cfg, err := settings.Sales(ctx, c)
		if err != nil {
			return nil, err
		}
		if cfg.CashSlipLimit > 0 && in.Amount > cfg.CashSlipLimit {
			return nil, inputErr("Phiếu chi trên %s cần chủ hoặc quản lý lập", money.Format(cfg.CashSlipLimit))
		}
	}
	var code string
	var id int64
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if in.Kind == KindOut && in.Fund.Cash && !in.AllowNegative {
			bal, err := cashBalance(ctx, tx)
			if err != nil {
				return err
			}
			if bal-in.Amount < 0 {
				return &NegativeError{After: bal - in.Amount}
			}
		}
		method, acct := "cash", (*int64)(nil)
		if !in.Fund.Cash {
			method, acct = "transfer", &in.Fund.AccountID
		}
		var err error
		prefix, ent := "PC", audit.Payout
		if in.Kind == KindIn {
			prefix, ent = "PT", audit.OtherReceipt
		}
		if code, err = sales.NextCode(ctx, tx, prefix); err != nil {
			return err
		}
		if in.Kind == KindOut {
			err = tx.QueryRow(ctx, `INSERT INTO payouts (code, kind, category_id, amount, method, bank_account_id, payee, note,
				vehicle_id, employee_id, contractor_id, created_at, created_by)
				VALUES ($1, 'expense', $2, $3, $4, $5, $6, $7, nullif($8, 0), nullif($9, 0), nullif($10, 0), $11, $12) RETURNING id`,
				code, cat.ID, in.Amount, method, acct, in.Party, in.Note, in.VehicleID, in.EmployeeID, in.ContractorID, now, actor.ID).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO other_receipts (code, category_id, amount, method, bank_account_id, payer, note, created_at, created_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
				code, cat.ID, in.Amount, method, acct, in.Party, in.Note, now, actor.ID).Scan(&id)
		}
		if err != nil {
			return err
		}
		text := fmt.Sprintf("%s %s: %s %s", map[string]string{KindOut: "Phiếu chi", KindIn: "Phiếu thu"}[in.Kind], code, cat.Name, money.Format(in.Amount))
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: ent, EntityID: id,
			New: audit.Snapshot(text, map[string]any{"code": code, "category_id": cat.ID, "amount": in.Amount, "fund": in.Fund.Key(),
				"party": in.Party, "note": in.Note, "vehicle_id": in.VehicleID, "employee_id": in.EmployeeID, "contractor_id": in.ContractorID})})
	})
	if err != nil {
		return nil, err
	}
	return GetSlip(ctx, c, code)
}

// checkNeeds kiểm xe, nhân viên, thầu theo loại (3.1, 3.3): loại cần gì thì bắt chọn đúng cái đó, không nhận cái khác.
func checkNeeds(ctx context.Context, c db.Conn, cat Category, in SlipInput) error {
	given := map[string]int64{NeedsVehicle: in.VehicleID, NeedsEmployee: in.EmployeeID, NeedsContractor: in.ContractorID}
	words := map[string]string{NeedsVehicle: "xe", NeedsEmployee: "nhân viên", NeedsContractor: "thầu"}
	for need, id := range given {
		if need != cat.Needs && id != 0 {
			return inputErr("Loại %s không cần chọn %s", cat.Name, words[need])
		}
	}
	if cat.Needs == NeedsNone {
		return nil
	}
	id := given[cat.Needs]
	q := map[string]string{
		NeedsVehicle:    `SELECT EXISTS (SELECT 1 FROM vehicles WHERE id = $1 AND active)`,
		NeedsEmployee:   `SELECT EXISTS (SELECT 1 FROM employees WHERE id = $1 AND active)`,
		NeedsContractor: `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1 AND is_contractor)`,
	}[cat.Needs]
	ok := false
	if id > 0 {
		if err := c.QueryRow(ctx, q, id).Scan(&ok); err != nil {
			return err
		}
	}
	if !ok {
		return inputErr("Loại %s cần chọn %s", cat.Name, words[cat.Needs])
	}
	return nil
}

// cashBalance là tồn két tiền mặt trên sổ (số dư đầu cộng mọi khoản từ lúc đó, phiếu hủy không tính).
func cashBalance(ctx context.Context, c db.Conn) (int64, error) {
	var bal int64
	err := c.QueryRow(ctx, `SELECT coalesce((SELECT amount FROM fund_openings WHERE account_id IS NULL), 0)
		+ coalesce((SELECT sum(e.amount) FROM cash_entries e WHERE e.is_cash AND NOT e.voided
			AND e.at >= coalesce((SELECT as_of FROM fund_openings WHERE account_id IS NULL), '-infinity')), 0)::bigint`).Scan(&bal)
	return bal, err
}

const slipSelect = `SELECT s.id, s.code, s.kind, s.category_id, c.name, s.amount, s.method = 'cash', coalesce(s.bank_account_id, 0),
	coalesce(v.plate || coalesce(nullif(' · ' || v.name, ' · '), ''), ''), coalesce(e.code || ' · ' || e.name, ''),
	coalesce(k.code || ' · ' || k.name, ''), s.party, s.note, s.created_at, u.username,
	x.reason IS NOT NULL, coalesce(x.reason, ''), coalesce(xu.username, ''), x.voided_at
	FROM (SELECT p.id, p.code, 'out' AS kind, p.category_id, p.amount, p.method, p.bank_account_id, p.vehicle_id, p.employee_id,
			p.contractor_id, p.payee AS party, p.note, p.created_at, p.created_by, 'payout' AS doc_type
		FROM payouts p WHERE p.kind = 'expense' AND p.code = $1
		UNION ALL
		SELECT r.id, r.code, 'in', r.category_id, r.amount, r.method, r.bank_account_id, NULL, NULL, NULL, r.payer, r.note,
			r.created_at, r.created_by, 'other_receipt'
		FROM other_receipts r WHERE r.code = $1) s
	JOIN cash_categories c ON c.id = s.category_id
	JOIN users u ON u.id = s.created_by
	LEFT JOIN vehicles v ON v.id = s.vehicle_id
	LEFT JOIN employees e ON e.id = s.employee_id
	LEFT JOIN customers k ON k.id = s.contractor_id
	LEFT JOIN cash_voids x ON x.doc_type = s.doc_type AND x.doc_id = s.id
	LEFT JOIN users xu ON xu.id = x.voided_by`

// GetSlip đọc phiếu chi chung hoặc phiếu thu khác theo mã (ErrNotFound nếu không có).
func GetSlip(ctx context.Context, c db.Conn, code string) (*Slip, error) {
	s := &Slip{}
	var cash bool
	var acct int64
	err := c.QueryRow(ctx, slipSelect, strings.ToUpper(strings.TrimSpace(code))).Scan(&s.ID, &s.Code, &s.Kind, &s.CategoryID, &s.Category,
		&s.Amount, &cash, &acct, &s.Vehicle, &s.Employee, &s.Contractor, &s.Party, &s.Note, &s.CreatedAt, &s.CreatedBy,
		&s.Voided, &s.VoidReason, &s.VoidedBy, &s.VoidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if cash {
		s.Fund, s.FundName = Cash, "Tiền mặt"
	} else {
		s.Fund = Account(acct)
		s.FundName = "Chuyển khoản chưa rõ tài khoản"
		if acct != 0 {
			if a, err := bankacct.Get(ctx, c, acct); err == nil {
				s.FundName = a.Display()
			}
		}
	}
	return s, nil
}

// Void hủy phiếu chi chung, phiếu thu khác code kèm lý do (3.7, T2): quyền Quản lý quỹ; sổ gạch, không tính; nhật ký
// ghi. Phiếu chi trả NCC, tiền xe không hủy ở đây (3.8).
func Void(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, code, reason string) error {
	if err := auth.Require(actor, auth.PermManageCash, "hủy phiếu thu chi"); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return inputErr("Ghi lý do hủy phiếu")
	}
	if len([]rune(reason)) > 300 {
		return inputErr("Lý do hủy dài quá 300 chữ")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	var kind string
	if err := c.QueryRow(ctx, `SELECT kind FROM payouts WHERE code = $1`, code).Scan(&kind); err == nil && kind != "expense" {
		return inputErr("Phiếu %s là phiếu chi nhập hàng: sửa ở trang Nhập hàng, không hủy ở sổ quỹ", code)
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	s, err := GetSlip(ctx, c, code)
	if err != nil {
		return err
	}
	if s.Voided {
		return inputErr("Phiếu %s đã hủy", s.Code)
	}
	docType, ent := "payout", audit.Payout
	if s.Kind == KindIn {
		docType, ent = "other_receipt", audit.OtherReceipt
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO cash_voids (doc_type, doc_id, reason, voided_at, voided_by) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT DO NOTHING`, docType, s.ID, reason, now, actor.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return inputErr("Phiếu %s đã hủy", s.Code)
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Cancel, EntityType: ent, EntityID: s.ID,
			New: audit.Text(fmt.Sprintf("Hủy %s %s: %s", strings.ToLower(s.Title()), s.Code, reason))})
	})
}

// Categories là các loại thu (kind "in") hoặc chi ("out") theo thứ tự hiện; all thì có cả loại thôi dùng (cuối).
func Categories(ctx context.Context, c db.Conn, kind string, all bool) ([]Category, error) {
	rows, err := c.Query(ctx, `SELECT id, kind, name, needs, active FROM cash_categories
		WHERE kind = $1 AND (active OR $2) ORDER BY NOT active, pos, lower(name)`, kind, all)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Category, error) {
		var x Category
		return x, r.Scan(&x.ID, &x.Kind, &x.Name, &x.Needs, &x.Active)
	})
}

func cleanCatName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", inputErr("Ghi tên loại")
	}
	if len([]rune(name)) > 60 {
		return "", inputErr("Tên loại dài quá 60 chữ")
	}
	return name, nil
}

func dupCat(ctx context.Context, c db.Conn, kind, name string, except int64) error {
	var dup bool
	if err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_categories WHERE kind = $1 AND lower(name) = lower($2) AND id <> $3)`,
		kind, name, except).Scan(&dup); err != nil {
		return err
	}
	if dup {
		return inputErr("Loại %s %q đã có", kindWord(kind), name)
	}
	return nil
}

// AddCategory thêm loại thu chi (3.9; quyền Sửa thiết lập): đứng sau các loại đã có, trước "Khác".
func AddCategory(ctx context.Context, c db.Conn, actor *auth.User, in CategoryInput) (*Category, error) {
	if err := auth.Require(actor, auth.PermAdmin, "thêm loại thu chi"); err != nil {
		return nil, err
	}
	if in.Kind != KindIn && in.Kind != KindOut {
		return nil, inputErr("Chọn loại thu hay chi")
	}
	switch in.Needs {
	case NeedsNone, NeedsVehicle, NeedsEmployee, NeedsContractor:
	case "":
		in.Needs = NeedsNone
	default:
		return nil, inputErr("Ô cần chọn không đúng")
	}
	name, err := cleanCatName(in.Name)
	if err != nil {
		return nil, err
	}
	x := &Category{Kind: in.Kind, Name: name, Needs: in.Needs, Active: true}
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := dupCat(ctx, tx, in.Kind, name, 0); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO cash_categories (kind, name, needs, pos)
			VALUES ($1, $2, $3, (SELECT coalesce(max(pos), 0) + 1 FROM cash_categories WHERE kind = $1 AND pos < 99)) RETURNING id`,
			in.Kind, name, in.Needs).Scan(&x.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.CashCategory, EntityID: x.ID,
			New: audit.Snapshot(fmt.Sprintf("Loại %s: %s", kindWord(in.Kind), name), map[string]any{"kind": in.Kind, "name": name, "needs": in.Needs})})
	})
	if err != nil {
		return nil, err
	}
	return x, nil
}

func getCat(ctx context.Context, c db.Conn, id int64) (*Category, error) {
	x := &Category{}
	err := c.QueryRow(ctx, `SELECT id, kind, name, needs, active FROM cash_categories WHERE id = $1`, id).Scan(&x.ID, &x.Kind, &x.Name, &x.Needs, &x.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, inputErr("Không có loại thu chi này")
	}
	return x, err
}

// RenameCategory đổi tên loại; phiếu cũ hiện tên mới (3.9).
func RenameCategory(ctx context.Context, c db.Conn, actor *auth.User, id int64, name string) error {
	if err := auth.Require(actor, auth.PermAdmin, "đổi tên loại thu chi"); err != nil {
		return err
	}
	name, err := cleanCatName(name)
	if err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		x, err := getCat(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.Name == name {
			return nil
		}
		if err := dupCat(ctx, tx, x.Kind, name, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cash_categories SET name = $2 WHERE id = $1`, id, name); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.CashCategory, EntityID: id,
			Field: "name", Old: audit.Text(x.Name), New: audit.Text(name)})
	})
}

// SetCategoryActive cho thôi dùng (active false) hoặc dùng lại loại; loại thôi dùng không chọn được nữa (3.9).
func SetCategoryActive(ctx context.Context, c db.Conn, actor *auth.User, id int64, active bool) error {
	if err := auth.Require(actor, auth.PermAdmin, "đổi loại thu chi"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		x, err := getCat(ctx, tx, id)
		if err != nil || x.Active == active {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cash_categories SET active = $2 WHERE id = $1`, id, active); err != nil {
			return err
		}
		act := audit.Discontinue
		if active {
			act = audit.Reactivate
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: act, EntityType: audit.CashCategory, EntityID: id,
			New: audit.Text(x.Name)})
	})
}

// Pick là một dòng ô chọn (xe, nhân viên, thầu) của khung phiếu chi.
type Pick struct {
	ID   int64
	Text string
}

// Picks là các ô chọn xe, nhân viên, thầu (3.1): xe, nhân viên đang dùng; thầu theo mã.
type Picks struct{ Vehicles, Employees, Contractors []Pick }

// Choices đọc các ô chọn của khung phiếu chi.
func Choices(ctx context.Context, c db.Conn) (*Picks, error) {
	read := func(q string) ([]Pick, error) {
		rows, err := c.Query(ctx, q)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Pick, error) {
			var p Pick
			return p, r.Scan(&p.ID, &p.Text)
		})
	}
	p := &Picks{}
	var err error
	if p.Vehicles, err = read(`SELECT id, plate || coalesce(nullif(' · ' || name, ' · '), '') FROM vehicles WHERE active ORDER BY plate`); err != nil {
		return nil, err
	}
	if p.Employees, err = read(`SELECT id, code || ' · ' || name FROM employees WHERE active ORDER BY code`); err != nil {
		return nil, err
	}
	if p.Contractors, err = read(`SELECT id, code || ' · ' || name FROM customers WHERE is_contractor ORDER BY code`); err != nil {
		return nil, err
	}
	return p, nil
}
