// Package bankacct: tài khoản ngân hàng nhận, chi chuyển khoản của cửa hàng; mỗi tài khoản là một quỹ
// (specs/009-so-quy câu chuyện 1, FR-901, FR-903).
package bankacct

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/settings"
	"thuantien/internal/textnorm"
	"thuantien/internal/vietqr"
)

// ErrNotFound: không có tài khoản.
var ErrNotFound = errors.New("không có tài khoản ngân hàng")

// InputError là lỗi dữ liệu người dùng sửa được; Field là ô (bank, account_no, holder, label, bank_account), trống
// là lỗi cả dòng.
type InputError struct{ Field, Msg string }

func (e *InputError) Error() string { return e.Msg }

func fieldErr(field, format string, a ...any) error { return &InputError{field, fmt.Sprintf(format, a...)} }

// Account là một tài khoản ngân hàng của cửa hàng.
type Account struct {
	ID        int64
	BankCode  string
	AccountNo string
	Holder    string
	Label     string
	Default   bool
	Active    bool
	Bank      vietqr.Bank // theo BankCode; trống nếu mã không còn trong danh sách
}

// QR: ngân hàng tạo được mã QR chuyển nhanh.
func (a Account) QR() bool { return a.Bank.QR }

// Grouped là số tài khoản chia nhóm 4 số cho dễ đọc: 0000 1111 2222.
func (a Account) Grouped() string { return group(a.AccountNo) }

// Display là tên hiện ở ô chọn, sổ quỹ: tên gọi (trống thì tên ngân hàng) · số tài khoản.
func (a Account) Display() string {
	name := a.Label
	if name == "" {
		name = a.Bank.Short
		if name == "" {
			name = a.BankCode
		}
	}
	return name + " · " + a.Grouped()
}

func group(no string) string {
	var b strings.Builder
	for i, r := range no {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Warning là lời báo khi lưu (T10).
func Warning(a *Account) string {
	if a != nil && !a.QR() {
		return "Ngân hàng này không tạo được mã QR"
	}
	return ""
}

// Input là dữ liệu thêm, sửa một tài khoản. AccountNo bỏ khoảng trắng, dấu chấm, gạch; Holder viết hoa không dấu
// như trên thẻ.
type Input struct {
	BankCode  string
	AccountNo string
	Holder    string
	Label     string
	Default   bool // chỉ khi thêm
}

func (in *Input) clean() error {
	in.BankCode = strings.TrimSpace(in.BankCode)
	if _, ok := vietqr.ByCode(in.BankCode); !ok {
		return fieldErr("bank", "Chọn ngân hàng trong danh sách")
	}
	in.AccountNo = strings.Map(func(r rune) rune {
		if r == ' ' || r == '.' || r == '-' {
			return -1
		}
		return r
	}, in.AccountNo)
	if in.AccountNo == "" {
		return fieldErr("account_no", "Ghi số tài khoản")
	}
	if len(in.AccountNo) < 6 || len(in.AccountNo) > 19 || strings.Trim(in.AccountNo, "0123456789") != "" {
		return fieldErr("account_no", "Số tài khoản là 6 tới 19 chữ số")
	}
	in.Holder = strings.ToUpper(textnorm.Fold(in.Holder))
	if in.Holder == "" {
		return fieldErr("holder", "Ghi chủ tài khoản")
	}
	if len([]rune(in.Holder)) > 80 {
		return fieldErr("holder", "Chủ tài khoản tối đa 80 ký tự")
	}
	in.Label = strings.Join(strings.Fields(in.Label), " ")
	if len([]rune(in.Label)) > 60 {
		return fieldErr("label", "Tên gọi tối đa 60 ký tự")
	}
	return nil
}

const cols = `id, bank_code, account_no, holder, label, is_default, active`

func scan(row pgx.Row) (*Account, error) {
	var a Account
	if err := row.Scan(&a.ID, &a.BankCode, &a.AccountNo, &a.Holder, &a.Label, &a.Default, &a.Active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a.Bank, _ = vietqr.ByCode(a.BankCode)
	return &a, nil
}

func query(ctx context.Context, c db.Conn, where string, args ...any) ([]Account, error) {
	rows, err := c.Query(ctx, `SELECT `+cols+` FROM bank_accounts `+where+` ORDER BY active DESC, is_default DESC, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// List là mọi tài khoản: đang dùng trước, mặc định đầu.
func List(ctx context.Context, c db.Conn) ([]Account, error) { return query(ctx, c, "") }

// Active là các tài khoản đang dùng, mặc định đầu.
func Active(ctx context.Context, c db.Conn) ([]Account, error) { return query(ctx, c, "WHERE active") }

// Get đọc một tài khoản.
func Get(ctx context.Context, c db.Conn, id int64) (*Account, error) {
	return scan(c.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE id = $1`, id))
}

// Default là tài khoản mặc định; nil khi chưa có tài khoản đang dùng.
func Default(ctx context.Context, c db.Conn) (*Account, error) {
	a, err := scan(c.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE is_default`))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return a, err
}

func lockTable(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `LOCK TABLE bank_accounts IN SHARE ROW EXCLUSIVE MODE`)
	return err
}

func dupActive(ctx context.Context, tx pgx.Tx, code, no string, except int64) (bool, error) {
	var dup bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE active AND bank_code = $1 AND account_no = $2 AND id <> $3)`,
		code, no, except).Scan(&dup)
	return dup, err
}

func record(ctx context.Context, tx pgx.Tx, actor int64, action audit.Action, a *Account) error {
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: action, EntityType: audit.BankAccount, EntityID: a.ID,
		New: audit.Snapshot(a.Display(), map[string]any{"bank": a.BankCode, "account_no": a.AccountNo, "holder": a.Holder,
			"label": a.Label, "default": a.Default, "active": a.Active})})
}

// Add thêm tài khoản (cần quyền Sửa thiết lập). Tài khoản đầu tiên, hoặc in.Default, là mặc định.
func Add(ctx context.Context, c db.Conn, actor *auth.User, in Input) (*Account, error) {
	if err := auth.Require(actor, auth.PermAdmin, "thêm tài khoản ngân hàng"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	var a *Account
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		if dup, err := dupActive(ctx, tx, in.BankCode, in.AccountNo, 0); err != nil || dup {
			if err == nil {
				err = fieldErr("account_no", "Tài khoản này đã có trong danh sách")
			}
			return err
		}
		var hasDefault bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE is_default)`).Scan(&hasDefault); err != nil {
			return err
		}
		def := in.Default || !hasDefault
		if def {
			if _, err := tx.Exec(ctx, `UPDATE bank_accounts SET is_default = false WHERE is_default`); err != nil {
				return err
			}
		}
		var err error
		a, err = scan(tx.QueryRow(ctx, `INSERT INTO bank_accounts (bank_code, account_no, holder, label, is_default, created_by)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+cols, in.BankCode, in.AccountNo, in.Holder, in.Label, def, actor.ID))
		if err != nil {
			return err
		}
		return record(ctx, tx, actor.ID, audit.Create, a)
	})
	return a, err
}

// used: tài khoản đã có khoản tiền (đổi ngân hàng, số thì sổ cũ sai).
func used(ctx context.Context, tx pgx.Tx, id int64) (bool, error) {
	var u bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_entries WHERE account_id = $1)
		OR EXISTS (SELECT 1 FROM fund_openings WHERE account_id = $1)`, id).Scan(&u)
	return u, err
}

// Update sửa tên gọi, chủ tài khoản; ngân hàng, số tài khoản chỉ đổi được khi chưa có khoản nào.
func Update(ctx context.Context, c db.Conn, actor *auth.User, id int64, in Input) error {
	if err := auth.Require(actor, auth.PermAdmin, "sửa tài khoản ngân hàng"); err != nil {
		return err
	}
	if err := in.clean(); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		old, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE id = $1`, id))
		if err != nil {
			return err
		}
		if old.BankCode != in.BankCode || old.AccountNo != in.AccountNo {
			if u, err := used(ctx, tx, id); err != nil || u {
				if err == nil {
					err = fieldErr("account_no", "Tài khoản đã có khoản thu chi, không đổi ngân hàng, số tài khoản được (thôi dùng rồi thêm tài khoản mới)")
				}
				return err
			}
			if old.Active {
				if dup, err := dupActive(ctx, tx, in.BankCode, in.AccountNo, id); err != nil || dup {
					if err == nil {
						err = fieldErr("account_no", "Tài khoản này đã có trong danh sách")
					}
					return err
				}
			}
		}
		a, err := scan(tx.QueryRow(ctx, `UPDATE bank_accounts SET bank_code = $2, account_no = $3, holder = $4, label = $5
			WHERE id = $1 RETURNING `+cols, id, in.BankCode, in.AccountNo, in.Holder, in.Label))
		if err != nil {
			return err
		}
		return record(ctx, tx, actor.ID, audit.Update, a)
	})
}

// SetDefault đặt tài khoản đang dùng id làm mặc định.
func SetDefault(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermAdmin, "đặt tài khoản mặc định"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		a, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE id = $1`, id))
		if err != nil {
			return err
		}
		if !a.Active {
			return fieldErr("", "Tài khoản %s đã thôi dùng: dùng lại trước", a.Display())
		}
		if a.Default {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE bank_accounts SET is_default = false WHERE is_default`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE bank_accounts SET is_default = true WHERE id = $1`, id); err != nil {
			return err
		}
		a.Default = true
		return record(ctx, tx, actor.ID, audit.Update, a)
	})
}

// Deactivate thôi dùng tài khoản: không còn ở ô chọn; sổ cũ giữ. Tài khoản mặc định chỉ thôi dùng được khi là tài
// khoản đang dùng cuối cùng.
func Deactivate(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermAdmin, "thôi dùng tài khoản ngân hàng"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		a, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE id = $1`, id))
		if err != nil {
			return err
		}
		if !a.Active {
			return nil
		}
		if a.Default {
			var others int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM bank_accounts WHERE active AND id <> $1`, id).Scan(&others); err != nil {
				return err
			}
			if others > 0 {
				return fieldErr("", "Tài khoản %s đang là mặc định: đặt tài khoản khác làm mặc định trước", a.Display())
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE bank_accounts SET active = false, is_default = false WHERE id = $1`, id); err != nil {
			return err
		}
		a.Active, a.Default = false, false
		return record(ctx, tx, actor.ID, audit.Discontinue, a)
	})
}

// Reactivate dùng lại tài khoản; chưa có mặc định thì thành mặc định.
func Reactivate(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermAdmin, "dùng lại tài khoản ngân hàng"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		a, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM bank_accounts WHERE id = $1`, id))
		if err != nil {
			return err
		}
		if a.Active {
			return nil
		}
		if dup, err := dupActive(ctx, tx, a.BankCode, a.AccountNo, id); err != nil || dup {
			if err == nil {
				err = fieldErr("", "Tài khoản %s đã có trong danh sách đang dùng", a.Display())
			}
			return err
		}
		var hasDefault bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE is_default)`).Scan(&hasDefault); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE bank_accounts SET active = true, is_default = $2 WHERE id = $1`, id, !hasDefault); err != nil {
			return err
		}
		a.Active, a.Default = true, !hasDefault
		return record(ctx, tx, actor.ID, audit.Reactivate, a)
	})
}

// Resolve chọn tài khoản cho một khoản có transfer đồng chuyển khoản (plan mục 1, T5): không chuyển khoản → nil; có
// id → phải đang dùng; không id → tài khoản mặc định (nil khi chưa có tài khoản).
func Resolve(ctx context.Context, c db.Conn, id *int64, transfer int64) (*int64, error) {
	if transfer <= 0 {
		return nil, nil
	}
	if id == nil {
		var def *int64
		err := c.QueryRow(ctx, `SELECT id FROM bank_accounts WHERE is_default`).Scan(&def)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return def, err
	}
	var active bool
	err := c.QueryRow(ctx, `SELECT active FROM bank_accounts WHERE id = $1`, *id).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fieldErr("bank_account", "Tài khoản ngân hàng không có hoặc đã thôi dùng")
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, fieldErr("bank_account", "Tài khoản ngân hàng đã thôi dùng: chọn tài khoản khác")
	}
	v := *id
	return &v, nil
}

// ImportLegacy (T11): chưa có tài khoản nào mà thiết lập cũ bank.name, bank.account, bank.holder đủ, tên khớp danh
// sách và số đúng dạng thì thêm thành tài khoản mặc định (người làm: he_thong). Trả true khi đã thêm.
func ImportLegacy(ctx context.Context, c db.Conn) (bool, error) {
	added := false
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockTable(ctx, tx); err != nil {
			return err
		}
		var any bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bank_accounts)`).Scan(&any); err != nil || any {
			return err
		}
		cfg, err := settings.Sales(ctx, tx)
		if err != nil {
			return err
		}
		b, ok := vietqr.Match(cfg.BankName)
		if !ok {
			return nil
		}
		in := Input{BankCode: b.Code, AccountNo: cfg.BankAccount, Holder: cfg.BankHolder}
		if in.clean() != nil {
			return nil
		}
		var sys int64
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, auth.SystemUsername).Scan(&sys); err != nil {
			return err
		}
		a, err := scan(tx.QueryRow(ctx, `INSERT INTO bank_accounts (bank_code, account_no, holder, is_default, created_by)
			VALUES ($1, $2, $3, true, $4) RETURNING `+cols, in.BankCode, in.AccountNo, in.Holder, sys))
		if err != nil {
			return err
		}
		added = true
		return record(ctx, tx, sys, audit.Create, a)
	})
	return added, err
}
