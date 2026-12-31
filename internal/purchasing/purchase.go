package purchasing

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Cách tính tiền xe (quyết định 3) và cách trả.
const (
	FreightKg      = "kg"    // giá một kg × tổng kg
	FreightTotal   = "total" // tổng tiền cả phiếu
	MethodCash     = "cash"
	MethodTransfer = "transfer"
)

// maxAmount chặn số tiền gõ nhầm quá lớn (10.000 tỷ đồng).
const maxAmount = int64(10_000_000_000_000)

// LineInput là một dòng gõ trên phiếu nhập. Kg nil = theo barem (số lượng quy về đơn vị cơ bản × trọng lượng trong
// danh mục); UnitID 0 = đơn vị cơ bản.
type LineInput struct {
	ProductID int64
	UnitID    int64
	Qty       *big.Rat
	Kg        *big.Rat
	Amount    int64
}

// Input là phiếu nhập đang lập.
type Input struct {
	SupplierID      int64
	ReceivedOn      time.Time
	SupplierInvoice string
	Note            string
	FreightMode     string
	FreightPerKg    int64 // Theo kg
	FreightTotal    int64 // Tổng tiền
	Lines           []LineInput
	PayNow          int64 // Trả ngay: phiếu chi trừ vào phiếu này
	PayMethod       string
	FreightPaid     bool // Đã trả tiền xe: phiếu chi tiền xe
	FreightPayee    string
	FreightMethod   string
	// PayAccountID, FreightAccountID: tài khoản chi khi chuyển khoản (specs/009-so-quy FR-903); nil = mặc định.
	PayAccountID     *int64
	FreightAccountID *int64
}

// Line là một dòng phiếu nhập đã tính: số quy đổi, kg, tiền xe, giá vốn một đơn vị cơ bản. Problem là lỗi của dòng
// (không lưu được); Hint là chữ nhỏ dưới ô kg.
type Line struct {
	ID           int64
	Position     int
	ProductID    int64
	UnitID       int64
	ProductCode  string
	ProductName  string
	UnitName     string
	BaseUnit     string
	UnitBigSide  units.BigSide
	UnitFactor   *big.Rat
	Qty          *big.Rat
	BaseQty      *big.Rat
	BaremKg      *big.Rat // nil: hàng chưa có trọng lượng
	Kg           *big.Rat // nil: không có kg
	KgEdited     bool
	DeviationPct *big.Rat // (kg − barem) ÷ barem × 100 khi kg gõ khác barem
	Amount       int64
	FreightShare int64
	UnitCost     *big.Rat
	Problem      string
	Hint         string
}

// Purchase là một phiếu nhập (đang lập hoặc đã lưu).
type Purchase struct {
	ID              int64
	Code            string
	SupplierID      int64
	SupplierCode    string
	SupplierName    string
	ReceivedOn      time.Time
	SupplierInvoice string
	Note            string
	FreightMode     string
	FreightPerKg    int64
	FreightTotal    int64
	GoodsTotal      int64
	TotalKg         *big.Rat
	Status          string
	CancelReason    string
	CancelledAt     *time.Time
	CancelledByName string
	Paid            int64
	Debt            int64
	FreightPaid     int64
	CreatedAt       time.Time
	CreatedByName   string
	Opening         bool // nợ đầu kỳ (đặc tả 011 T7): không dòng hàng, tiền hàng = số nợ
	Lines           []Line
}

var hundred = big.NewRat(100, 1)

// Preview tính phiếu đang lập (htmx tính lại từng dòng ở máy chủ): quy đổi, kg, tiền xe, giá vốn; dòng sai ghi Problem.
// Không ghi gì.
func Preview(ctx context.Context, c db.Conn, in Input) (*Purchase, error) {
	ids := make([]int64, len(in.Lines))
	for i, l := range in.Lines {
		ids[i] = l.ProductID
	}
	ps, err := catalog.ListProductsByID(ctx, c, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*catalog.Product, len(ps))
	for _, p := range ps {
		byID[p.ID] = p
	}
	pu := &Purchase{SupplierID: in.SupplierID, ReceivedOn: in.ReceivedOn, SupplierInvoice: strings.TrimSpace(in.SupplierInvoice),
		Note: strings.TrimSpace(in.Note), FreightMode: in.FreightMode, FreightPerKg: in.FreightPerKg, TotalKg: new(big.Rat)}
	for i, li := range in.Lines {
		l := buildLine(i, li, byID[li.ProductID])
		if l.Problem == "" {
			pu.GoodsTotal += l.Amount
			if l.Kg != nil {
				pu.TotalKg.Add(pu.TotalKg, l.Kg)
			}
		}
		pu.Lines = append(pu.Lines, l)
	}
	switch in.FreightMode {
	case FreightKg:
		pu.FreightTotal = money.Round(new(big.Rat).Mul(big.NewRat(in.FreightPerKg, 1), pu.TotalKg))
	case FreightTotal:
		pu.FreightTotal, pu.FreightPerKg = in.FreightTotal, 0
	}
	if !shareFreight(pu) {
		return pu, nil // tiền xe chưa chia được: chưa có giá vốn dòng nào
	}
	for i := range pu.Lines {
		l := &pu.Lines[i]
		if l.Problem == "" && l.BaseQty.Sign() > 0 {
			l.UnitCost = roundCost(new(big.Rat).Quo(big.NewRat(l.Amount+l.FreightShare, 1), l.BaseQty))
		}
	}
	return pu, nil
}

func buildLine(i int, li LineInput, p *catalog.Product) Line {
	l := Line{Position: i + 1, ProductID: li.ProductID, UnitID: li.UnitID, Amount: li.Amount}
	bad := func(format string, args ...any) Line { l.Problem = fmt.Sprintf(format, args...); return l }
	if p == nil {
		return bad("không còn hàng này")
	}
	l.ProductCode, l.ProductName, l.UnitName, l.BaseUnit = p.Code, p.Name, p.BaseUnit, p.BaseUnit
	if len(p.Recipes) > 0 {
		return bad("%s là hàng chế biến: nhập nguyên liệu", p.Code)
	}
	if li.UnitID != 0 {
		found := false
		for _, u := range p.Units {
			if u.ID == li.UnitID {
				l.UnitName, l.UnitBigSide, l.UnitFactor, found = u.Unit, u.BigSide, new(big.Rat).Set(u.Factor), true
			}
		}
		if !found {
			return bad("đơn vị không thuộc hàng %s", p.Code)
		}
	}
	switch {
	case li.Qty == nil || li.Qty.Sign() <= 0:
		return bad("số lượng phải lớn hơn 0")
	case !new(big.Rat).Mul(li.Qty, big.NewRat(1000, 1)).IsInt():
		return bad("số lượng tối đa 3 chữ số lẻ")
	case li.Amount < 0:
		return bad("thành tiền không được âm")
	case li.Amount > maxAmount:
		return bad("thành tiền quá lớn")
	case li.Kg != nil && li.Kg.Sign() < 0:
		return bad("kg không được âm")
	}
	l.Qty = new(big.Rat).Set(li.Qty)
	l.BaseQty = units.ToBase(l.Qty, string(l.UnitBigSide), l.UnitFactor)
	if p.WeightKg != nil {
		l.BaremKg = units.RoundQty(new(big.Rat).Mul(l.BaseQty, p.WeightKg))
	}
	if li.Kg != nil {
		l.Kg = units.RoundQty(li.Kg)
		l.KgEdited = l.BaremKg == nil || l.Kg.Cmp(l.BaremKg) != 0
		if l.KgEdited && l.BaremKg != nil && l.BaremKg.Sign() > 0 {
			d := new(big.Rat).Sub(l.Kg, l.BaremKg)
			l.DeviationPct = d.Mul(d.Quo(d, l.BaremKg), hundred)
		}
	} else if l.BaremKg != nil {
		l.Kg = new(big.Rat).Set(l.BaremKg)
	}
	return l
}

// shareFreight chia tiền xe theo kg từng dòng, phần lẻ dồn vào dòng kg lớn nhất (research R5, FR-402, FR-403). Có
// tiền xe mà dòng không có kg: dòng báo lỗi (quyết định 5); tiền xe 0: dòng thiếu kg chỉ ghi chữ nhỏ. Trả false khi
// có tiền xe mà chưa chia được.
func shareFreight(pu *Purchase) bool {
	if pu.FreightTotal <= 0 {
		for i := range pu.Lines {
			if l := &pu.Lines[i]; l.Problem == "" && l.Kg == nil {
				l.Hint = "không có tiền xe: không cần kg"
			}
		}
		return true
	}
	missing := false
	for i := range pu.Lines {
		if l := &pu.Lines[i]; l.Problem == "" && (l.Kg == nil || l.Kg.Sign() == 0) {
			l.Problem, missing = "chưa có trọng lượng: gõ kg", true
		}
	}
	if missing || pu.TotalKg.Sign() == 0 {
		return false
	}
	var sum int64
	big1 := -1
	for i := range pu.Lines {
		l := &pu.Lines[i]
		if l.Problem != "" {
			continue
		}
		x := new(big.Rat).Mul(big.NewRat(pu.FreightTotal, 1), l.Kg)
		l.FreightShare = money.Round(x.Quo(x, pu.TotalKg))
		sum += l.FreightShare
		if big1 < 0 || l.Kg.Cmp(pu.Lines[big1].Kg) > 0 {
			big1 = i
		}
	}
	if big1 >= 0 {
		pu.Lines[big1].FreightShare += pu.FreightTotal - sum
	}
	return true
}

// DeviationText là chữ dưới ô kg khi kg khác barem (NH-02): "nhẹ hơn barem 5,0%", "nặng hơn barem 2,0%".
func DeviationText(pct *big.Rat) string {
	if pct == nil || pct.Sign() == 0 {
		return ""
	}
	word := "nặng hơn"
	if pct.Sign() < 0 {
		word = "nhẹ hơn"
	}
	a := new(big.Rat).Abs(pct)
	tenth := money.Round(new(big.Rat).Mul(a, big.NewRat(10, 1)))
	return fmt.Sprintf("%s barem %d,%d%%", word, tenth/10, tenth%10)
}

// roundCost làm tròn giá vốn đơn vị tới 4 chữ số lẻ (NUMERIC(18,4)), nửa lên.
func roundCost(r *big.Rat) *big.Rat {
	x := new(big.Rat).Mul(r, big.NewRat(10000, 1))
	return big.NewRat(money.Round(x), 10000)
}

// CreatePurchase lưu phiếu nhập (câu chuyện 1): mọi tài khoản bán hàng; mã PN; cộng tồn, tính lại giá vốn bình quân;
// Trả ngay, Đã trả tiền xe lưu kèm phiếu chi; cả phiếu trong một giao dịch (FR-404).
func CreatePurchase(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in Input) (*Purchase, error) {
	if err := auth.Require(actor, auth.PermPurchase, "lập phiếu nhập"); err != nil {
		return nil, err
	}
	if err := checkHeader(in); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var supCode string
		err := tx.QueryRow(ctx, `SELECT code FROM suppliers WHERE id = $1`, in.SupplierID).Scan(&supCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return inputErr("Chọn nhà cung cấp")
		}
		if err != nil {
			return err
		}
		pu, err := Preview(ctx, tx, in)
		if err != nil {
			return err
		}
		for _, l := range pu.Lines {
			if l.Problem != "" {
				return inputErr("Dòng %d: %s", l.Position, l.Problem)
			}
		}
		if pu.GoodsTotal > maxAmount {
			return inputErr("Tổng tiền hàng quá lớn, kiểm lại thành tiền")
		}
		if in.PayNow > pu.GoodsTotal {
			return inputErr("Trả ngay %s lớn hơn tiền hàng %s", money.Format(in.PayNow), money.Format(pu.GoodsTotal))
		}
		if in.FreightPaid && pu.FreightTotal == 0 {
			return inputErr("Phiếu không có tiền xe để trả")
		}
		code, err := sales.NextCode(ctx, tx, "PN")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO purchases (code, supplier_id, received_on, supplier_invoice, note, freight_mode,
				freight_per_kg, freight_total, goods_total, created_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
			code, in.SupplierID, in.ReceivedOn, pu.SupplierInvoice, pu.Note, in.FreightMode, pu.FreightPerKg, pu.FreightTotal,
			pu.GoodsTotal, now, actor.ID).Scan(&id); err != nil {
			return err
		}
		moves := make([]inventory.Move, len(pu.Lines))
		for i, l := range pu.Lines {
			var unitID *int64
			var side *string
			if l.UnitID != 0 {
				unitID = &l.UnitID
				s := string(l.UnitBigSide)
				side = &s
			}
			var lid int64
			if err := tx.QueryRow(ctx, `INSERT INTO purchase_lines (purchase_id, position, product_id, product_unit_id, product_code,
					product_name, unit_name, unit_big_side, unit_factor, qty, base_qty, kg, kg_edited, amount, freight_share, unit_cost)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id`,
				id, l.Position, l.ProductID, unitID, l.ProductCode, l.ProductName, l.UnitName, side, db.Dec(l.UnitFactor),
				db.Dec(l.Qty), db.Dec(round20(l.BaseQty)), db.Dec(l.Kg), l.KgEdited, l.Amount, l.FreightShare, db.Dec(l.UnitCost)).Scan(&lid); err != nil {
				return err
			}
			moves[i] = inventory.Move{ProductID: l.ProductID, Kind: inventory.KindPurchase, Qty: l.BaseQty, UnitCost: l.UnitCost,
				PurchaseLineID: lid}
		}
		if _, err := inventory.Apply(ctx, tx, actor.ID, moves); err != nil {
			return err
		}
		text := fmt.Sprintf("%s nhập của %s: %d dòng, tiền hàng %s, tiền xe %s", code, supCode, len(pu.Lines),
			money.Format(pu.GoodsTotal), money.Format(pu.FreightTotal))
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Purchase, EntityID: id,
			New: audit.Snapshot(text, map[string]any{"code": code, "supplier": supCode, "lines": len(pu.Lines),
				"goods_total": pu.GoodsTotal, "freight_total": pu.FreightTotal, "pay_now": in.PayNow})}); err != nil {
			return err
		}
		if in.PayNow > 0 {
			pid, _, err := insertPayout(ctx, tx, actor.ID, now, payout{kind: "supplier", supplierID: in.SupplierID,
				amount: in.PayNow, method: in.PayMethod, note: "Trả ngay " + code, acct: in.PayAccountID})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO payout_allocations (payout_id, purchase_id, amount) VALUES ($1, $2, $3)`,
				pid, id, in.PayNow); err != nil {
				return err
			}
		}
		if in.FreightPaid {
			if _, _, err := insertPayout(ctx, tx, actor.ID, now, payout{kind: "freight", purchaseID: id, payee: in.FreightPayee,
				amount: pu.FreightTotal, method: in.FreightMethod, note: "Tiền xe " + code, acct: in.FreightAccountID}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetPurchase(ctx, c, id)
}

func checkHeader(in Input) error {
	switch {
	case in.SupplierID == 0:
		return inputErr("Chọn nhà cung cấp")
	case in.ReceivedOn.IsZero():
		return inputErr("Chọn ngày nhập")
	case len(in.Lines) == 0:
		return inputErr("Phiếu nhập chưa có hàng")
	case in.FreightMode != FreightKg && in.FreightMode != FreightTotal:
		return inputErr("Chọn cách tính tiền xe")
	case in.FreightPerKg < 0 || in.FreightTotal < 0:
		return inputErr("Tiền xe không được âm")
	case in.FreightPerKg > maxAmount || in.FreightTotal > maxAmount:
		return inputErr("Tiền xe quá lớn")
	case utf8.RuneCountInString(strings.TrimSpace(in.SupplierInvoice)) > 60:
		return inputErr("Số hóa đơn NCC tối đa 60 chữ")
	case utf8.RuneCountInString(strings.TrimSpace(in.Note)) > 300:
		return inputErr("Ghi chú tối đa 300 chữ")
	case in.PayNow < 0:
		return inputErr("Trả ngay không được âm")
	case in.PayNow > 0 && !validMethod(in.PayMethod):
		return inputErr("Trả ngay: chọn tiền mặt hay chuyển khoản")
	case in.FreightPaid && !validMethod(in.FreightMethod):
		return inputErr("Tiền xe: chọn tiền mặt hay chuyển khoản")
	case utf8.RuneCountInString(strings.TrimSpace(in.FreightPayee)) > 120:
		return inputErr("Người nhận tiền xe tối đa 120 chữ")
	}
	return nil
}

func validMethod(m string) bool { return m == MethodCash || m == MethodTransfer }

// round20: số quy về đơn vị cơ bản lưu 20 chữ số lẻ như sổ kho (1 m của hàng 1 cây = 6 m).
func round20(r *big.Rat) *big.Rat {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(20), nil)
	x := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	q, m := new(big.Int).QuoRem(x.Num(), x.Denom(), new(big.Int))
	if m.Mul(m, big.NewInt(2)).Cmp(x.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(q, scale)
}

// GetPurchase đọc một phiếu nhập kèm dòng, đã trả, còn nợ.
func GetPurchase(ctx context.Context, c db.Conn, id int64) (*Purchase, error) {
	pu := &Purchase{TotalKg: new(big.Rat)}
	err := c.QueryRow(ctx, `SELECT p.id, p.code, p.supplier_id, s.code, s.name, p.received_on, p.supplier_invoice, p.note,
			p.freight_mode, p.freight_per_kg, p.freight_total, p.goods_total, p.status, p.cancel_reason, p.created_at, u.username,
			p.cancelled_at, COALESCE(cu.username, ''),
			p.goods_total - `+purchaseDebt+`, `+purchaseDebt+`,
			COALESCE((SELECT sum(o.amount) FROM payouts o WHERE o.kind = 'freight' AND o.purchase_id = p.id), 0), p.opening
		FROM purchases p JOIN suppliers s ON s.id = p.supplier_id JOIN users u ON u.id = p.created_by
			LEFT JOIN users cu ON cu.id = p.cancelled_by WHERE p.id = $1`, id).Scan(
		&pu.ID, &pu.Code, &pu.SupplierID, &pu.SupplierCode, &pu.SupplierName, &pu.ReceivedOn, &pu.SupplierInvoice, &pu.Note,
		&pu.FreightMode, &pu.FreightPerKg, &pu.FreightTotal, &pu.GoodsTotal, &pu.Status, &pu.CancelReason, &pu.CreatedAt,
		&pu.CreatedByName, &pu.CancelledAt, &pu.CancelledByName, &pu.Paid, &pu.Debt, &pu.FreightPaid, &pu.Opening)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT id, position, product_id, COALESCE(product_unit_id, 0), product_code, product_name, unit_name,
			COALESCE(unit_big_side, ''), unit_factor, qty, base_qty, kg, kg_edited, amount, freight_share, unit_cost
		FROM purchase_lines WHERE purchase_id = $1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		var side string
		var factor, qty, base, kg, cost db.Decimal
		if err := rows.Scan(&l.ID, &l.Position, &l.ProductID, &l.UnitID, &l.ProductCode, &l.ProductName, &l.UnitName, &side,
			&factor, &qty, &base, &kg, &l.KgEdited, &l.Amount, &l.FreightShare, &cost); err != nil {
			return nil, err
		}
		l.UnitBigSide, l.UnitFactor, l.Qty, l.BaseQty, l.UnitCost = units.BigSide(side), factor.Rat, qty.Rat, base.Rat, cost.Rat
		if kg.Valid {
			l.Kg = kg.Rat
			pu.TotalKg.Add(pu.TotalKg, kg.Rat)
		}
		pu.Lines = append(pu.Lines, l)
	}
	return pu, rows.Err()
}

// WeightHint là gợi ý ghi trọng lượng vào danh mục: hàng chưa có trọng lượng mà phiếu nhập có dòng gõ kg (FR-418).
type WeightHint struct {
	ProductID   int64
	ProductCode string
	ProductName string
	BaseUnit    string
	KgPerUnit   *big.Rat // tổng kg gõ ÷ tổng số quy về đơn vị cơ bản, 3 chữ số lẻ
}

// WeightHints trả gợi ý của phiếu nhập purchaseID; hàng đã có trọng lượng thì không gợi ý (đề xuất 21).
func WeightHints(ctx context.Context, c db.Conn, purchaseID int64) ([]WeightHint, error) {
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.name, u.name, sum(l.kg), sum(l.base_qty)
		FROM purchase_lines l JOIN products p ON p.id = l.product_id JOIN units u ON u.id = p.base_unit_id
		WHERE l.purchase_id = $1 AND l.kg_edited AND l.kg > 0 AND p.weight_kg IS NULL
		GROUP BY p.id, p.code, p.name, u.name ORDER BY min(l.position)`, purchaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeightHint
	for rows.Next() {
		var h WeightHint
		var kg, base db.Decimal
		if err := rows.Scan(&h.ProductID, &h.ProductCode, &h.ProductName, &h.BaseUnit, &kg, &base); err != nil {
			return nil, err
		}
		h.BaseUnit = strings.ToLower(h.BaseUnit)
		if r := units.RoundQty(new(big.Rat).Quo(kg.Rat, base.Rat)); r.Sign() > 0 {
			h.KgPerUnit = r
			out = append(out, h)
		}
	}
	return out, rows.Err()
}
