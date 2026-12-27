package audit

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thuantien/internal/db"
)

// Trang ⚙ Nhật ký (specs/007-tai-khoan-phan-quyen câu chuyện 6): nhật ký sửa đổi hợp nhật ký đăng nhập.

// Kind là một loại việc ở ô lọc của trang Nhật ký.
type Kind struct {
	Code, Label string
	types       []EntityType // loại đối tượng thuộc loại việc này
	where       string       // điều kiện riêng (khi không theo loại đối tượng)
}

// Kinds là các loại việc, theo thứ tự ô lọc (câu chuyện 6.2).
var Kinds = []Kind{
	{Code: "account", Label: "Tài khoản", types: []EntityType{Account}},
	{Code: "perm", Label: "Quyền", where: `(a.entity_type IN ('user', 'role') AND (a.field LIKE 'perm%' OR a.field = 'role'))`},
	{Code: "role", Label: "Vai trò", types: []EntityType{Role}},
	{Code: "staff", Label: "Nhân viên", types: []EntityType{Employee, Job}},
	{Code: "stop", Label: "Ngưng làm việc", where: `a.action = 'stop_work'`},
	{Code: "setting", Label: "Thiết lập", types: []EntityType{Setting}},
	{Code: "catalog", Label: "Hàng hóa", types: []EntityType{Product, ProductUnit, ProductFamily, Category, Brand, Unit, Attribute, ImportBatch, ProductUnitPrice}},
	{Code: "sales", Label: "Bán hàng, khách", types: []EntityType{SaleOrder, Receipt, SaleReturn, SaleDraft, Customer, Booking, Part, BookingPayment}},
	{Code: "delivery", Label: "Giao hàng", types: []EntityType{Delivery, Trip, Vehicle, Courier, Run}},
	{Code: "stock", Label: "Nhập hàng, kho", types: []EntityType{Supplier, Purchase, Payout, StockCount}},
	{Code: "login", Label: "Đăng nhập"},
}

// Filter là bộ lọc trang Nhật ký; ngày From, To tính trọn ngày theo giờ Việt Nam (To gồm cả ngày đó).
type Filter struct {
	UserID   int64
	Kind     string
	From, To *time.Time
	Q        string
	Page     int // từ 1
}

// maxPage là số trang lớn nhất đọc được (10 triệu dòng).
const maxPage = 100000

// PageSize là số dòng một trang (câu chuyện 6.1).
const PageSize = 100

// Line là một dòng trang Nhật ký.
type Line struct {
	At          time.Time
	Actor       string
	Kind        string // nhãn loại việc
	Action      string
	Subject     string // đối tượng: mã, tên
	Field       string
	Old, New    string
	Login       bool
	LoginResult string
}

// loginResults là chữ của kết quả đăng nhập (login_events.result).
var loginResults = map[string]string{"ok": "Đăng nhập", "bad_password": "Sai mật khẩu", "locked_user": "Tài khoản đang tạm khóa", "locked_ip": "Máy đang tạm khóa"}

var actionText = map[string]string{"create": "Thêm", "update": "Sửa", "discontinue": "Ngừng", "reactivate": "Dùng lại", "delete": "Xóa",
	"restore": "Khôi phục", "change_code": "Đổi mã", "import": "Nhập file", "cancel": "Hủy", "approve": "Duyệt", "lock": "Khóa",
	"unlock": "Mở khóa", "reset_password": "Đặt lại mật khẩu", "stop_work": "Ngưng làm việc", "view": "Xem"}

const subjectSQL = `CASE a.entity_type
	WHEN 'product' THEN (SELECT code || ' ' || name FROM products WHERE id = a.entity_id)
	WHEN 'product_unit_price' THEN (SELECT code || ' ' || name FROM products WHERE id = a.entity_id)
	WHEN 'product_unit' THEN (SELECT p.code || ' ' || p.name FROM product_units pu JOIN products p ON p.id = pu.product_id WHERE pu.id = a.entity_id)
	WHEN 'product_family' THEN (SELECT code || ' ' || name FROM product_families WHERE id = a.entity_id)
	WHEN 'category' THEN (SELECT name FROM categories WHERE id = a.entity_id)
	WHEN 'brand' THEN (SELECT name FROM brands WHERE id = a.entity_id)
	WHEN 'unit' THEN (SELECT name FROM units WHERE id = a.entity_id)
	WHEN 'attribute' THEN (SELECT name FROM attributes WHERE id = a.entity_id)
	WHEN 'customer' THEN (SELECT code || ' ' || name FROM customers WHERE id = a.entity_id)
	WHEN 'supplier' THEN (SELECT code || ' ' || name FROM suppliers WHERE id = a.entity_id)
	WHEN 'sale_order' THEN (SELECT code FROM sale_orders WHERE id = a.entity_id)
	WHEN 'delivery' THEN (SELECT code FROM sale_orders WHERE id = a.entity_id)
	WHEN 'trip' THEN (SELECT o.code FROM delivery_trips t JOIN sale_orders o ON o.id = t.order_id WHERE t.id = a.entity_id)
	WHEN 'receipt' THEN (SELECT code FROM receipts WHERE id = a.entity_id)
	WHEN 'sale_return' THEN (SELECT code FROM sale_returns WHERE id = a.entity_id)
	WHEN 'booking' THEN (SELECT code FROM bookings WHERE id = a.entity_id)
	WHEN 'purchase' THEN (SELECT code FROM purchases WHERE id = a.entity_id)
	WHEN 'payout' THEN (SELECT code FROM payouts WHERE id = a.entity_id)
	WHEN 'stock_count' THEN (SELECT code FROM stock_counts WHERE id = a.entity_id)
	WHEN 'vehicle' THEN (SELECT plate || ' ' || name FROM vehicles WHERE id = a.entity_id)
	WHEN 'employee' THEN (SELECT code || ' · ' || name FROM employees WHERE id = a.entity_id)
	WHEN 'courier' THEN (SELECT code || ' · ' || name FROM employees WHERE id = a.entity_id)
	WHEN 'run' THEN (SELECT 'Xe đi số ' || no || ' ngày ' || to_char(run_date, 'DD/MM/YYYY') FROM runs WHERE id = a.entity_id)
	WHEN 'user' THEN (SELECT username FROM users WHERE id = a.entity_id)
	WHEN 'role' THEN (SELECT name FROM roles WHERE id = a.entity_id)
	WHEN 'job' THEN (SELECT name FROM jobs WHERE id = a.entity_id)
	END`

func kindOf(code string) *Kind {
	for i := range Kinds {
		if Kinds[i].Code == code {
			return &Kinds[i]
		}
	}
	return nil
}

func kindLabel(et string) string {
	for _, k := range Kinds {
		for _, t := range k.types {
			if string(t) == et {
				return k.Label
			}
		}
	}
	return et
}

// Search đọc một trang Nhật ký theo bộ lọc, mới nhất trước; more là còn trang sau. Loại việc lạ coi như không lọc.
func Search(ctx context.Context, c db.Conn, f Filter) (lines []Line, more bool, err error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Page > maxPage { // số trang quá lớn: OFFSET tràn số
		f.Page = maxPage
	}
	args := []any{}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	var aw, lw []string // điều kiện của nhật ký sửa đổi, của nhật ký đăng nhập
	if f.UserID != 0 {
		p := arg(f.UserID)
		aw = append(aw, "a.actor_id = "+p)
		lw = append(lw, "(l.user_id = "+p+" OR lower(l.username) = (SELECT lower(username) FROM users WHERE id = "+p+"))")
	}
	if f.From != nil {
		p := arg(f.From.Format("2006-01-02"))
		aw = append(aw, "a.at >= ("+p+"::date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')")
		lw = append(lw, "l.at >= ("+p+"::date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')")
	}
	if f.To != nil {
		p := arg(f.To.Format("2006-01-02"))
		aw = append(aw, "a.at < (("+p+"::date + 1)::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')")
		lw = append(lw, "l.at < (("+p+"::date + 1)::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')")
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		p := arg("%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%")
		aw = append(aw, "(s.subject ILIKE "+p+" OR a.field ILIKE "+p+")")
		lw = append(lw, "(l.username ILIKE "+p+" OR l.ip ILIKE "+p+")")
	}
	audits, logins := true, true
	if k := kindOf(f.Kind); k != nil {
		switch {
		case k.Code == "login":
			audits = false
		case k.where != "":
			logins = false
			aw = append(aw, k.where)
		default:
			logins = false
			ts := make([]string, len(k.types))
			for i, t := range k.types {
				ts[i] = string(t)
			}
			aw = append(aw, "a.entity_type = ANY("+arg(ts)+")")
		}
	}
	where := func(w []string) string {
		if len(w) == 0 {
			return ""
		}
		return " WHERE " + strings.Join(w, " AND ")
	}
	var parts []string
	if audits {
		parts = append(parts, `SELECT a.at, 1 AS src, a.id, u.username, a.entity_type, a.action, COALESCE(s.subject, '#' || a.entity_id),
			COALESCE(a.field, ''), COALESCE(a.old_value->>'text', ''), COALESCE(a.new_value->>'text', '')
			FROM audit_log a JOIN users u ON u.id = a.actor_id CROSS JOIN LATERAL (SELECT `+subjectSQL+` AS subject) s`+where(aw))
	}
	if logins {
		parts = append(parts, `SELECT l.at, 2, l.id, l.username, '', l.result, l.ip, '', '', '' FROM login_events l`+where(lw))
	}
	sql := strings.Join(parts, " UNION ALL ") + fmt.Sprintf(" ORDER BY 1 DESC, 2, 3 DESC LIMIT %d OFFSET %d", PageSize+1, (f.Page-1)*PageSize)
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		var src, id int64
		var et string
		if err := rows.Scan(&l.At, &src, &id, &l.Actor, &et, &l.Action, &l.Subject, &l.Field, &l.Old, &l.New); err != nil {
			return nil, false, err
		}
		if src == 2 {
			l.Login, l.Kind, l.LoginResult = true, "Đăng nhập", loginResults[l.Action]
			l.Action = l.LoginResult
		} else {
			l.Kind = kindLabel(et)
			if t, ok := actionText[l.Action]; ok {
				l.Action = t
			}
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(lines) > PageSize {
		return lines[:PageSize], true, nil
	}
	return lines, false, nil
}

// Actor là một tài khoản ở ô lọc người.
type Actor struct {
	ID       int64
	Username string
}

// Actors là mọi tài khoản (cả đã khóa), theo tên đăng nhập.
func Actors(ctx context.Context, c db.Conn) ([]Actor, error) {
	rows, err := c.Query(ctx, `SELECT id, username FROM users ORDER BY lower(username)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Actor
	for rows.Next() {
		var a Actor
		if err := rows.Scan(&a.ID, &a.Username); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
