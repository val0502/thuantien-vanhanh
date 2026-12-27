package staff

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

// PrivateInfo là khối Giấy tờ, ngân hàng (câu chuyện 4.3; data-model.md employee_private.*).
type PrivateInfo struct {
	IDNo        string
	IDIssuedOn  *time.Time
	IDIssuedBy  string
	AddressHome string
	TaxNo       string
	InsuranceNo string
	BankName    string
	BankAccount string
	BankHolder  string
}

// Private đọc khối hồ sơ riêng của nhân viên id: cần Xem hồ sơ riêng; mỗi lần đọc ghi nhật ký "xem" (đề xuất 24).
func Private(ctx context.Context, c db.Conn, actor *auth.User, id int64) (*PrivateInfo, error) {
	if err := auth.Require(actor, auth.PermViewStaffPrivate, "xem hồ sơ riêng"); err != nil {
		return nil, err
	}
	var p *PrivateInfo
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var err error
		if p, err = readPrivate(ctx, tx, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.View, EntityType: audit.Employee, EntityID: id, Field: "private"})
	})
	return p, err
}

func readPrivate(ctx context.Context, c db.Conn, id int64) (*PrivateInfo, error) {
	var n int
	if err := c.QueryRow(ctx, `SELECT count(*) FROM employees WHERE id = $1`, id).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	var p PrivateInfo
	err := c.QueryRow(ctx, `SELECT id_no, id_issued_on, id_issued_by, address_home, tax_no, insurance_no, bank_name, bank_account,
		bank_holder FROM employee_private WHERE employee_id = $1`, id).Scan(&p.IDNo, &p.IDIssuedOn, &p.IDIssuedBy, &p.AddressHome,
		&p.TaxNo, &p.InsuranceNo, &p.BankName, &p.BankAccount, &p.BankHolder)
	if errors.Is(err, pgx.ErrNoRows) {
		return &p, nil
	}
	return &p, err
}

func (p *PrivateInfo) fields() []struct {
	key, label, v string
	max           int
} {
	return []struct {
		key, label, v string
		max           int
	}{{"id_no", "Số CCCD", p.IDNo, 20}, {"id_issued_on", "", dateText(p.IDIssuedOn), 0}, {"id_issued_by", "Nơi cấp", p.IDIssuedBy, 120},
		{"address_home", "Địa chỉ thường trú", p.AddressHome, 200}, {"tax_no", "Mã số thuế", p.TaxNo, 20},
		{"insurance_no", "Số sổ BHXH", p.InsuranceNo, 20}, {"bank_name", "Ngân hàng", p.BankName, 80},
		{"bank_account", "Số tài khoản", p.BankAccount, 30}, {"bank_holder", "Chủ tài khoản", p.BankHolder, 80}}
}

// SetPrivate lưu khối hồ sơ riêng: cần Xem hồ sơ riêng; nhật ký ghi tên ô "đã đổi", không ghi số (đề xuất 24).
func SetPrivate(ctx context.Context, c db.Conn, actor *auth.User, id int64, p PrivateInfo) error {
	if err := auth.Require(actor, auth.PermViewStaffPrivate, "sửa hồ sơ riêng"); err != nil {
		return err
	}
	for _, s := range []*string{&p.IDNo, &p.IDIssuedBy, &p.AddressHome, &p.TaxNo, &p.InsuranceNo, &p.BankName, &p.BankAccount, &p.BankHolder} {
		*s = strings.TrimSpace(*s)
	}
	errs := FieldErrors{}
	for _, f := range p.fields() {
		if f.max > 0 && utf8.RuneCountInString(f.v) > f.max {
			errs[f.key] = f.label + " tối đa " + itoa(f.max) + " ký tự"
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		old, err := readPrivate(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO employee_private (employee_id, id_no, id_issued_on, id_issued_by, address_home, tax_no,
			insurance_no, bank_name, bank_account, bank_holder, updated_at, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), $11)
			ON CONFLICT (employee_id) DO UPDATE SET id_no = EXCLUDED.id_no, id_issued_on = EXCLUDED.id_issued_on,
			id_issued_by = EXCLUDED.id_issued_by, address_home = EXCLUDED.address_home, tax_no = EXCLUDED.tax_no,
			insurance_no = EXCLUDED.insurance_no, bank_name = EXCLUDED.bank_name, bank_account = EXCLUDED.bank_account,
			bank_holder = EXCLUDED.bank_holder, updated_at = now(), updated_by = EXCLUDED.updated_by`,
			id, p.IDNo, p.IDIssuedOn, p.IDIssuedBy, p.AddressHome, p.TaxNo, p.InsuranceNo, p.BankName, p.BankAccount, p.BankHolder, actor.ID)
		if err != nil {
			return err
		}
		before, after := old.fields(), p.fields()
		for i := range before {
			if before[i].v == after[i].v {
				continue
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Employee, EntityID: id,
				Field: before[i].key, New: audit.Text("đã đổi")}); err != nil {
				return err
			}
		}
		return nil
	})
}
