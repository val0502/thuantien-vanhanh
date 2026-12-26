// Package inventory: tồn kho, sổ kho, giá vốn bình quân (specs/006-nhap-hang, plan "Gói và chỗ nối").
//
// Mọi lần đổi tồn đi qua Apply: khóa dòng product_stock của các hàng theo mã hàng tăng dần, ghi một dòng
// stock_moves cho mỗi lần đổi, cập nhật tồn và giá vốn. Tồn của hàng luôn bằng tổng sổ kho (FR-407).
package inventory

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/units"
)

// Kind là loại dòng sổ kho (data-model.md stock_moves.kind).
type Kind string

const (
	KindPurchase       Kind = "purchase"
	KindPurchaseCancel Kind = "purchase_cancel"
	KindSale           Kind = "sale"
	KindSaleCancel     Kind = "sale_cancel"
	KindReturn         Kind = "return"
	KindCount          Kind = "count"
)

// Move là một lần đổi tồn. Qty tính bằng đơn vị cơ bản của ProductID: dương nhập, âm xuất. Đúng một trong các mã
// dòng chứng từ khác 0, khớp Kind.
type Move struct {
	ProductID int64
	Kind      Kind
	Qty       *big.Rat
	// UnitCost là giá vốn một đơn vị cơ bản của ProductID: phiếu nhập là vốn lần nhập (bắt buộc); nhập lại hàng
	// (hủy hóa đơn, đổi trả) là vốn đã ghi trên dòng gốc, nil nếu dòng gốc chưa có giá vốn. Dòng bán bỏ qua: lấy
	// giá vốn bình quân lúc xuất.
	UnitCost       *big.Rat
	PurchaseLineID int64
	SaleLineID     int64
	ReturnLineID   int64
	CountLineID    int64
	// ResetAvg (chỉ dòng hủy nhập): đặt giá vốn bình quân về AvgTo (nil = chưa có giá vốn) sau khi trừ tồn; nơi gọi
	// quyết định khi nào trả giá vốn về (đề xuất 17: chưa nhập thêm sau lần nhập bị hủy).
	ResetAvg bool
	AvgTo    *big.Rat
}

// Result là dòng sổ đã ghi. ProductID là hàng giữ tồn (nguyên liệu nếu Move là hàng chế biến); Qty, UnitCost
// tính theo hàng đó. UnitCost nil = chưa có giá vốn.
type Result struct {
	MoveID    int64
	ProductID int64
	Qty       *big.Rat
	QtyAfter  *big.Rat
	UnitCost  *big.Rat
	Avg       *big.Rat
}

// Level là tồn hiện tại của một hàng. Avg nil = chưa có giá vốn; CountedOn nil = chưa kiểm.
type Level struct {
	Qty       *big.Rat
	Avg       *big.Rat
	CountedOn *time.Time
}

// qtyScale: số quy về đơn vị cơ bản lưu 20 chữ số lẻ (1 m của hàng 1 cây = 6 m), không làm tròn về 3 chữ số
// từng lần (spec, trường hợp biên); costScale: giá vốn đơn vị NUMERIC(18,4).
const (
	qtyScale  = 20
	costScale = 4
)

// ErrProcessed: hàng chế biến không nhập, không kiểm (FR-405: tồn nằm ở nguyên liệu).
var ErrProcessed = errors.New("hàng chế biến không có tồn riêng: nhập, kiểm theo nguyên liệu")

type stockRow struct {
	qty *big.Rat
	avg *big.Rat
}

// Apply ghi các lần đổi tồn trong giao dịch tx, trả kết quả theo thứ tự moves.
func Apply(ctx context.Context, tx pgx.Tx, actor int64, moves []Move) ([]Result, error) {
	type plan struct {
		m       Move
		product int64
		qty     *big.Rat
		cost    *big.Rat
	}
	plans := make([]plan, len(moves))
	for i, m := range moves {
		if err := check(m); err != nil {
			return nil, err
		}
		material, coef, err := recipe(ctx, tx, m.ProductID)
		if err != nil {
			return nil, err
		}
		p := plan{m: m, product: m.ProductID, qty: m.Qty, cost: m.UnitCost}
		if material != 0 {
			if m.Kind == KindPurchase || m.Kind == KindPurchaseCancel || m.Kind == KindCount {
				return nil, ErrProcessed
			}
			p.product = material
			p.qty = new(big.Rat).Mul(m.Qty, coef)
			if m.UnitCost != nil {
				p.cost = new(big.Rat).Quo(m.UnitCost, coef)
			}
		}
		p.qty = round(p.qty, qtyScale)
		if p.cost != nil {
			p.cost = round(p.cost, costScale)
		}
		if p.qty.Sign() == 0 {
			return nil, fmt.Errorf("số đổi tồn hàng %d quá nhỏ", m.ProductID)
		}
		plans[i] = p
	}

	ids := make([]int64, 0, len(plans))
	for _, p := range plans {
		ids = append(ids, p.product)
	}
	state, err := lock(ctx, tx, ids)
	if err != nil {
		return nil, err
	}

	out := make([]Result, len(plans))
	for i, p := range plans {
		s := state[p.product]
		var unitCost, avgBefore, qtyBefore *big.Rat
		switch p.m.Kind {
		case KindPurchase:
			unitCost = p.cost
			avgBefore, qtyBefore = s.avg, s.qty
			s.avg = NewAvg(s.qty, s.avg, p.qty, p.cost)
		case KindSale, KindCount:
			unitCost = s.avg
		default:
			unitCost = p.cost
		}
		after := snap(new(big.Rat).Add(s.qty, p.qty))
		p.qty = new(big.Rat).Sub(after, s.qty) // dòng sổ theo tồn đã làm tròn: sổ vẫn khớp tồn
		s.qty = after
		if p.m.ResetAvg {
			s.avg = nil
			if p.m.AvgTo != nil {
				s.avg = round(p.m.AvgTo, costScale)
			}
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO stock_moves (product_id, kind, qty, qty_after, unit_cost, avg_before, qty_before,
			purchase_line_id, sale_line_id, return_line_id, count_line_id, actor_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			p.product, string(p.m.Kind), db.Dec(p.qty), db.Dec(s.qty), db.Dec(unitCost), db.Dec(avgBefore), db.Dec(qtyBefore),
			nullID(p.m.PurchaseLineID), nullID(p.m.SaleLineID), nullID(p.m.ReturnLineID), nullID(p.m.CountLineID), actor).Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("ghi sổ kho hàng %d: %w", p.product, err)
		}
		out[i] = Result{MoveID: id, ProductID: p.product, Qty: p.qty, QtyAfter: s.qty, UnitCost: unitCost, Avg: s.avg}
	}

	for _, id := range sortedUnique(ids) {
		s := state[id]
		if _, err := tx.Exec(ctx, `UPDATE product_stock SET qty = $2, avg_cost = $3 WHERE product_id = $1`,
			id, db.Dec(s.qty), db.Dec(s.avg)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// snapEps: tồn cách số 3 chữ số lẻ gần nhất dưới mức này là phần dư do cắt 20 chữ số lẻ (6 lần 1/6 cây), đưa về
// đúng số đó (đặc tả 006 trường hợp biên: 6 lần 1 m = đúng 1 cây).
var snapEps = big.NewRat(1, 1_000_000_000_000)

func snap(r *big.Rat) *big.Rat {
	g := round(r, 3)
	if d := new(big.Rat).Sub(r, g); d.Abs(d).Cmp(snapEps) < 0 {
		return g
	}
	return r
}

func check(m Move) error {
	if m.ResetAvg && m.Kind != KindPurchaseCancel {
		return fmt.Errorf("chỉ dòng hủy nhập mới đặt lại giá vốn")
	}
	if m.Qty == nil || m.Qty.Sign() == 0 {
		return fmt.Errorf("số đổi tồn hàng %d phải khác 0", m.ProductID)
	}
	switch m.Kind {
	case KindPurchase:
		if m.Qty.Sign() < 0 || m.UnitCost == nil || m.UnitCost.Sign() < 0 {
			return fmt.Errorf("dòng nhập hàng %d phải có số dương và giá vốn", m.ProductID)
		}
	case KindSale, KindPurchaseCancel:
		if m.Qty.Sign() > 0 {
			return fmt.Errorf("dòng %s hàng %d phải là số âm", m.Kind, m.ProductID)
		}
	case KindSaleCancel, KindReturn:
		if m.Qty.Sign() < 0 {
			return fmt.Errorf("dòng %s hàng %d phải là số dương", m.Kind, m.ProductID)
		}
	case KindCount:
	default:
		return fmt.Errorf("loại sổ kho lạ %q", m.Kind)
	}
	return nil
}

// NewAvg (tồn qty, vốn avg, nhập q giá c): bình quân gia quyền khi nhập; trang phiếu nhập dùng để hiện "vốn mới". Tồn ≤ 0 hoặc chưa có giá vốn thì lấy vốn lần nhập (research R3).
func NewAvg(qty, avg, q, c *big.Rat) *big.Rat {
	if avg == nil || qty.Sign() <= 0 {
		return new(big.Rat).Set(c)
	}
	num := new(big.Rat).Mul(qty, avg)
	num.Add(num, new(big.Rat).Mul(q, c))
	return round(num.Quo(num, new(big.Rat).Add(qty, q)), costScale)
}

// lock tạo (nếu chưa có) rồi khóa dòng tồn các hàng, theo mã hàng tăng dần (plan "Thứ tự khóa").
func lock(ctx context.Context, tx pgx.Tx, ids []int64) (map[int64]*stockRow, error) {
	ids = sortedUnique(ids)
	if _, err := tx.Exec(ctx, `INSERT INTO product_stock (product_id) SELECT unnest($1::bigint[]) ORDER BY 1
		ON CONFLICT DO NOTHING`, ids); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT product_id, qty, avg_cost FROM product_stock WHERE product_id = ANY($1)
		ORDER BY product_id FOR UPDATE`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]*stockRow, len(ids))
	for rows.Next() {
		var id int64
		var q, a db.Decimal
		if err := rows.Scan(&id, &q, &a); err != nil {
			return nil, err
		}
		out[id] = &stockRow{qty: q.Rat, avg: ratOrNil(a)}
	}
	return out, rows.Err()
}

// recipe trả nguyên liệu và hệ số nếu productID là hàng chế biến (product_recipes.material_qty là hệ số).
func recipe(ctx context.Context, q db.Conn, productID int64) (int64, *big.Rat, error) {
	var material int64
	var coef db.Decimal
	err := q.QueryRow(ctx, `SELECT material_id, material_qty FROM product_recipes WHERE product_id = $1`, productID).Scan(&material, &coef)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	return material, coef.Rat, nil
}

// CostOf là giá vốn của qty đơn vị cơ bản hàng productID theo giá vốn bình quân hiện tại (hàng chế biến:
// nguyên liệu × hệ số). nil = chưa có giá vốn. Gọi sau khi đã khóa tồn (Lock) để số không đổi tới lúc ghi.
func CostOf(ctx context.Context, q db.Conn, productID int64, qty *big.Rat) (*big.Rat, error) {
	material, coef, err := recipe(ctx, q, productID)
	if err != nil {
		return nil, err
	}
	if material != 0 {
		productID = material
		qty = new(big.Rat).Mul(qty, coef)
	}
	var avg db.Decimal
	err = q.QueryRow(ctx, `SELECT avg_cost FROM product_stock WHERE product_id = $1`, productID).Scan(&avg)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !avg.Valid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(round(qty, qtyScale), avg.Rat), nil
}

// Lock khóa trước dòng tồn của các hàng (nguyên liệu nếu là hàng chế biến) theo mã tăng dần, để giá vốn đọc bằng
// CostOf không đổi tới lúc Apply trong cùng giao dịch.
func Lock(ctx context.Context, tx pgx.Tx, productIDs []int64) error {
	ids := make([]int64, 0, len(productIDs))
	for _, id := range productIDs {
		material, _, err := recipe(ctx, tx, id)
		if err != nil {
			return err
		}
		if material != 0 {
			id = material
		}
		ids = append(ids, id)
	}
	_, err := lock(ctx, tx, ids)
	return err
}

// Stock trả tồn các hàng; hàng chưa có dòng tồn là tồn 0, chưa có giá vốn.
func Stock(ctx context.Context, q db.Conn, ids []int64) (map[int64]Level, error) {
	out := make(map[int64]Level, len(ids))
	for _, id := range ids {
		out[id] = Level{Qty: new(big.Rat)}
	}
	rows, err := q.Query(ctx, `SELECT product_id, qty, avg_cost, counted_on FROM product_stock WHERE product_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var qty, avg db.Decimal
		var on *time.Time
		if err := rows.Scan(&id, &qty, &avg, &on); err != nil {
			return nil, err
		}
		out[id] = Level{Qty: qty.Rat, Avg: ratOrNil(avg), CountedOn: on}
	}
	return out, rows.Err()
}

// Entry là một dòng lịch sử tồn của hàng.
type Entry struct {
	ID       int64
	At       time.Time
	Kind     Kind
	Qty      *big.Rat
	QtyAfter *big.Rat
	UnitCost *big.Rat
	DocCode  string
	ActorID  int64
}

// History trả tối đa limit dòng sổ kho của hàng, mới trước, kèm mã chứng từ (PN, BH, TR, KK).
func History(ctx context.Context, q db.Conn, productID int64, limit int) ([]Entry, error) {
	rows, err := q.Query(ctx, `SELECT m.id, m.at, m.kind, m.qty, m.qty_after, m.unit_cost,
			COALESCE(pu.code, so.code, sr.code, sc.code, ''), m.actor_id
		FROM stock_moves m
		LEFT JOIN purchase_lines pl ON pl.id = m.purchase_line_id LEFT JOIN purchases pu ON pu.id = pl.purchase_id
		LEFT JOIN sale_lines sl ON sl.id = m.sale_line_id LEFT JOIN sale_orders so ON so.id = sl.order_id
		LEFT JOIN return_lines rl ON rl.id = m.return_line_id LEFT JOIN sale_returns sr ON sr.id = rl.return_id
		LEFT JOIN stock_count_lines cl ON cl.id = m.count_line_id LEFT JOIN stock_counts sc ON sc.id = cl.count_id
		WHERE m.product_id = $1 ORDER BY m.id DESC LIMIT $2`, productID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var kind string
		var qty, after, cost db.Decimal
		if err := rows.Scan(&e.ID, &e.At, &kind, &qty, &after, &cost, &e.DocCode, &e.ActorID); err != nil {
			return nil, err
		}
		e.Kind, e.Qty, e.QtyAfter, e.UnitCost = Kind(kind), qty.Rat, after.Rat, ratOrNil(cost)
		out = append(out, e)
	}
	return out, rows.Err()
}

// FormatQty viết tồn để hiện: làm tròn 3 chữ số lẻ, bỏ số 0 thừa, dấu chấm thập phân ("9", "-2.5").
func FormatQty(r *big.Rat) string {
	s, _ := units.FormatDecimal(round(r, 3))
	if strings.TrimLeft(s, "-0.") == "" {
		return "0"
	}
	return s
}

// round làm tròn r tới n chữ số lẻ, nửa ra xa số 0.
func round(r *big.Rat, n int) *big.Rat {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
	x := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	num := new(big.Int).Abs(x.Num())
	q, m := new(big.Int).QuoRem(num, x.Denom(), new(big.Int))
	if m.Mul(m, big.NewInt(2)).Cmp(x.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if x.Sign() < 0 {
		q.Neg(q)
	}
	return new(big.Rat).SetFrac(q, scale)
}

func ratOrNil(d db.Decimal) *big.Rat {
	if !d.Valid {
		return nil
	}
	return d.Rat
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func sortedUnique(ids []int64) []int64 {
	out := append([]int64(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	n := 0
	for i, id := range out {
		if i == 0 || id != out[n-1] {
			out[n] = id
			n++
		}
	}
	return out[:n]
}
