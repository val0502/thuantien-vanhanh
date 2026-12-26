package sales

import (
	"context"
	"math/big"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/money"
	"thuantien/internal/units"
)

// Tồn kho chạy theo bán hàng (specs/006-nhap-hang câu chuyện 2): dòng hóa đơn trừ kho lúc ghi (insertLines), hủy
// hóa đơn trả lại đúng số đã trừ, hàng trả của phiếu đổi trả nhập lại với giá vốn của dòng gốc. Hóa đơn trước 0.7.0
// không có dòng sổ kho: hủy, đổi trả không cộng kho.

// lineBase là số của dòng quy về đơn vị cơ bản theo quy đổi chép trên dòng.
func lineBase(l Line) *big.Rat { return units.ToBase(l.Qty, string(l.UnitBigSide), l.UnitFactor) }

// lockLines khóa tồn các hàng của lines (theo mã tăng dần) và tính giá vốn từng dòng (nil = chưa có giá vốn).
func lockLines(ctx context.Context, tx pgx.Tx, lines []Line) ([]*int64, error) {
	ids := make([]int64, len(lines))
	for i, l := range lines {
		ids[i] = l.ProductID
	}
	if err := inventory.Lock(ctx, tx, ids); err != nil {
		return nil, err
	}
	costs := make([]*int64, len(lines))
	for i, l := range lines {
		c, err := inventory.CostOf(ctx, tx, l.ProductID, lineBase(l))
		if err != nil {
			return nil, err
		}
		if c != nil {
			v := money.Round(c)
			costs[i] = &v
		}
	}
	return costs, nil
}

// stockOut trừ kho dòng hóa đơn lineID vừa ghi.
func stockOut(ctx context.Context, tx pgx.Tx, actor, lineID int64, l Line) error {
	_, err := inventory.Apply(ctx, tx, actor, []inventory.Move{{ProductID: l.ProductID, Kind: inventory.KindSale,
		Qty: new(big.Rat).Neg(lineBase(l)), SaleLineID: lineID}})
	return err
}

// saleMove là dòng sổ kho xuất của một dòng hóa đơn.
type saleMove struct {
	saleLine, product int64
	qty, cost         *big.Rat
}

// saleMoves đọc các dòng sổ kho xuất của những dòng hóa đơn thỏa cond (vd "l.order_id = $1").
func saleMoves(ctx context.Context, tx pgx.Tx, cond string, arg int64) ([]saleMove, error) {
	rows, err := tx.Query(ctx, `SELECT m.sale_line_id, m.product_id, m.qty, m.unit_cost FROM stock_moves m
		JOIN sale_lines l ON l.id = m.sale_line_id WHERE m.kind = 'sale' AND `+cond+` ORDER BY m.id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []saleMove
	for rows.Next() {
		var m saleMove
		var q, c db.Decimal
		if err := rows.Scan(&m.saleLine, &m.product, &q, &c); err != nil {
			return nil, err
		}
		m.qty = q.Rat
		if c.Valid {
			m.cost = c.Rat
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// restockOrder trả lại kho mọi dòng đã xuất của hóa đơn orderID (hủy hóa đơn, hủy hóa đơn phần).
func restockOrder(ctx context.Context, tx pgx.Tx, actor, orderID int64) error {
	ms, err := saleMoves(ctx, tx, "l.order_id = $1", orderID)
	if err != nil || len(ms) == 0 {
		return err
	}
	moves := make([]inventory.Move, len(ms))
	for i, m := range ms {
		moves[i] = inventory.Move{ProductID: m.product, Kind: inventory.KindSaleCancel, Qty: new(big.Rat).Neg(m.qty),
			UnitCost: m.cost, SaleLineID: m.saleLine}
	}
	_, err = inventory.Apply(ctx, tx, actor, moves)
	return err
}

// restockReturn nhập lại kho hàng trả của phiếu đổi trả returnID: mỗi dòng trả lấy phần tương ứng của dòng sổ xuất
// của dòng gốc, cùng hàng giữ tồn (nguyên liệu nếu là hàng chế biến), cùng giá vốn.
func restockReturn(ctx context.Context, tx pgx.Tx, actor, returnID int64) error {
	rows, err := tx.Query(ctx, `SELECT rl.id, rl.sale_line_id, rl.qty, l.qty FROM return_lines rl
		JOIN sale_lines l ON l.id = rl.sale_line_id WHERE rl.return_id = $1 ORDER BY rl.id`, returnID)
	if err != nil {
		return err
	}
	type back struct {
		id, saleLine int64
		qty, sold    *big.Rat
	}
	var bs []back
	for rows.Next() {
		var b back
		var q, s db.Decimal
		if err := rows.Scan(&b.id, &b.saleLine, &q, &s); err != nil {
			rows.Close()
			return err
		}
		b.qty, b.sold = q.Rat, s.Rat
		bs = append(bs, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var moves []inventory.Move
	for _, b := range bs {
		ms, err := saleMoves(ctx, tx, "l.id = $1", b.saleLine)
		if err != nil {
			return err
		}
		frac := new(big.Rat).Quo(b.qty, b.sold)
		for _, m := range ms {
			moves = append(moves, inventory.Move{ProductID: m.product, Kind: inventory.KindReturn,
				Qty: new(big.Rat).Neg(new(big.Rat).Mul(m.qty, frac)), UnitCost: m.cost, ReturnLineID: b.id})
		}
	}
	if len(moves) == 0 {
		return nil
	}
	_, err = inventory.Apply(ctx, tx, actor, moves)
	return err
}
