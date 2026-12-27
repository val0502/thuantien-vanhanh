package delivery

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Sổ địa chỉ giao của khách (specs/008-so-dia-chi-giao, FR-801–FR-808). So trùng bằng hàm addr_key của cơ sở dữ
// liệu (chữ thường, gộp khoảng trắng; migration 00031), một nguồn cho cả thêm, sửa, lọc.

// Address là một dòng sổ địa chỉ giao. ID 0 với FromCustomer: địa chỉ trong thông tin khách, chưa có trong sổ.
// OrderCode, At: lần dùng gần nhất (trống nếu chưa dùng); Added: lúc thêm. Receiver giữ cho chỗ gọi cũ (luôn trống
// từ 0.5.0, đặc tả 004 phần thêm 2).
type Address struct {
	ID           int64
	Address      string
	Receiver     string
	Phone        string
	OrderCode    string
	At           time.Time
	Added        time.Time
	FromCustomer bool
}

// MaxBook là số dòng tối đa của sổ một khách (trường hợp biên 1).
const MaxBook = 100

// AuditField là trường nhật ký khách của các thao tác sổ địa chỉ.
const AuditField = "delivery_address"

const bookCols = `id, address, phone, coalesce(used_code, ''), coalesce(used_at, 'epoch'::timestamptz), created_at`

func scanAddr(r pgx.Row) (Address, error) {
	var a Address
	err := r.Scan(&a.ID, &a.Address, &a.Phone, &a.OrderCode, &a.At, &a.Added)
	if a.OrderCode == "" {
		a.At = time.Time{}
	}
	return a, err
}

// Book là sổ địa chỉ của khách custID, mới trước (lần dùng, chưa dùng thì lúc thêm), lọc theo q (không phân biệt
// hoa thường, khoảng trắng thừa), rồi địa chỉ trong thông tin khách nếu chưa trùng dòng nào (FR-805).
func Book(ctx context.Context, c db.Conn, custID int64, q string) ([]Address, error) {
	q = strings.TrimSpace(q)
	rows, err := c.Query(ctx, `SELECT `+bookCols+` FROM customer_addresses
		WHERE customer_id = $1 AND ($2 = '' OR strpos(addr_key, addr_key($2)) > 0)
		ORDER BY coalesce(used_at, created_at) DESC, id DESC LIMIT $3`, custID, q, MaxBook)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Address, error) { return scanAddr(r) })
	if err != nil {
		return nil, err
	}
	var own Address
	var inBook bool
	err = c.QueryRow(ctx, `SELECT c.address, c.phone, EXISTS (SELECT 1 FROM customer_addresses a WHERE a.customer_id = c.id
			AND a.addr_key = addr_key(c.address))
		FROM customers c WHERE c.id = $1 AND btrim(c.address) <> '' AND ($2 = '' OR strpos(addr_key(c.address), addr_key($2)) > 0)`,
		custID, q).Scan(&own.Address, &own.Phone, &inBook)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if !inBook {
		own.FromCustomer = true
		out = append(out, own)
	}
	return out, nil
}

// PastAddresses là cả sổ địa chỉ của khách (chỗ gọi từ 004: màn bán hàng, Chờ giao).
func PastAddresses(ctx context.Context, c db.Conn, custID int64) ([]Address, error) {
	return Book(ctx, c, custID, "")
}

// LastUsed là dòng sổ dùng gần nhất của khách (điền sẵn, FR-804); false nếu chưa giao lần nào.
func LastUsed(ctx context.Context, c db.Conn, custID int64) (Address, bool, error) {
	a, err := scanAddr(c.QueryRow(ctx, `SELECT `+bookCols+` FROM customer_addresses
		WHERE customer_id = $1 AND used_at IS NOT NULL ORDER BY used_at DESC, id DESC LIMIT 1`, custID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Address{}, false, nil
	}
	return a, err == nil, err
}

// cleanAddr gộp khoảng trắng địa chỉ, bỏ khoảng trắng đầu cuối số; sai thì *InputError (FR-801).
func cleanAddr(addr, phone string) (string, string, error) {
	addr, phone = strings.Join(strings.Fields(addr), " "), strings.TrimSpace(phone)
	switch {
	case addr == "" || phone == "":
		return "", "", &InputError{"Ghi địa chỉ và số điện thoại người nhận"}
	case utf8.RuneCountInString(addr) > 300:
		return "", "", &InputError{"Địa chỉ tối đa 300 ký tự"}
	case utf8.RuneCountInString(phone) > 30:
		return "", "", &InputError{"Số điện thoại tối đa 30 ký tự"}
	}
	return addr, phone, nil
}

func addrText(addr, phone string) string { return addr + " · " + phone }

// lockCustomer khóa dòng khách (thêm, sửa, xóa sổ của một khách đi lần lượt: đếm 100 dòng, trùng); ErrNotFound nếu
// không có.
func lockCustomer(ctx context.Context, tx pgx.Tx, custID int64) error {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE id = $1 FOR UPDATE`, custID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// AddAddress thêm địa chỉ vào sổ của khách custID ngay (FR-802). Trùng một dòng có sẵn thì trả dòng đó, true,
// không thêm (câu chuyện 1 tiêu chí 8). Cần quyền Bán hàng (FR-807).
func AddAddress(ctx context.Context, c db.Conn, actor *auth.User, custID int64, addr, phone string) (Address, bool, error) {
	if err := auth.Require(actor, auth.PermSell, "thêm địa chỉ giao"); err != nil {
		return Address{}, false, err
	}
	addr, phone, err := cleanAddr(addr, phone)
	if err != nil {
		return Address{}, false, err
	}
	var out Address
	var dup bool
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockCustomer(ctx, tx, custID); err != nil {
			return err
		}
		a, err := scanAddr(tx.QueryRow(ctx, `SELECT `+bookCols+` FROM customer_addresses WHERE customer_id = $1 AND addr_key = addr_key($2)`, custID, addr))
		if err == nil {
			out, dup = a, true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM customer_addresses WHERE customer_id = $1`, custID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxBook {
			return &InputError{"Sổ địa chỉ đã đủ 100 dòng, xóa bớt ở trang Khách hàng"}
		}
		if out, err = scanAddr(tx.QueryRow(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by)
			VALUES ($1, $2, $3, $4) RETURNING `+bookCols, custID, addr, phone, actor.ID)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Customer,
			EntityID: custID, Field: AuditField, New: audit.Text(addrText(addr, phone))})
	})
	return out, dup, err
}

// UpdateAddress sửa dòng id trong sổ của khách custID (câu chuyện 2 tiêu chí 2); dòng không thuộc khách thì
// ErrNotFound; trùng dòng khác thì *InputError. Không đổi đơn đã có (FR-806).
func UpdateAddress(ctx context.Context, c db.Conn, actor *auth.User, custID, id int64, addr, phone string) error {
	if err := auth.Require(actor, auth.PermSell, "sửa địa chỉ giao"); err != nil {
		return err
	}
	addr, phone, err := cleanAddr(addr, phone)
	if err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockCustomer(ctx, tx, custID); err != nil {
			return err
		}
		var oldAddr, oldPhone string
		var taken bool
		err := tx.QueryRow(ctx, `SELECT address, phone, EXISTS (SELECT 1 FROM customer_addresses o WHERE o.customer_id = $1
				AND o.id <> $2 AND o.addr_key = addr_key($3))
			FROM customer_addresses WHERE customer_id = $1 AND id = $2`, custID, id, addr).Scan(&oldAddr, &oldPhone, &taken)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if taken {
			return &InputError{"Địa chỉ này đã có trong sổ"}
		}
		if oldAddr == addr && oldPhone == phone {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE customer_addresses SET address = $2, phone = $3 WHERE id = $1`, id, addr, phone); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Customer,
			EntityID: custID, Field: AuditField, Old: audit.Text(addrText(oldAddr, oldPhone)), New: audit.Text(addrText(addr, phone))})
	})
}

// DeleteAddress xóa dòng id khỏi sổ của khách custID (câu chuyện 2 tiêu chí 3); không thuộc khách thì ErrNotFound.
func DeleteAddress(ctx context.Context, c db.Conn, actor *auth.User, custID, id int64) error {
	if err := auth.Require(actor, auth.PermSell, "xóa địa chỉ giao"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := lockCustomer(ctx, tx, custID); err != nil {
			return err
		}
		var addr, phone string
		err := tx.QueryRow(ctx, `DELETE FROM customer_addresses WHERE customer_id = $1 AND id = $2 RETURNING address, phone`, custID, id).
			Scan(&addr, &phone)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Customer,
			EntityID: custID, Field: AuditField, Old: audit.Text(addrText(addr, phone))})
	})
}

// Remember đưa địa chỉ của đơn code (lúc at) vào sổ của khách custID và đánh dấu dùng (FR-803); gọi trong giao dịch
// đã kiểm quyền của đơn. Có rồi thì đổi SĐT, lần dùng (chỉ khi at mới hơn); chưa có thì thêm (bỏ qua khi sổ đủ
// 100 dòng). Khách 0 (khách lẻ), địa chỉ trống thì thôi. Không ghi nhật ký khách (nhật ký của đơn đã có).
func Remember(ctx context.Context, tx db.Conn, actor, custID int64, addr, phone string, at time.Time, code string) error {
	addr, phone = strings.Join(strings.Fields(addr), " "), strings.TrimSpace(phone)
	if custID == 0 || addr == "" {
		return nil
	}
	if utf8.RuneCountInString(phone) > 30 {
		phone = string([]rune(phone)[:30])
	}
	_, err := tx.Exec(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_at, created_by, used_at, used_code)
		SELECT $1, $2, $3, $4, $5, $4, $6
		WHERE (SELECT count(*) FROM customer_addresses WHERE customer_id = $1) < $7
			OR EXISTS (SELECT 1 FROM customer_addresses WHERE customer_id = $1 AND addr_key = addr_key($2))
		ON CONFLICT (customer_id, addr_key) DO UPDATE SET phone = EXCLUDED.phone, used_at = EXCLUDED.used_at, used_code = EXCLUDED.used_code
		WHERE customer_addresses.used_at IS NULL OR customer_addresses.used_at < EXCLUDED.used_at`,
		custID, addr, phone, at, actor, code, MaxBook)
	return err
}
