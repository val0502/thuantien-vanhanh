// Package audit ghi nhật ký thay đổi (FR-029, constitution IV). Record là đường ghi nhật ký duy
// nhất; luôn gọi trong cùng giao dịch với thay đổi.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"thuantien/internal/db"
)

// Action là việc đã làm (data-model.md audit_log.action).
type Action string

const (
	Create      Action = "create"
	Update      Action = "update"
	Discontinue Action = "discontinue"
	Reactivate  Action = "reactivate"
	Delete      Action = "delete"
	Restore     Action = "restore"
	ChangeCode  Action = "change_code"
	Import      Action = "import"
	Cancel      Action = "cancel"
	Approve     Action = "approve" // duyệt phiếu kiểm kho (specs/006-nhap-hang)

	// Tài khoản, nhân viên (specs/007-tai-khoan-phan-quyen).
	Lock          Action = "lock"
	Unlock        Action = "unlock"
	ResetPassword Action = "reset_password"
	StopWork      Action = "stop_work"
	View          Action = "view" // mở xem khối hồ sơ riêng (đề xuất 24)
)

// EntityType là loại đối tượng (data-model.md audit_log.entity_type).
type EntityType string

const (
	Product       EntityType = "product"
	ProductUnit   EntityType = "product_unit"
	ProductFamily EntityType = "product_family"
	Category      EntityType = "category"
	Brand         EntityType = "brand"
	Unit          EntityType = "unit"
	Attribute     EntityType = "attribute"
	ImportBatch   EntityType = "import_batch"

	// Bán hàng (specs/002-ban-hang-tai-quay/data-model.md "Nhật ký").
	ProductUnitPrice EntityType = "product_unit_price"
	Setting          EntityType = "setting"
	SaleOrder        EntityType = "sale_order"
	Receipt          EntityType = "receipt"
	SaleReturn       EntityType = "sale_return"
	SaleDraft        EntityType = "sale_draft"
	Customer         EntityType = "customer" // khách, thầu (specs/003-khach-hang)

	// Giao hàng (specs/004-giao-hang/data-model.md "Nhật ký").
	Delivery EntityType = "delivery"
	Trip     EntityType = "trip"
	Vehicle  EntityType = "vehicle"
	Courier  EntityType = "courier"

	// Đơn đặt, phần giao, chuyến xe, phiếu thu đơn đặt (specs/005-don-dat).
	Booking        EntityType = "booking"
	Part           EntityType = "part"
	Run            EntityType = "run"
	BookingPayment EntityType = "booking_payment"

	// Nhập hàng, nhà cung cấp, phiếu chi, kiểm kho (specs/006-nhap-hang).
	Supplier   EntityType = "supplier"
	Purchase   EntityType = "purchase"
	Payout     EntityType = "payout"
	StockCount EntityType = "stock_count"

	// specs/007-tai-khoan-phan-quyen.
	Account  EntityType = "user"
	Role     EntityType = "role"
	Employee EntityType = "employee"
	Job      EntityType = "job"

	// specs/009-so-quy.
	BankAccount  EntityType = "bank_account"
	CashCategory EntityType = "cash_category"
	OtherReceipt EntityType = "other_receipt"
	FundTransfer EntityType = "fund_transfer"
	FundOpening  EntityType = "fund_opening"
	CashClosing  EntityType = "cash_closing"
)

// Value là giá trị cũ hoặc mới: máy đọc được (ID hoặc Value hoặc Snapshot) kèm chữ hiển thị Text
// (data-model.md audit_log.old_value, audit_log.new_value).
type Value struct {
	ID       *int64 `json:"id,omitempty"`
	Value    any    `json:"value,omitempty"`
	Text     string `json:"text"`
	Snapshot any    `json:"snapshot,omitempty"`
}

// Ref là giá trị trỏ tới một bản ghi khác, vd nhóm hàng {id: 12, text: "SẮT THÉP>>SẮT HỘP"}.
func Ref(id int64, text string) *Value { return &Value{ID: &id, Text: text} }

// Text là giá trị chữ hoặc số đã viết thành chữ; value và text như nhau.
func Text(s string) *Value { return &Value{Value: s, Text: s} }

// Snapshot chép toàn bộ một bản ghi (dùng cho create, delete; restore chưa dùng ở 0.1.0).
func Snapshot(text string, v any) *Value { return &Value{Text: text, Snapshot: v} }

// Entry là một dòng nhật ký.
type Entry struct {
	ActorID       int64
	Action        Action
	EntityType    EntityType
	EntityID      int64
	Field         string // trống nếu thao tác cả bản ghi
	Old, New      *Value
	ImportBatchID *int64
}

// Record ghi một dòng nhật ký bằng c (giao dịch đang làm thay đổi).
func Record(ctx context.Context, c db.Conn, e Entry) error {
	if e.ActorID == 0 {
		return errors.New("nhật ký: thiếu người làm")
	}
	if e.Action == "" || e.EntityType == "" || e.EntityID == 0 {
		return errors.New("nhật ký: thiếu hành động hoặc đối tượng")
	}
	oldJSON, err := marshal(e.Old)
	if err != nil {
		return err
	}
	newJSON, err := marshal(e.New)
	if err != nil {
		return err
	}
	var field *string
	if e.Field != "" {
		field = &e.Field
	}
	_, err = c.Exec(ctx, `INSERT INTO audit_log
		(actor_id, action, entity_type, entity_id, field, old_value, new_value, import_batch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		e.ActorID, string(e.Action), string(e.EntityType), e.EntityID, field, oldJSON, newJSON, e.ImportBatchID)
	return err
}

func marshal(v *Value) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

// Row là một dòng nhật ký đọc ra để hiển thị.
type Row struct {
	At            time.Time
	ActorName     string
	Action        Action
	Field         string
	Old, New      *Value
	ImportBatchID *int64
}

// OldText là chữ hiển thị của giá trị cũ.
func (r Row) OldText() string { return text(r.Old) }

// NewText là chữ hiển thị của giá trị mới.
func (r Row) NewText() string { return text(r.New) }

func text(v *Value) string {
	if v == nil {
		return ""
	}
	return v.Text
}

// List đọc nhật ký của một đối tượng, cũ trước.
func List(ctx context.Context, c db.Conn, et EntityType, id int64) ([]Row, error) {
	rows, err := c.Query(ctx, `SELECT a.at, u.username, a.action, COALESCE(a.field, ''), a.old_value, a.new_value, a.import_batch_id
		FROM audit_log a JOIN users u ON u.id = a.actor_id
		WHERE a.entity_type = $1 AND a.entity_id = $2
		ORDER BY a.at, a.id`, string(et), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		var action string
		var oldRaw, newRaw []byte
		if err := rows.Scan(&r.At, &r.ActorName, &action, &r.Field, &oldRaw, &newRaw, &r.ImportBatchID); err != nil {
			return nil, err
		}
		r.Action = Action(action)
		if r.Old, err = unmarshal(oldRaw); err != nil {
			return nil, err
		}
		if r.New, err = unmarshal(newRaw); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func unmarshal(raw []byte) (*Value, error) {
	if raw == nil {
		return nil, nil
	}
	var v Value
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}
