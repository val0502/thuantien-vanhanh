// Package purchasing: nhà cung cấp, phiếu nhập, phiếu chi trả NCC và tiền xe (specs/006-nhap-hang).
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
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/sales"
	"thuantien/internal/textnorm"
	"thuantien/internal/vietqr"
)

// InputError: dữ liệu người nhập sai; màn hình báo lại, không phải lỗi máy chủ.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, args ...any) error { return &InputError{fmt.Sprintf(format, args...)} }

// ErrNotFound: không có NCC, phiếu này.
var ErrNotFound = errors.New("không có chứng từ này")

// Supplier là một nhà cung cấp kèm công nợ: số phiếu nhập (chưa hủy), số phiếu chưa trả hết, đang nợ.
type Supplier struct {
	ID        int64
	Code      string
	Name      string
	Phone     string
	Address   string
	Note      string
	CreatedAt time.Time
	Purchases int
	Unpaid    int
	Debt      int64
	// Ngân hàng của NCC (specs/009-so-quy câu chuyện 7.1): mã trong danh sách VietQR; trống là chưa có.
	BankCode, BankAccount, BankHolder string
}

// BankName là tên ngân hàng của NCC để hiện ("" nếu chưa có).
func (s *Supplier) BankName() string {
	if b, ok := vietqr.ByCode(s.BankCode); ok {
		return b.Short
	}
	return s.BankCode
}

// SupplierInput là khung thêm, sửa NCC.
type SupplierInput struct {
	Name, Phone, Address, Note        string
	BankCode, BankAccount, BankHolder string
}

func (in *SupplierInput) clean() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Address = strings.TrimSpace(in.Address)
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.Name == "":
		return inputErr("Ghi tên nhà cung cấp")
	case utf8.RuneCountInString(in.Name) > 120:
		return inputErr("Tên nhà cung cấp tối đa 120 chữ")
	case utf8.RuneCountInString(in.Phone) > 30:
		return inputErr("Số điện thoại tối đa 30 chữ")
	case utf8.RuneCountInString(in.Address) > 300 || utf8.RuneCountInString(in.Note) > 300:
		return inputErr("Địa chỉ, ghi chú tối đa 300 chữ")
	}
	in.BankCode = strings.TrimSpace(in.BankCode)
	in.BankAccount = strings.Map(func(r rune) rune {
		if r == ' ' || r == '.' || r == '-' {
			return -1
		}
		return r
	}, in.BankAccount)
	in.BankHolder = strings.ToUpper(textnorm.Fold(in.BankHolder))
	if in.BankCode != "" {
		if _, ok := vietqr.ByCode(in.BankCode); !ok {
			return inputErr("Chọn ngân hàng trong danh sách")
		}
	}
	switch {
	case in.BankAccount != "" && in.BankCode == "":
		return inputErr("Có số tài khoản thì chọn ngân hàng")
	case in.BankAccount != "" && (len(in.BankAccount) < 6 || len(in.BankAccount) > 19 || strings.Trim(in.BankAccount, "0123456789") != ""):
		return inputErr("Số tài khoản là 6 tới 19 chữ số")
	case utf8.RuneCountInString(in.BankHolder) > 80:
		return inputErr("Chủ tài khoản tối đa 80 chữ")
	}
	return nil
}

// CreateSupplier thêm NCC (tiêu chí 1.11): mọi tài khoản bán hàng; mã NCC tiếp theo; nhật ký cùng giao dịch.
func CreateSupplier(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in SupplierInput) (*Supplier, error) {
	if err := auth.Require(actor, auth.PermPurchase, "thêm nhà cung cấp"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, err := sales.NextCode(ctx, tx, "NCC")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO suppliers (code, name, phone, address, note, bank_code, bank_account, bank_holder, created_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`, code, in.Name, in.Phone, in.Address, in.Note,
			in.BankCode, in.BankAccount, in.BankHolder, now, actor.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Supplier, EntityID: id,
			New: audit.Snapshot(code+" "+in.Name, map[string]any{"code": code, "name": in.Name, "phone": in.Phone,
				"address": in.Address, "note": in.Note, "bank_code": in.BankCode, "bank_account": in.BankAccount, "bank_holder": in.BankHolder})})
	})
	if err != nil {
		return nil, err
	}
	return GetSupplier(ctx, c, id)
}

// UpdateSupplier sửa tên, điện thoại, địa chỉ, ghi chú (tiêu chí 3.7): mã không đổi; mỗi ô đổi một dòng nhật ký.
func UpdateSupplier(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in SupplierInput) (*Supplier, error) {
	if err := auth.Require(actor, auth.PermPurchase, "sửa nhà cung cấp"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var old SupplierInput
		err := tx.QueryRow(ctx, `SELECT name, phone, address, note, bank_code, bank_account, bank_holder FROM suppliers WHERE id = $1 FOR UPDATE`, id).
			Scan(&old.Name, &old.Phone, &old.Address, &old.Note, &old.BankCode, &old.BankAccount, &old.BankHolder)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		changes := []struct{ field, o, n string }{
			{"name", old.Name, in.Name}, {"phone", old.Phone, in.Phone}, {"address", old.Address, in.Address}, {"note", old.Note, in.Note},
			{"bank_code", old.BankCode, in.BankCode}, {"bank_account", old.BankAccount, in.BankAccount}, {"bank_holder", old.BankHolder, in.BankHolder},
		}
		changed := false
		for _, ch := range changes {
			if ch.o == ch.n {
				continue
			}
			changed = true
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Supplier,
				EntityID: id, Field: ch.field, Old: audit.Text(ch.o), New: audit.Text(ch.n)}); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE suppliers SET name = $2, phone = $3, address = $4, note = $5, bank_code = $6, bank_account = $7,
			bank_holder = $8 WHERE id = $1`, id, in.Name, in.Phone, in.Address, in.Note, in.BankCode, in.BankAccount, in.BankHolder)
		return err
	})
	if err != nil {
		return nil, err
	}
	return GetSupplier(ctx, c, id)
}

// purchaseDebt (với p là purchases): nợ của phiếu nhập = tiền hàng − đã trả qua phiếu chi (FR-408); tiền xe không vào nợ.
const purchaseDebt = `(p.goods_total - COALESCE((SELECT sum(a.amount) FROM payout_allocations a WHERE a.purchase_id = p.id), 0))`

const supplierCols = `SELECT s.id, s.code, s.name, s.phone, s.address, s.note, s.created_at, s.bank_code, s.bank_account, s.bank_holder,
		COALESCE(d.n, 0), COALESCE(d.unpaid, 0), COALESCE(d.debt, 0)
	FROM suppliers s
	LEFT JOIN LATERAL (SELECT count(*) AS n, count(*) FILTER (WHERE x.debt > 0) AS unpaid, sum(x.debt)::bigint AS debt
		FROM (SELECT ` + purchaseDebt + ` AS debt FROM purchases p WHERE p.supplier_id = s.id AND p.status = 'done') x) d ON true`

func scanSupplier(row pgx.Row) (Supplier, error) {
	var s Supplier
	err := row.Scan(&s.ID, &s.Code, &s.Name, &s.Phone, &s.Address, &s.Note, &s.CreatedAt, &s.BankCode, &s.BankAccount, &s.BankHolder,
		&s.Purchases, &s.Unpaid, &s.Debt)
	return s, err
}

// GetSupplier đọc một NCC kèm công nợ.
func GetSupplier(ctx context.Context, c db.Conn, id int64) (*Supplier, error) {
	s, err := scanSupplier(c.QueryRow(ctx, supplierCols+` WHERE s.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// SupplierList là trang Nhà cung cấp (tiêu chí 3.1): mọi NCC theo tên, tổng đang nợ.
type SupplierList struct {
	Suppliers []Supplier
	TotalDebt int64
}

// ListSuppliers đọc mọi NCC (cửa hàng có ít NCC: không chia trang).
func ListSuppliers(ctx context.Context, c db.Conn) (*SupplierList, error) {
	rows, err := c.Query(ctx, supplierCols+` ORDER BY s.name, s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &SupplierList{}
	for rows.Next() {
		s, err := scanSupplier(rows)
		if err != nil {
			return nil, err
		}
		out.Suppliers = append(out.Suppliers, s)
		out.TotalDebt += s.Debt
	}
	return out, rows.Err()
}

// PurchaseRow là một phiếu nhập trong bảng của trang NCC.
type PurchaseRow struct {
	ID           int64
	Code         string
	ReceivedOn   time.Time
	GoodsTotal   int64
	Paid         int64
	Debt         int64
	FreightTotal int64
	Status       string
	Opening      bool  // nợ đầu kỳ (đặc tả 011 T7)
	SupplierID   int64 // ListPurchases
	SupplierCode string
	SupplierName string
}

// SupplierPurchases: các phiếu nhập của NCC, mới nhất trước (câu chuyện 3 tiêu chí 2).
func SupplierPurchases(ctx context.Context, c db.Conn, supplierID int64) ([]PurchaseRow, error) {
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.received_on, p.goods_total, p.goods_total - `+purchaseDebt+`, `+purchaseDebt+`,
			p.freight_total, p.status, p.opening
		FROM purchases p WHERE p.supplier_id = $1 ORDER BY p.received_on DESC, p.id DESC`, supplierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PurchaseRow
	for rows.Next() {
		var r PurchaseRow
		if err := rows.Scan(&r.ID, &r.Code, &r.ReceivedOn, &r.GoodsTotal, &r.Paid, &r.Debt, &r.FreightTotal, &r.Status, &r.Opening); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PayoutRow là một phiếu chi trả NCC trong bảng của trang NCC; To là mã các phiếu nhập được trừ vào.
type PayoutRow struct {
	ID        int64
	Code      string
	Kind      string // supplier | freight (PurchasePayouts)
	CreatedAt time.Time
	Method    string
	Amount    int64
	Note      string
	To        []string
}

// SupplierPayouts: các phiếu chi trả NCC, mới nhất trước.
func SupplierPayouts(ctx context.Context, c db.Conn, supplierID int64) ([]PayoutRow, error) {
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.created_at, o.method, o.amount, o.note,
			COALESCE((SELECT array_agg(p.code ORDER BY p.received_on, p.id) FROM payout_allocations a JOIN purchases p ON p.id = a.purchase_id
				WHERE a.payout_id = o.id), '{}')
		FROM payouts o WHERE o.kind = 'supplier' AND o.supplier_id = $1 ORDER BY o.created_at DESC, o.id DESC`, supplierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PayoutRow
	for rows.Next() {
		var r PayoutRow
		if err := rows.Scan(&r.ID, &r.Code, &r.CreatedAt, &r.Method, &r.Amount, &r.Note, &r.To); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PurchasePayouts: phiếu chi của một phiếu nhập: phần trả NCC trừ vào phiếu (Amount là phần trừ vào) và phiếu chi tiền xe.
func PurchasePayouts(ctx context.Context, c db.Conn, purchaseID int64) ([]PayoutRow, error) {
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.kind, o.created_at, o.method, a.amount, o.note
			FROM payout_allocations a JOIN payouts o ON o.id = a.payout_id WHERE a.purchase_id = $1
		UNION ALL SELECT o.id, o.code, o.kind, o.created_at, o.method, o.amount, o.payee
			FROM payouts o WHERE o.kind = 'freight' AND o.purchase_id = $1
		ORDER BY 2`, purchaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PayoutRow
	for rows.Next() {
		var r PayoutRow
		if err := rows.Scan(&r.ID, &r.Code, &r.Kind, &r.CreatedAt, &r.Method, &r.Amount, &r.Note); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SupplierDebt là một NCC mình còn nợ ở trang Công nợ (specs/009-so-quy câu chuyện 6.4).
type SupplierDebt struct {
	ID         int64
	Code, Name string
	Purchases  int // số phiếu nhập còn nợ
	Debt       int64
	OldestID   int64
	OldestCode string
	OldestOn   time.Time
}

// SupplierDebts đọc mọi NCC còn nợ, phiếu nhập còn nợ cũ nhất trước (cùng cách tính nợ với trang NCC).
func SupplierDebts(ctx context.Context, c db.Conn) ([]SupplierDebt, error) {
	rows, err := c.Query(ctx, `SELECT s.id, s.code, s.name, count(*)::int, sum(x.debt)::bigint,
			(array_agg(x.id ORDER BY x.received_on, x.id))[1], (array_agg(x.code ORDER BY x.received_on, x.id))[1], min(x.received_on)
		FROM (SELECT p.id, p.code, p.supplier_id, p.received_on, `+purchaseDebt+` AS debt FROM purchases p WHERE p.status = 'done') x
		JOIN suppliers s ON s.id = x.supplier_id
		WHERE x.debt > 0
		GROUP BY s.id ORDER BY min(x.received_on), s.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SupplierDebt, error) {
		var x SupplierDebt
		return x, r.Scan(&x.ID, &x.Code, &x.Name, &x.Purchases, &x.Debt, &x.OldestID, &x.OldestCode, &x.OldestOn)
	})
}
