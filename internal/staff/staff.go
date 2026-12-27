// Package staff là hồ sơ nhân viên, chức vụ, khối hồ sơ riêng (specs/007-tai-khoan-phan-quyen câu chuyện 4, 5;
// research R6). Câu đọc danh sách, hồ sơ chung không bao giờ nối bảng employee_private: chỉ Private đọc bảng đó.
package staff

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// ErrNotFound: không có nhân viên (hay chức vụ) này.
var ErrNotFound = errors.New("không có nhân viên này")

// FieldErrors là lỗi theo từng ô của biểu mẫu (khóa là tên ô); báo mọi ô sai một lần.
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	msgs := make([]string, len(keys))
	for i, k := range keys {
		msgs[i] = e[k]
	}
	return strings.Join(msgs, "; ")
}

// InputError là lời báo cho người dùng (không gắn ô nào).
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// Giới tính, loại hợp đồng (data-model.md employees.gender, employees.contract_kind) và chữ hiện ra.
var (
	Genders       = []Choice{{"", "—"}, {"female", "Nữ"}, {"male", "Nam"}}
	ContractKinds = []Choice{{"", "—"}, {"probation", "Thử việc"}, {"official", "Chính thức"}, {"seasonal", "Thời vụ"}, {"none", "Chưa ký"}}
)

// Choice là một lựa chọn của ô chọn.
type Choice struct{ Value, Text string }

func choiceText(cs []Choice, v string) (string, bool) {
	for _, c := range cs {
		if c.Value == v {
			if v == "" {
				return "", true
			}
			return c.Text, true
		}
	}
	return "", false
}

// Input là các ô của khối Thông tin chung, Công việc (câu chuyện 4.3).
type Input struct {
	Name, Phone                                string
	JobID                                      int64
	Gender                                     string
	BirthDate                                  *time.Time
	Zalo, AddressNow                           string
	ContactName, ContactRelation, ContactPhone string
	JoinedOn                                   *time.Time
	ContractKind                               string
	ContractFrom, ContractTo                   *time.Time
	LicenseClass, LicenseNo                    string
	LicenseUntil                               *time.Time
	Note                                       string
}

// Employee là hồ sơ chung của một nhân viên cùng tài khoản nối với người đó (nếu có).
type Employee struct {
	ID     int64
	Code   string
	Job    string
	Active bool
	LeftOn *time.Time
	Input
	AccountID     *int64
	Username      string
	Role          string
	Overrides     int
	LastLogin     *time.Time
	AccountActive bool
}

// InputOf là biểu mẫu sửa điền sẵn hồ sơ e.
func InputOf(e *Employee) Input { return e.Input }

func dateText(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format("02/01/2006")
}

func sameDate(a, b *time.Time) bool {
	return dateText(a) == dateText(b)
}

// clean bỏ khoảng trắng hai đầu, kiểm từng ô (data-model.md employees.*).
func (in *Input) clean(ctx context.Context, c db.Conn) (FieldErrors, string, error) {
	for _, p := range []*string{&in.Name, &in.Phone, &in.Zalo, &in.AddressNow, &in.ContactName, &in.ContactRelation, &in.ContactPhone,
		&in.LicenseClass, &in.LicenseNo, &in.Note} {
		*p = strings.TrimSpace(*p)
	}
	errs := FieldErrors{}
	if in.Name == "" {
		errs["name"] = "Ghi họ tên"
	}
	for _, l := range []struct {
		key, label, v string
		max           int
	}{{"name", "Họ tên", in.Name, 80}, {"phone", "Điện thoại", in.Phone, 30}, {"zalo", "Zalo", in.Zalo, 30},
		{"address_now", "Chỗ ở", in.AddressNow, 200}, {"contact_name", "Người liên hệ", in.ContactName, 80},
		{"contact_relation", "Quan hệ", in.ContactRelation, 40}, {"contact_phone", "Điện thoại người liên hệ", in.ContactPhone, 30},
		{"license_class", "Hạng bằng lái", in.LicenseClass, 10}, {"license_no", "Số bằng lái", in.LicenseNo, 30}, {"note", "Ghi chú", in.Note, 300}} {
		if _, bad := errs[l.key]; !bad && utf8.RuneCountInString(l.v) > l.max {
			errs[l.key] = l.label + " tối đa " + itoa(l.max) + " ký tự"
		}
	}
	if _, ok := choiceText(Genders, in.Gender); !ok {
		errs["gender"] = "Giới tính không đúng"
	}
	if _, ok := choiceText(ContractKinds, in.ContractKind); !ok {
		errs["contract_kind"] = "Loại hợp đồng không đúng"
	}
	if in.ContractFrom != nil && in.ContractTo != nil && in.ContractTo.Before(*in.ContractFrom) {
		errs["contract_to"] = "Ngày hết hợp đồng phải sau ngày bắt đầu"
	}
	var job string
	if in.JobID == 0 {
		errs["job"] = "Chọn chức vụ"
	} else if err := c.QueryRow(ctx, `SELECT name FROM jobs WHERE id = $1`, in.JobID).Scan(&job); errors.Is(err, pgx.ErrNoRows) {
		errs["job"] = "Chức vụ không có"
	} else if err != nil {
		return nil, "", err
	}
	return errs, job, nil
}

func itoa(n int) string {
	var b [8]byte
	i := len(b)
	for n > 0 || i == len(b) {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Create thêm nhân viên (mã NV máy đặt, đề xuất 21; câu chuyện 4.2).
func Create(ctx context.Context, c db.Conn, actor *auth.User, in Input) (*Employee, error) {
	if err := auth.Require(actor, auth.PermManageStaff, "thêm nhân viên"); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		errs, job, err := in.clean(ctx, tx)
		if err != nil {
			return err
		}
		if len(errs) > 0 {
			return errs
		}
		var code string
		err = tx.QueryRow(ctx, `INSERT INTO employees (name, phone, job_id, gender, birth_date, zalo, address_now, contact_name,
			contact_relation, contact_phone, joined_on, contract_kind, contract_from, contract_to, license_class, license_no,
			license_until, note) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			RETURNING id, code`, in.Name, in.Phone, in.JobID, in.Gender, in.BirthDate, in.Zalo, in.AddressNow, in.ContactName,
			in.ContactRelation, in.ContactPhone, in.JoinedOn, in.ContractKind, in.ContractFrom, in.ContractTo, in.LicenseClass,
			in.LicenseNo, in.LicenseUntil, in.Note).Scan(&id, &code)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Employee, EntityID: id,
			New: audit.Snapshot(code+" · "+in.Name+" ("+job+")", map[string]any{"code": code, "name": in.Name, "job": job, "phone": in.Phone})})
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// FieldLabels là tên hiện của các ô hồ sơ ghi nhật ký (trang Nhật ký).
var FieldLabels = map[string]string{"name": "Họ tên", "phone": "Điện thoại", "job": "Chức vụ", "gender": "Giới tính",
	"birth_date": "Ngày sinh", "zalo": "Zalo", "address_now": "Chỗ ở hiện nay", "contact_name": "Người liên hệ",
	"contact_relation": "Quan hệ người liên hệ", "contact_phone": "Điện thoại người liên hệ", "joined_on": "Ngày vào làm",
	"contract_kind": "Loại hợp đồng", "contract_from": "Hợp đồng từ", "contract_to": "Hợp đồng đến", "license_class": "Hạng bằng lái",
	"license_no": "Số bằng lái", "license_until": "Bằng lái hết hạn", "note": "Ghi chú", "active": "Trạng thái",
	"private": "Giấy tờ, ngân hàng", "id_no": "Số CCCD", "id_issued_on": "Ngày cấp CCCD", "id_issued_by": "Nơi cấp CCCD",
	"address_home": "Địa chỉ thường trú", "tax_no": "Mã số thuế", "insurance_no": "Số sổ BHXH", "bank_name": "Ngân hàng",
	"bank_account": "Số tài khoản", "bank_holder": "Chủ tài khoản"}

// auditFields: các ô hồ sơ chung và chữ ghi nhật ký của mỗi ô.
func auditFields(in *Input, job string) []struct{ key, text string } {
	g, _ := choiceText(Genders, in.Gender)
	k, _ := choiceText(ContractKinds, in.ContractKind)
	return []struct{ key, text string }{
		{"name", in.Name}, {"phone", in.Phone}, {"job", job}, {"gender", g}, {"birth_date", dateText(in.BirthDate)},
		{"zalo", in.Zalo}, {"address_now", in.AddressNow}, {"contact_name", in.ContactName}, {"contact_relation", in.ContactRelation},
		{"contact_phone", in.ContactPhone}, {"joined_on", dateText(in.JoinedOn)}, {"contract_kind", k},
		{"contract_from", dateText(in.ContractFrom)}, {"contract_to", dateText(in.ContractTo)}, {"license_class", in.LicenseClass},
		{"license_no", in.LicenseNo}, {"license_until", dateText(in.LicenseUntil)}, {"note", in.Note},
	}
}

// Update sửa khối Thông tin chung, Công việc; nhật ký ghi từng ô đổi (cũ → mới; câu chuyện 4.8).
func Update(ctx context.Context, c db.Conn, actor *auth.User, id int64, in Input) error {
	if err := auth.Require(actor, auth.PermManageStaff, "sửa hồ sơ nhân viên"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		old, err := Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM employees WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		errs, job, err := in.clean(ctx, tx)
		if err != nil {
			return err
		}
		if len(errs) > 0 {
			return errs
		}
		_, err = tx.Exec(ctx, `UPDATE employees SET name = $2, phone = $3, job_id = $4, gender = $5, birth_date = $6, zalo = $7,
			address_now = $8, contact_name = $9, contact_relation = $10, contact_phone = $11, joined_on = $12, contract_kind = $13,
			contract_from = $14, contract_to = $15, license_class = $16, license_no = $17, license_until = $18, note = $19,
			updated_at = now() WHERE id = $1`, id, in.Name, in.Phone, in.JobID, in.Gender, in.BirthDate, in.Zalo, in.AddressNow,
			in.ContactName, in.ContactRelation, in.ContactPhone, in.JoinedOn, in.ContractKind, in.ContractFrom, in.ContractTo,
			in.LicenseClass, in.LicenseNo, in.LicenseUntil, in.Note)
		if err != nil {
			return err
		}
		before, after := auditFields(&old.Input, old.Job), auditFields(&in, job)
		for i := range before {
			if before[i].text == after[i].text {
				continue
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Employee, EntityID: id,
				Field: before[i].key, Old: audit.Text(before[i].text), New: audit.Text(after[i].text)}); err != nil {
				return err
			}
		}
		return nil
	})
}

const employeeSelect = `SELECT e.id, e.code, j.name, e.active, e.left_on, e.name, e.phone, e.job_id, e.gender, e.birth_date,
	e.zalo, e.address_now, e.contact_name, e.contact_relation, e.contact_phone, e.joined_on, e.contract_kind, e.contract_from,
	e.contract_to, e.license_class, e.license_no, e.license_until, e.note,
	u.id, COALESCE(u.username, ''), COALESCE(r.name, ''), (SELECT count(*) FROM user_perms o WHERE o.user_id = u.id),
	u.last_login_at, COALESCE(u.active, false)
	FROM employees e JOIN jobs j ON j.id = e.job_id
	LEFT JOIN users u ON u.employee_id = e.id LEFT JOIN roles r ON r.id = u.role_id`

func scanEmployee(row pgx.Row) (*Employee, error) {
	var e Employee
	err := row.Scan(&e.ID, &e.Code, &e.Job, &e.Active, &e.LeftOn, &e.Name, &e.Phone, &e.JobID, &e.Gender, &e.BirthDate,
		&e.Zalo, &e.AddressNow, &e.ContactName, &e.ContactRelation, &e.ContactPhone, &e.JoinedOn, &e.ContractKind, &e.ContractFrom,
		&e.ContractTo, &e.LicenseClass, &e.LicenseNo, &e.LicenseUntil, &e.Note,
		&e.AccountID, &e.Username, &e.Role, &e.Overrides, &e.LastLogin, &e.AccountActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &e, err
}

// Get đọc hồ sơ chung (không có khối riêng).
func Get(ctx context.Context, c db.Conn, id int64) (*Employee, error) {
	return scanEmployee(c.QueryRow(ctx, employeeSelect+` WHERE e.id = $1`, id))
}

// Expiry là nhãn hết hạn của hợp đồng, bằng lái (đề xuất 23).
type Expiry int

const (
	NotSoon Expiry = iota // không nhắc (còn hơn 30 ngày, hay không có ngày hết hạn)
	Soon                  // còn ≤ 30 ngày, tính cả ngày hết hạn
	Expired               // đã qua ngày hết hạn
)

// ExpiryOf: nhãn của ngày hết hạn until so với hôm nay today.
func ExpiryOf(until *time.Time, today time.Time) Expiry {
	if until == nil {
		return NotSoon
	}
	t := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	u := time.Date(until.Year(), until.Month(), until.Day(), 0, 0, 0, 0, time.UTC)
	days := int(u.Sub(t).Hours() / 24)
	switch {
	case days < 0:
		return Expired
	case days+1 <= 30:
		return Soon
	}
	return NotSoon
}

// Row là một dòng trang Nhân viên (câu chuyện 4.1).
type Row struct {
	ID                int64
	Code, Name, Job   string
	Phone             string
	JoinedOn, LeftOn  *time.Time
	ContractTo        *time.Time
	LicenseUntil      *time.Time
	Contract, License Expiry
	Username, Role    string
	AccountActive     bool
}

// List là nhân viên đang làm (active) hay đã nghỉ, theo mã; today để tính nhãn hết hạn.
func List(ctx context.Context, c db.Conn, active bool, today time.Time) ([]Row, error) {
	rows, err := c.Query(ctx, `SELECT e.id, e.code, e.name, j.name, e.phone, e.joined_on, e.left_on, e.contract_to, e.license_until,
		COALESCE(u.username, ''), COALESCE(r.name, ''), COALESCE(u.active, false)
		FROM employees e JOIN jobs j ON j.id = e.job_id LEFT JOIN users u ON u.employee_id = e.id LEFT JOIN roles r ON r.id = u.role_id
		WHERE e.active = $1 ORDER BY e.code`, active)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) {
		var r Row
		err := row.Scan(&r.ID, &r.Code, &r.Name, &r.Job, &r.Phone, &r.JoinedOn, &r.LeftOn, &r.ContractTo, &r.LicenseUntil,
			&r.Username, &r.Role, &r.AccountActive)
		r.Contract, r.License = ExpiryOf(r.ContractTo, today), ExpiryOf(r.LicenseUntil, today)
		return r, err
	})
}

// Validate kiểm các ô của in mà không lưu (trang web gộp lỗi này với lỗi ô ngày gõ sai).
func Validate(ctx context.Context, c db.Conn, in Input) (FieldErrors, error) {
	errs, _, err := in.clean(ctx, c)
	return errs, err
}
