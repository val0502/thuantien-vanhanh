package db

import (
	"database/sql/driver"
	"fmt"
	"math/big"

	"thuantien/internal/units"
)

// Decimal là một cột NUMERIC có thể NULL, giữ chính xác bằng big.Rat (constitution V).
type Decimal struct {
	Rat   *big.Rat
	Valid bool
}

// Dec tạo Decimal có giá trị; r nil thì là NULL.
func Dec(r *big.Rat) Decimal {
	if r == nil {
		return Decimal{}
	}
	return Decimal{Rat: r, Valid: true}
}

// Scan đọc NUMERIC từ PostgreSQL (pgx trả dạng chữ).
func (d *Decimal) Scan(src any) error {
	if src == nil {
		*d = Decimal{}
		return nil
	}
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("không đọc được NUMERIC từ %T", src)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return fmt.Errorf("NUMERIC %q không hợp lệ", s)
	}
	*d = Decimal{Rat: r, Valid: true}
	return nil
}

// Value ghi NUMERIC. Số không viết hết được dạng thập phân (vd 1/6) bị từ chối, không làm tròn ngầm.
func (d Decimal) Value() (driver.Value, error) {
	if !d.Valid || d.Rat == nil {
		return nil, nil
	}
	s, exact := units.FormatDecimal(d.Rat)
	if !exact {
		return nil, fmt.Errorf("số %s không lưu chính xác được dạng thập phân", d.Rat.RatString())
	}
	return s, nil
}
