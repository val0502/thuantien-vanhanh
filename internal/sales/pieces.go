package sales

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/units"
)

// Quy cách của dòng (FR-083, data-model.md line_pieces): đoạn lưu từng cái, thuộc dòng nháp hoặc dòng hóa đơn.

// checkPieces kiểm quy cách ps của dòng bán theo đơn vị unit: cùng kiểu với đơn vị, đoạn đúng; trả số lượng
// dòng (tổng các đoạn). ps rỗng: nil, nil.
func checkPieces(unit string, ps []units.Piece) (*big.Rat, error) {
	if len(ps) == 0 {
		return nil, nil
	}
	if want := units.PieceKindOf(unit); ps[0].Kind != want {
		return nil, fmt.Errorf("quy cách không hợp với đơn vị %s", unit)
	}
	q, err := units.PiecesQty(ps)
	if err != nil {
		return nil, err
	}
	return q, nil
}

// insertPieces ghi các đoạn cho dòng nháp (col = draft_line_id) hoặc dòng hóa đơn (col = sale_line_id).
func insertPieces(ctx context.Context, tx pgx.Tx, col string, lineID int64, ps []units.Piece) error {
	for i, p := range ps {
		var label *string
		if p.Kind == units.PieceText {
			s := strings.TrimSpace(p.Label)
			label = &s
		}
		if _, err := tx.Exec(ctx, `INSERT INTO line_pieces (`+col+`, position, kind, length_m, width_m, height_m, count, label)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, lineID, i+1, string(p.Kind),
			db.Dec(p.Length), db.Dec(p.Width), db.Dec(p.Height), db.Dec(p.Count), label); err != nil {
			return err
		}
	}
	return nil
}

// loadPieces đọc đoạn của các dòng ids (theo col), theo thứ tự; trả theo mã dòng.
func loadPieces(ctx context.Context, c db.Conn, col string, ids []int64) (map[int64][]units.Piece, error) {
	out := map[int64][]units.Piece{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := c.Query(ctx, `SELECT `+col+`, kind, length_m, width_m, height_m, count, COALESCE(label, '')
		FROM line_pieces WHERE `+col+` = ANY($1) ORDER BY `+col+`, position`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		var l, w, h, n db.Decimal
		var p units.Piece
		if err := rows.Scan(&id, &kind, &l, &w, &h, &n, &p.Label); err != nil {
			return nil, err
		}
		p.Kind, p.Length, p.Width, p.Height, p.Count = units.PieceKind(kind), l.Rat, w.Rat, h.Rat, n.Rat
		out[id] = append(out[id], p)
	}
	return out, rows.Err()
}

// SetDraftPieces thay quy cách của một dòng nháp (AC 11.20, 11.21): ps rỗng là bỏ quy cách, giữ số lượng;
// không rỗng thì số lượng dòng = tổng các đoạn. Đoạn sai, khác kiểu đơn vị: từ chối, dòng giữ nguyên.
func SetDraftPieces(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, lineID int64, ps []units.Piece) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		l, err := draftLineUnit(ctx, tx, draftID, lineID)
		if err != nil {
			return err
		}
		q, err := checkPieces(l.unit, ps)
		if err != nil {
			return inputErr("%s", capitalize(err.Error()))
		}
		if _, err := tx.Exec(ctx, `DELETE FROM line_pieces WHERE draft_line_id = $1`, lineID); err != nil {
			return err
		}
		if q == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_draft_lines SET qty = $2 WHERE id = $1`, lineID, db.Dec(q)); err != nil {
			return err
		}
		return insertPieces(ctx, tx, "draft_line_id", lineID, ps)
	})
}

// draftLineInfo là hàng, đơn vị hiện tại của một dòng nháp.
type draftLineInfo struct {
	productID int64
	unitID    int64
	unit      string
	pieces    int
}

func draftLineUnit(ctx context.Context, tx pgx.Tx, draftID, lineID int64) (*draftLineInfo, error) {
	var l draftLineInfo
	err := tx.QueryRow(ctx, `SELECT l.product_id, COALESCE(l.product_unit_id, 0),
			CASE WHEN l.product_unit_id IS NULL THEN bu.name ELSE COALESCE(uu.name, '') END,
			(SELECT count(*) FROM line_pieces lp WHERE lp.draft_line_id = l.id)
		FROM sale_draft_lines l
		JOIN products p ON p.id = l.product_id
		JOIN units bu ON bu.id = p.base_unit_id
		LEFT JOIN product_units pu ON pu.id = l.product_unit_id
		LEFT JOIN units uu ON uu.id = pu.unit_id
		WHERE l.id = $1 AND l.draft_id = $2`, lineID, draftID).Scan(&l.productID, &l.unitID, &l.unit, &l.pieces)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDraftLineNotFound
	}
	return &l, err
}

// LineChange là kết quả đổi đơn vị, đổi mẫu của một dòng nháp, để màn hình báo thu ngân (AC 11.18, 11.24).
type LineChange struct {
	Dropped   bool // quy cách đã bỏ vì đơn vị mới khác kiểu
	UnitReset bool // mẫu mới không có đơn vị đang bán: dòng về đơn vị cơ bản, số lượng giữ nguyên
}

// setDraftLineProduct đặt hàng p, đơn vị unitID (0 = cơ bản) cho dòng nháp: giá lẻ theo đơn vị mới (lúc
// đổi, FR-071), giá bán / giảm về mặc định; quy cách khác kiểu đơn vị mới thì bỏ (trả dropped = true).
// Đúng hàng, đúng đơn vị đang dùng: không đổi gì (chọn lại không làm mất giá đã sửa).
func setDraftLineProduct(ctx context.Context, tx pgx.Tx, lineID int64, old *draftLineInfo, p *catalog.Product, unitID int64) (bool, error) {
	if p.ID == old.productID && unitID == old.unitID {
		return false, nil
	}
	unitName := p.BaseUnit
	if unitID != 0 {
		found := false
		for _, u := range p.Units {
			if u.ID == unitID {
				unitName, found = u.Unit, true
			}
		}
		if !found {
			return false, inputErr("Đơn vị không thuộc hàng %s", p.Code)
		}
	}
	var uid *int64
	if unitID != 0 {
		uid = &unitID
	}
	list := p.Prices.Cell(p.BaseUnit, unitName).Price
	if _, err := tx.Exec(ctx, `UPDATE sale_draft_lines SET product_id = $2, product_unit_id = $3, list_price = $4,
			unit_price = NULL, discount_per_unit = NULL, discount_pct = NULL WHERE id = $1`, lineID, p.ID, uid, list); err != nil {
		return false, err
	}
	if old.pieces == 0 || units.PieceKindOf(unitName) == units.PieceKindOf(old.unit) {
		return false, nil
	}
	_, err := tx.Exec(ctx, `DELETE FROM line_pieces WHERE draft_line_id = $1`, lineID)
	return true, err
}

// ChangeDraftUnit đổi đơn vị của dòng nháp (AC 11.18); unitID 0 = đơn vị cơ bản. dropped: quy cách đã bỏ vì
// đơn vị mới khác kiểu (màn hình báo).
func ChangeDraftUnit(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, lineID, unitID int64) (ch LineChange, err error) {
	err = editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		l, err := draftLineUnit(ctx, tx, draftID, lineID)
		if err != nil {
			return err
		}
		p, err := activeProduct(ctx, tx, l.productID)
		if err != nil {
			return err
		}
		ch.Dropped, err = setDraftLineProduct(ctx, tx, lineID, l, p, unitID)
		return err
	})
	return ch, err
}

// ChangeDraftProduct đổi dòng nháp sang mẫu productID cùng họ, còn kinh doanh (AC 11.24, FR-084): giữ số
// lượng, quy cách, ghi chú; đơn vị cùng tên ở mẫu mới nếu có, không thì đơn vị cơ bản.
func ChangeDraftProduct(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, lineID, productID int64) (ch LineChange, err error) {
	err = editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		l, err := draftLineUnit(ctx, tx, draftID, lineID)
		if err != nil {
			return err
		}
		ps, err := catalog.ListProductsByID(ctx, tx, []int64{l.productID, productID})
		if err != nil {
			return err
		}
		var cur, next *catalog.Product
		for _, p := range ps {
			if p.ID == l.productID {
				cur = p
			}
			if p.ID == productID {
				next = p
			}
		}
		if cur == nil || next == nil {
			return inputErr("Không còn hàng này")
		}
		if cur.FamilyID == nil || next.FamilyID == nil || *cur.FamilyID != *next.FamilyID {
			return inputErr("%s không cùng họ với %s, chỉ đổi được sang mẫu cùng họ", next.Code, cur.Code)
		}
		if next.Status != catalog.StatusActive {
			return inputErr("%s đã ngừng kinh doanh", next.Code)
		}
		var unitID int64
		if l.unitID != 0 {
			for _, u := range next.Units {
				if u.Unit == l.unit {
					unitID = u.ID
				}
			}
			ch.UnitReset = unitID == 0 && next.ID != cur.ID
		}
		if next.ID == cur.ID {
			unitID = l.unitID
		}
		ch.Dropped, err = setDraftLineProduct(ctx, tx, lineID, l, next, unitID)
		return err
	})
	return ch, err
}

// activeProduct đọc hàng id, còn kinh doanh.
func activeProduct(ctx context.Context, tx pgx.Tx, id int64) (*catalog.Product, error) {
	ps, err := catalog.ListProductsByID(ctx, tx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, inputErr("Không còn hàng này")
	}
	if ps[0].Status != catalog.StatusActive {
		return nil, inputErr("%s đã ngừng kinh doanh", ps[0].Code)
	}
	return ps[0], nil
}
