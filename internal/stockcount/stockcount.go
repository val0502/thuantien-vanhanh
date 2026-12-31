// Package stockcount: phiếu kiểm kho [KH-04] (specs/006-nhap-hang câu chuyện 5, FR-411, FR-412). Kiểm dần từng nhóm hoặc
// vài hàng; đang kiểm vẫn bán; tồn chỉ đổi khi chủ duyệt, theo lệch lúc đếm (đề xuất 9).
package stockcount

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Trạng thái phiếu (data-model.md stock_counts.status). Bỏ phiếu đang kiểm là xóa phiếu.
const (
	StatusOpen     = "open"
	StatusWaiting  = "waiting"
	StatusApproved = "approved"
)

// Lý do lệch (đặc tả 5.4). Lưu đúng chữ này vào stock_count_lines.reason.
const (
	ReasonMiscount = "Đếm sai lần trước"
	ReasonDamaged  = "Hư hỏng"
	ReasonLost     = "Mất"
	ReasonWrongIn  = "Nhập sai"
	ReasonCutLoss  = "Hao cắt hoặc đo không chính xác"
	ReasonUnknown  = "Chưa rõ"
)

// Reasons theo thứ tự hiện trên ô chọn.
var Reasons = []string{ReasonMiscount, ReasonDamaged, ReasonLost, ReasonWrongIn, ReasonCutLoss, ReasonUnknown}

// InputError: dữ liệu người nhập sai hoặc phiếu không ở trạng thái làm được việc này.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, args ...any) error { return &InputError{fmt.Sprintf(format, args...)} }

// ErrNotFound: không có phiếu, dòng này (phiếu đã bỏ cũng vậy).
var ErrNotFound = errors.New("không có phiếu kiểm này")

// Unit là một đơn vị đếm được của hàng (ID 0 = đơn vị cơ bản).
type Unit struct {
	ID   int64
	Name string
}

// Line là một dòng phiếu. Qty nil = chưa đếm: SystemQty là tồn hiện tại (Live). Đã đếm: SystemQty là tồn máy lúc
// gõ số đếm, Diff = BaseQty − SystemQty.
type Line struct {
	ID        int64
	ProductID int64
	Code      string
	Name      string
	BaseUnit  string
	WeightKg  *big.Rat
	Units     []Unit // đơn vị cơ bản đứng đầu
	Qty       *big.Rat
	UnitID    int64
	UnitName  string // đơn vị đã đếm: tên đơn vị, "kg", hoặc đơn vị cơ bản
	ByKg      bool
	BaseQty   *big.Rat
	Estimate  bool
	SystemQty *big.Rat
	Live      bool
	Diff      *big.Rat
	Avg       *big.Rat // giá vốn bình quân hiện tại (lệch thành tiền); nil = chưa có
	Reason    string
}

// Count là một phiếu kiểm.
type Count struct {
	ID             int64
	Code           string
	Scope          string
	Status         string
	CreatedAt      time.Time
	CreatedByName  string
	SentAt         *time.Time
	ApprovedAt     *time.Time
	ApprovedByName string
	Lines          []Line
}

// StartInput: CategoryID (cả nhóm con) hoặc ProductIDs.
type StartInput struct {
	CategoryID int64
	ProductIDs []int64
}

// LineInput: số đếm của một dòng. Qty nil = xóa số đếm (dòng về chưa đếm). UnitID 0 = đơn vị cơ bản; ByKg quy kg ra
// đơn vị cơ bản theo trọng lượng của hàng.
type LineInput struct {
	Qty      *big.Rat
	UnitID   int64
	ByKg     bool
	Estimate bool
	Reason   string
}

// Start mở phiếu kiểm mới. Bỏ hàng chế biến, hàng đã xóa (hàng ngừng kinh doanh vẫn kiểm); hàng đang ở phiếu chưa duyệt khác thì báo (FR-412).
func Start(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in StartInput) (*Count, error) {
	if err := auth.Require(actor, auth.PermCount, "lập phiếu kiểm"); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		ids, scope, err := pick(ctx, tx, in)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return inputErr("Không có hàng để kiểm (hàng chế biến không kiểm: kiểm nguyên liệu)")
		}
		if err := inventory.Lock(ctx, tx, ids); err != nil {
			return err
		}
		if err := notElsewhere(ctx, tx, 0, ids); err != nil {
			return err
		}
		code, err := sales.NextCode(ctx, tx, "KK")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO stock_counts (code, scope, created_by, created_at) VALUES ($1, $2, $3, $4) RETURNING id`,
			code, scope, actor.ID, now).Scan(&id); err != nil {
			return err
		}
		if err := insertLines(ctx, tx, id, ids); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.StockCount, EntityID: id,
			New: audit.Text(fmt.Sprintf("%s: %s, %d hàng", code, scope, len(ids)))})
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// pick trả các hàng kiểm được (theo mã) và mô tả phạm vi.
func pick(ctx context.Context, tx pgx.Tx, in StartInput) ([]int64, string, error) {
	const usable = ` AND p.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id) ORDER BY p.code`
	if in.CategoryID != 0 {
		var name string
		err := tx.QueryRow(ctx, `SELECT name FROM categories WHERE id = $1`, in.CategoryID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", inputErr("Không có nhóm hàng này")
		}
		if err != nil {
			return nil, "", err
		}
		ids, err := ids(ctx, tx, `WITH RECURSIVE t AS (SELECT id FROM categories WHERE id = $1
				UNION ALL SELECT c.id FROM categories c JOIN t ON c.parent_id = t.id)
			SELECT p.id FROM products p WHERE p.category_id IN (SELECT id FROM t)`+usable, in.CategoryID)
		return ids, "Nhóm " + name, err
	}
	if len(in.ProductIDs) == 0 {
		return nil, "", inputErr("Chọn nhóm hàng hoặc hàng để kiểm")
	}
	got, err := ids(ctx, tx, `SELECT p.id FROM products p WHERE p.id = ANY($1)`+usable, in.ProductIDs)
	return got, "Hàng chọn", err
}

func ids(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]int64, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// notElsewhere báo hàng đang ở phiếu chưa duyệt khác (gọi sau khi đã khóa tồn các hàng đó).
func notElsewhere(ctx context.Context, tx pgx.Tx, countID int64, productIDs []int64) error {
	rows, err := tx.Query(ctx, `SELECT p.code, c.code FROM stock_count_lines l JOIN stock_counts c ON c.id = l.count_id
		JOIN products p ON p.id = l.product_id
		WHERE l.product_id = ANY($1) AND c.id <> $2 AND c.status IN ('open', 'waiting') ORDER BY p.code`, productIDs, countID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var busy []string
	for rows.Next() {
		var p, k string
		if err := rows.Scan(&p, &k); err != nil {
			return err
		}
		busy = append(busy, p+" (đang ở "+k+")")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(busy) > 0 {
		return inputErr("Hàng đang kiểm ở phiếu khác, duyệt hoặc bỏ phiếu đó trước: %s", strings.Join(busy, ", "))
	}
	return nil
}

func insertLines(ctx context.Context, tx pgx.Tx, countID int64, productIDs []int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO stock_count_lines (count_id, product_id)
		SELECT $1, p.id FROM products p WHERE p.id = ANY($2) ORDER BY p.code ON CONFLICT DO NOTHING`, countID, productIDs)
	return err
}

// lockCount khóa phiếu và trả trạng thái.
func lockCount(ctx context.Context, tx pgx.Tx, id int64) (code, status string, err error) {
	err = tx.QueryRow(ctx, `SELECT code, status FROM stock_counts WHERE id = $1 FOR UPDATE`, id).Scan(&code, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return code, status, err
}

func mustOpen(code, status string) error {
	switch status {
	case StatusOpen:
		return nil
	case StatusWaiting:
		return inputErr("%s đang chờ chủ duyệt: không sửa được nữa", code)
	default:
		return inputErr("%s đã duyệt", code)
	}
}

// AddLines thêm vài hàng lẻ vào phiếu đang kiểm. Hàng chế biến, hàng đã có trong phiếu thì bỏ qua.
func AddLines(ctx context.Context, c db.Conn, actor *auth.User, countID int64, productIDs []int64) error {
	if err := auth.Require(actor, auth.PermCount, "thêm hàng vào phiếu kiểm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, countID)
		if err != nil {
			return err
		}
		if err := mustOpen(code, status); err != nil {
			return err
		}
		got, _, err := pick(ctx, tx, StartInput{ProductIDs: productIDs})
		if err != nil || len(got) == 0 {
			return err
		}
		if err := inventory.Lock(ctx, tx, got); err != nil {
			return err
		}
		if err := notElsewhere(ctx, tx, countID, got); err != nil {
			return err
		}
		return insertLines(ctx, tx, countID, got)
	})
}

// SetLine ghi số đếm của một dòng. Tồn máy lấy lúc gõ số đếm đầu tiên và giữ tới khi xóa số đếm (đặc tả 5.2);
// lệch thì phải có một trong các lý do (5.4).
func SetLine(ctx context.Context, c db.Conn, actor *auth.User, countID, lineID int64, in LineInput) error {
	if err := auth.Require(actor, auth.PermCount, "nhập số đếm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, countID)
		if err != nil {
			return err
		}
		if err := mustOpen(code, status); err != nil {
			return err
		}
		if in.Qty == nil {
			tag, err := tx.Exec(ctx, `UPDATE stock_count_lines SET qty = NULL, base_qty = NULL, system_qty = NULL, product_unit_id = NULL,
				by_kg = false, estimate = false, reason = '', counted_at = NULL WHERE id = $1 AND count_id = $2`, lineID, countID)
			if err == nil && tag.RowsAffected() == 0 {
				err = ErrNotFound
			}
			return err
		}
		pv, err := compute(ctx, tx, countID, lineID, in, true)
		if err != nil {
			return err
		}
		base, system, unitID := pv.BaseQty, pv.SystemQty, any(nil)
		if in.UnitID != 0 && !in.ByKg {
			unitID = in.UnitID
		}
		reason := strings.TrimSpace(in.Reason)
		if base.Cmp(system) == 0 {
			reason = ""
		} else if !validReason(reason) {
			return inputErr("Số đếm khác tồn máy: chọn lý do lệch")
		}
		_, err = tx.Exec(ctx, `UPDATE stock_count_lines SET qty = $2, base_qty = $3, system_qty = $4, product_unit_id = $5, by_kg = $6,
			estimate = $7, reason = $8, counted_at = now() WHERE id = $1`,
			lineID, db.Dec(in.Qty), db.Dec(base), db.Dec(system), unitID, in.ByKg, in.Estimate, reason)
		return err
	})
}

// LinePreview: số quy về đơn vị cơ bản, tồn máy dùng để tính lệch, lệch.
type LinePreview struct {
	BaseQty, SystemQty, Diff *big.Rat
}

// Preview tính một dòng như SetLine mà không lưu: màn hình giữ số vừa gõ của dòng lệch chưa có lý do (đặc tả 5.5).
func Preview(ctx context.Context, c db.Conn, countID, lineID int64, in LineInput) (*LinePreview, error) {
	if in.Qty == nil {
		return nil, inputErr("Chưa có số đếm")
	}
	var pv *LinePreview
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var err error
		pv, err = compute(ctx, tx, countID, lineID, in, false)
		return err
	})
	return pv, err
}

// compute kiểm số đếm, quy về đơn vị cơ bản, lấy tồn máy (đã ghi lúc đếm, hoặc tồn hiện tại; lock: khóa tồn trước).
func compute(ctx context.Context, tx pgx.Tx, countID, lineID int64, in LineInput, lock bool) (*LinePreview, error) {
	var productID int64
	var system, weight db.Decimal
	err := tx.QueryRow(ctx, `SELECT l.product_id, l.system_qty, p.weight_kg FROM stock_count_lines l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1 AND l.count_id = $2`, lineID, countID).Scan(&productID, &system, &weight)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if in.Qty.Sign() < 0 {
		return nil, inputErr("Số đếm không được âm")
	}
	if !new(big.Rat).Mul(in.Qty, big.NewRat(1000, 1)).IsInt() {
		return nil, inputErr("Số đếm lẻ tối đa 3 chữ số")
	}
	base := new(big.Rat).Set(in.Qty)
	switch {
	case in.ByKg:
		if weight.Rat == nil || weight.Rat.Sign() <= 0 {
			return nil, inputErr("Hàng chưa có trọng lượng: không đếm bằng kg được")
		}
		base = round20(new(big.Rat).Quo(in.Qty, weight.Rat))
	case in.UnitID != 0:
		var side string
		var factor db.Decimal
		err := tx.QueryRow(ctx, `SELECT big_side, factor FROM product_units WHERE id = $1 AND product_id = $2`, in.UnitID, productID).Scan(&side, &factor)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, inputErr("Đơn vị không thuộc hàng này")
		}
		if err != nil {
			return nil, err
		}
		base = round20(units.ToBase(in.Qty, side, factor.Rat))
	}
	if system.Rat == nil {
		if lock {
			if err := inventory.Lock(ctx, tx, []int64{productID}); err != nil {
				return nil, err
			}
		}
		lv, err := inventory.Stock(ctx, tx, []int64{productID})
		if err != nil {
			return nil, err
		}
		system.Rat = lv[productID].Qty
	}
	return &LinePreview{BaseQty: base, SystemQty: system.Rat, Diff: new(big.Rat).Sub(base, system.Rat)}, nil
}

func validReason(r string) bool {
	for _, x := range Reasons {
		if r == x {
			return true
		}
	}
	return false
}

// Send gửi chủ duyệt: phải có ít nhất một dòng đã đếm; dòng lệch đều có lý do (SetLine đã bắt).
func Send(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64) error {
	if err := auth.Require(actor, auth.PermCount, "gửi phiếu kiểm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := mustOpen(code, status); err != nil {
			return err
		}
		var counted, noReason int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE qty IS NOT NULL),
				count(*) FILTER (WHERE base_qty <> system_qty AND btrim(reason) = '') FROM stock_count_lines WHERE count_id = $1`, id).
			Scan(&counted, &noReason); err != nil {
			return err
		}
		if counted == 0 {
			return inputErr("Chưa đếm dòng nào: nhập số đếm trước khi gửi")
		}
		if noReason > 0 {
			return inputErr("Còn %d dòng lệch chưa có lý do", noReason)
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_counts SET status = 'waiting', sent_at = $2, sent_by = $3 WHERE id = $1`, id, now, actor.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.StockCount, EntityID: id,
			Field: "status", New: audit.Text(fmt.Sprintf("Gửi chủ duyệt %s: %d dòng đã đếm", code, counted))})
	})
}

// Back: chủ trả phiếu chờ duyệt lại cho người kiểm sửa.
func Back(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermApproveCount, "trả lại phiếu kiểm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusWaiting {
			return inputErr("%s không ở trạng thái chờ duyệt", code)
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_counts SET status = 'open', sent_at = NULL, sent_by = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.StockCount, EntityID: id,
			Field: "status", New: audit.Text("Trả lại người kiểm " + code)})
	})
}

// Approve: chủ duyệt; mỗi dòng đã đếm: tồn += số đếm − tồn máy lúc đếm (bán sau lúc đếm vẫn tính, đặc tả 5.7), kiểm
// lần cuối = ngày duyệt. Giá vốn bình quân không đổi.
func Approve(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64) error {
	if err := auth.Require(actor, auth.PermApproveCount, "duyệt phiếu kiểm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusWaiting {
			if status == StatusApproved {
				return inputErr("%s đã duyệt", code)
			}
			return inputErr("%s chưa gửi chủ duyệt", code)
		}
		rows, err := tx.Query(ctx, `SELECT id, product_id, base_qty, system_qty FROM stock_count_lines
			WHERE count_id = $1 AND qty IS NOT NULL ORDER BY id`, id)
		if err != nil {
			return err
		}
		var moves []inventory.Move
		var products []int64
		for rows.Next() {
			var lid, pid int64
			var base, system db.Decimal
			if err := rows.Scan(&lid, &pid, &base, &system); err != nil {
				rows.Close()
				return err
			}
			products = append(products, pid)
			if d := new(big.Rat).Sub(base.Rat, system.Rat); d.Sign() != 0 {
				moves = append(moves, inventory.Move{ProductID: pid, Kind: inventory.KindCount, Qty: d, CountLineID: lid})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := inventory.Lock(ctx, tx, products); err != nil {
			return err
		}
		if len(moves) > 0 {
			if _, err := inventory.Apply(ctx, tx, actor.ID, moves); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE product_stock SET counted_on = $2::date WHERE product_id = ANY($1)`,
			products, now.In(vnZone).Format("2006-01-02")); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_counts SET status = 'approved', approved_at = $2, approved_by = $3 WHERE id = $1`,
			id, now, actor.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Approve, EntityType: audit.StockCount, EntityID: id,
			New: audit.Text(fmt.Sprintf("Duyệt %s: %d hàng đã đếm, %d hàng đổi tồn", code, len(products), len(moves)))})
	})
}

// Drop bỏ phiếu đang kiểm: xóa phiếu, tồn không đổi (đặc tả 5.8).
func Drop(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermCount, "bỏ phiếu kiểm"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		code, status, err := lockCount(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusOpen {
			if status == StatusWaiting {
				return inputErr("%s đang chờ chủ duyệt: không bỏ được", code)
			}
			return inputErr("%s đã duyệt", code)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM stock_count_lines WHERE count_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM stock_counts WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.StockCount, EntityID: id,
			Old: audit.Text("Bỏ phiếu " + code)})
	})
}

// Get đọc phiếu và các dòng (theo thứ tự thêm vào phiếu).
func Get(ctx context.Context, c db.Conn, id int64) (*Count, error) {
	var k Count
	err := c.QueryRow(ctx, `SELECT c.id, c.code, c.scope, c.status, c.created_at, u.username, c.sent_at, c.approved_at, COALESCE(a.username, '')
		FROM stock_counts c JOIN users u ON u.id = c.created_by LEFT JOIN users a ON a.id = c.approved_by WHERE c.id = $1`, id).
		Scan(&k.ID, &k.Code, &k.Scope, &k.Status, &k.CreatedAt, &k.CreatedByName, &k.SentAt, &k.ApprovedAt, &k.ApprovedByName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT l.id, p.id, p.code, p.name, bu.name, p.weight_kg, l.qty, COALESCE(l.product_unit_id, 0),
			COALESCE(un.name, ''), l.by_kg, l.base_qty, l.estimate, l.system_qty, COALESCE(s.qty, 0), s.avg_cost, l.reason
		FROM stock_count_lines l JOIN products p ON p.id = l.product_id JOIN units bu ON bu.id = p.base_unit_id
		LEFT JOIN product_units pu ON pu.id = l.product_unit_id LEFT JOIN units un ON un.id = pu.unit_id
		LEFT JOIN product_stock s ON s.product_id = p.id
		WHERE l.count_id = $1 ORDER BY l.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		var weight, qty, base, system, stock, avg db.Decimal
		if err := rows.Scan(&l.ID, &l.ProductID, &l.Code, &l.Name, &l.BaseUnit, &weight, &qty, &l.UnitID, &l.UnitName, &l.ByKg,
			&base, &l.Estimate, &system, &stock, &avg, &l.Reason); err != nil {
			return nil, err
		}
		l.WeightKg, l.Qty, l.BaseQty, l.Avg = weight.Rat, qty.Rat, base.Rat, avg.Rat
		if l.Qty == nil {
			l.Live, l.SystemQty = true, stock.Rat
		} else {
			l.SystemQty = system.Rat
			l.Diff = new(big.Rat).Sub(l.BaseQty, l.SystemQty)
			switch {
			case l.ByKg:
				l.UnitName = "kg"
			case l.UnitID == 0:
				l.UnitName = l.BaseUnit
			}
		}
		k.Lines = append(k.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &k, unitsOf(ctx, c, k.Lines)
}

// unitsOf điền các đơn vị đếm được của từng dòng.
func unitsOf(ctx context.Context, c db.Conn, lines []Line) error {
	if len(lines) == 0 {
		return nil
	}
	at := make(map[int64]int, len(lines))
	pids := make([]int64, len(lines))
	for i := range lines {
		at[lines[i].ProductID] = i
		pids[i] = lines[i].ProductID
		lines[i].Units = []Unit{{Name: lines[i].BaseUnit}}
	}
	rows, err := c.Query(ctx, `SELECT pu.product_id, pu.id, u.name FROM product_units pu JOIN units u ON u.id = pu.unit_id
		WHERE pu.product_id = ANY($1) ORDER BY pu.product_id, pu.position, pu.id`, pids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var u Unit
		if err := rows.Scan(&pid, &u.ID, &u.Name); err != nil {
			return err
		}
		i := at[pid]
		lines[i].Units = append(lines[i].Units, u)
	}
	return rows.Err()
}

// vnZone: ngày kiểm lần cuối tính theo giờ Việt Nam (không đổi giờ theo mùa), máy chủ chạy giờ nào cũng vậy.
var vnZone = time.FixedZone("ICT", 7*3600)

// round20 giữ 20 chữ số lẻ như sổ kho (đơn vị cơ bản).
func round20(r *big.Rat) *big.Rat {
	s := r.FloatString(20)
	out, _ := new(big.Rat).SetString(s)
	return out
}

// Summary là một dòng danh sách phiếu kiểm.
type Summary struct {
	ID            int64
	Code          string
	Scope         string
	Status        string
	CreatedAt     time.Time
	CreatedByName string
	Lines         int
}

// List: phiếu kiểm mới nhất trước (100 phiếu gần nhất).
func List(ctx context.Context, c db.Conn) ([]Summary, error) {
	rows, err := c.Query(ctx, `SELECT c.id, c.code, c.scope, c.status, c.created_at, u.username,
			(SELECT count(*) FROM stock_count_lines l WHERE l.count_id = c.id)
		FROM stock_counts c JOIN users u ON u.id = c.created_by ORDER BY c.id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var s Summary
		if err := rows.Scan(&s.ID, &s.Code, &s.Scope, &s.Status, &s.CreatedAt, &s.CreatedByName, &s.Lines); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Group là một nhóm hàng (cả nhóm con) trên trang Kiểm kho: số mặt hàng kiểm được, số đã kiểm, ngày kiểm gần nhất.
type Group struct {
	ID          int64
	Path        string // "SẮT >> SẮT HỘP"
	Products    int
	Counted     int
	LastCounted *time.Time
}

// Groups: các nhóm hàng theo đường dẫn; hàng chế biến, hàng đã xóa không tính.
func Groups(ctx context.Context, c db.Conn) ([]Group, error) {
	rows, err := c.Query(ctx, `WITH RECURSIVE t AS (
			SELECT id, name::text AS path, id AS top FROM categories WHERE parent_id IS NULL
			UNION ALL SELECT c.id, t.path || ' >> ' || c.name, c.id FROM categories c JOIN t ON c.parent_id = t.id),
		sub AS (SELECT id AS root, id FROM categories
			UNION ALL SELECT sub.root, c.id FROM categories c JOIN sub ON c.parent_id = sub.id)
		SELECT t.id, t.path, count(p.id), count(s.counted_on), max(s.counted_on)
		FROM t JOIN sub ON sub.root = t.id
		LEFT JOIN products p ON p.category_id = sub.id AND p.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id)
		LEFT JOIN product_stock s ON s.product_id = p.id
		GROUP BY t.id, t.path ORDER BY t.path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Path, &g.Products, &g.Counted, &g.LastCounted); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
