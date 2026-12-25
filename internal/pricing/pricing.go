// Package pricing: giá lẻ, giá sàn theo từng đơn vị của hàng và dấu "cho bán dưới giá sàn"
// (specs/002-ban-hang-tai-quay câu chuyện 1; FR-001–FR-005; data-model.md price_lists, price_list_items,
// products.allow_below_floor). Đợt này chỉ có bảng giá "Giá lẻ" (retail).
package pricing

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// RetailCode là mã bảng giá lẻ (data-model.md price_lists.code).
const RetailCode = "retail"

// UnitPrice là giá của một đơn vị bán. UnitID là product_units.id, 0 = đơn vị cơ bản. Price nil = chưa
// có giá; Floor nil = không giới hạn.
type UnitPrice struct {
	UnitID   int64
	UnitName string
	Price    *int64
	Floor    *int64
}

// Prices là giá mọi đơn vị của một hàng (đơn vị cơ bản trước, rồi theo thứ tự đơn vị quy đổi).
type Prices struct {
	ProductID       int64
	AllowBelowFloor bool
	Units           []UnitPrice
}

// UnitPriceInput đặt lại giá và giá sàn của một đơn vị (nil = xóa). Đơn vị không gửi thì giữ nguyên.
type UnitPriceInput struct {
	UnitID int64
	Price  *int64
	Floor  *int64
}

// Op là ai sửa giá và (nếu có) thuộc lần nhập file nào.
type Op struct {
	User    *auth.User
	BatchID *int64
}

// RetailListID trả id bảng giá lẻ.
func RetailListID(ctx context.Context, c db.Conn) (int64, error) {
	var id int64
	if err := c.QueryRow(ctx, `SELECT id FROM price_lists WHERE code = $1`, RetailCode).Scan(&id); err != nil {
		return 0, fmt.Errorf("bảng giá lẻ: %w", err)
	}
	return id, nil
}

// InputError: giá người nhập sai (âm, giá sàn > giá lẻ, đơn vị không thuộc hàng). Màn hình báo lại cho
// người nhập; lỗi khác là lỗi máy chủ.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, args ...any) error {
	return &InputError{Msg: fmt.Sprintf(format, args...)}
}

// ErrNoProduct: hàng không có hoặc đã xóa.
var ErrNoProduct = errors.New("không còn hàng này")

// Get đọc giá lẻ mọi đơn vị của hàng productID (chưa xóa).
func Get(ctx context.Context, c db.Conn, productID int64) (*Prices, error) {
	out := &Prices{ProductID: productID}
	var base string
	err := c.QueryRow(ctx, `SELECT p.allow_below_floor, u.name FROM products p JOIN units u ON u.id = p.base_unit_id
		WHERE p.id = $1 AND p.deleted_at IS NULL`, productID).Scan(&out.AllowBelowFloor, &base)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoProduct
	}
	if err != nil {
		return nil, err
	}
	out.Units = append(out.Units, UnitPrice{UnitID: 0, UnitName: base})
	rows, err := c.Query(ctx, `SELECT pu.id, u.name FROM product_units pu JOIN units u ON u.id = pu.unit_id
		WHERE pu.product_id = $1 ORDER BY pu.position, pu.id`, productID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var up UnitPrice
		if err := rows.Scan(&up.UnitID, &up.UnitName); err != nil {
			rows.Close()
			return nil, err
		}
		out.Units = append(out.Units, up)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	prices, err := c.Query(ctx, `SELECT COALESCE(i.product_unit_id, 0), i.price, i.floor_price FROM price_list_items i
		JOIN price_lists l ON l.id = i.price_list_id WHERE l.code = $1 AND i.product_id = $2`, RetailCode, productID)
	if err != nil {
		return nil, err
	}
	defer prices.Close()
	for prices.Next() {
		var unit int64
		var price, floor *int64
		if err := prices.Scan(&unit, &price, &floor); err != nil {
			return nil, err
		}
		for i := range out.Units {
			if out.Units[i].UnitID == unit {
				out.Units[i].Price, out.Units[i].Floor = price, floor
			}
		}
	}
	return out, prices.Err()
}

// Set đặt giá các đơn vị trong in và (nếu allowBelowFloor khác nil) dấu cho bán dưới giá sàn, trong một
// giao dịch. Cần quyền sửa giá (FR-004). Mỗi giá trị đổi ghi một dòng nhật ký; giá như cũ không ghi.
func Set(ctx context.Context, c db.Conn, op Op, productID int64, in []UnitPriceInput, allowBelowFloor *bool) error {
	if err := auth.Require(op.User, auth.PermEditPrice, "sửa giá"); err != nil {
		return err
	}
	return Apply(ctx, c, op.User.ID, op.BatchID, productID, in, allowBelowFloor)
}

// Apply như Set nhưng không kiểm quyền: nơi gọi đã kiểm (nhập file kiểm edit_price cho cả lần nhập).
// actorID, batchID ghi vào nhật ký.
func Apply(ctx context.Context, c db.Conn, actorID int64, batchID *int64, productID int64, in []UnitPriceInput, allowBelowFloor *bool) error {
	op := actor{id: actorID, batch: batchID}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, productID); err != nil {
			return err
		}
		cur, err := Get(ctx, tx, productID)
		if err != nil {
			return err
		}
		byID := map[int64]UnitPrice{}
		for _, u := range cur.Units {
			byID[u.UnitID] = u
		}
		seen := map[int64]bool{}
		for _, x := range in {
			u, ok := byID[x.UnitID]
			if !ok {
				return inputErr("đơn vị %d không thuộc hàng này", x.UnitID)
			}
			if seen[x.UnitID] {
				return inputErr("đơn vị %s gửi hai lần", u.UnitName)
			}
			seen[x.UnitID] = true
			if err := validate(u.UnitName, x.Price, x.Floor); err != nil {
				return err
			}
		}
		listID, err := RetailListID(ctx, tx)
		if err != nil {
			return err
		}
		for _, x := range in {
			u := byID[x.UnitID]
			var unitArg *int64
			if x.UnitID != 0 {
				unitArg = &x.UnitID
			}
			if eq(u.Price, x.Price) && eq(u.Floor, x.Floor) {
				continue
			}
			if x.Price == nil && x.Floor == nil {
				_, err = tx.Exec(ctx, `DELETE FROM price_list_items WHERE price_list_id = $1 AND product_id = $2
					AND COALESCE(product_unit_id, 0) = $3`, listID, productID, x.UnitID)
			} else {
				_, err = tx.Exec(ctx, `INSERT INTO price_list_items (price_list_id, product_id, product_unit_id, price, floor_price)
					VALUES ($1, $2, $3, $4, $5)
					ON CONFLICT (price_list_id, product_id, COALESCE(product_unit_id, 0))
					DO UPDATE SET price = EXCLUDED.price, floor_price = EXCLUDED.floor_price`,
					listID, productID, unitArg, x.Price, x.Floor)
			}
			if err != nil {
				return err
			}
			if err := record(ctx, tx, op, productID, "price:"+u.UnitName, u.Price, x.Price); err != nil {
				return err
			}
			if err := record(ctx, tx, op, productID, "floor_price:"+u.UnitName, u.Floor, x.Floor); err != nil {
				return err
			}
		}
		if allowBelowFloor != nil && *allowBelowFloor != cur.AllowBelowFloor {
			if _, err := tx.Exec(ctx, `UPDATE products SET allow_below_floor = $2, updated_at = now(), updated_by = $3 WHERE id = $1`,
				productID, *allowBelowFloor, op.id); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: op.id, Action: audit.Update, EntityType: audit.Product,
				EntityID: productID, Field: "allow_below_floor", ImportBatchID: op.batch,
				Old: &audit.Value{Value: cur.AllowBelowFloor, Text: yesNo(cur.AllowBelowFloor)},
				New: &audit.Value{Value: *allowBelowFloor, Text: yesNo(*allowBelowFloor)}}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Validate kiểm giá, giá sàn của một đơn vị (dùng chung với nhập file): không âm, giá sàn ≤ giá lẻ.
func Validate(unitName string, price, floor *int64) error { return validate(unitName, price, floor) }

func validate(unitName string, price, floor *int64) error {
	if price != nil && *price < 0 {
		return inputErr("Giá lẻ (%s) không được âm", unitName)
	}
	if floor != nil && *floor < 0 {
		return inputErr("Giá sàn (%s) không được âm", unitName)
	}
	if price != nil && floor != nil && *floor > *price {
		return inputErr("Giá sàn %s lớn hơn giá lẻ %s (%s)", money.Format(*floor), money.Format(*price), unitName)
	}
	return nil
}

// record ghi nhật ký một giá đổi (data-model.md "Nhật ký": product_unit_price, field price:<đơn vị>).
func record(ctx context.Context, tx pgx.Tx, op actor, productID int64, field string, old, new *int64) error {
	if eq(old, new) {
		return nil
	}
	return audit.Record(ctx, tx, audit.Entry{ActorID: op.id, Action: audit.Update, EntityType: audit.ProductUnitPrice,
		EntityID: productID, Field: field, Old: priceValue(old), New: priceValue(new), ImportBatchID: op.batch})
}

// actor là người ghi và lần nhập (nếu có) cho nhật ký.
type actor struct {
	id    int64
	batch *int64
}

func priceValue(v *int64) *audit.Value {
	if v == nil {
		return &audit.Value{Text: ""}
	}
	return &audit.Value{Value: *v, Text: money.Format(*v)}
}

func eq(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func yesNo(b bool) string {
	if b {
		return "Có"
	}
	return "Không"
}
