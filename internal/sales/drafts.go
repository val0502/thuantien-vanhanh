package sales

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
	"thuantien/internal/catalog"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Đơn nháp (câu chuyện 10; FR-070–FR-074; data-model.md sale_drafts). Nháp không phải chứng từ: không
// mã, không nhật ký từng lần sửa (chỉ ghi khi xóa); người lập hoặc chủ mới sửa, xóa được.

// Trạng thái nháp (data-model.md sale_drafts.status).
const (
	DraftOpen    = "open"
	DraftPaid    = "paid"
	DraftDeleted = "deleted"
)

var (
	// ErrDraftNotFound: không có nháp này, hoặc nháp đã xóa.
	ErrDraftNotFound = errors.New("không có nháp này")
	// ErrDraftGone: nháp có nhưng đã xóa (tay hoặc hết hạn); vẫn là ErrDraftNotFound (errors.Is) cho các chỗ
	// không cần phân biệt. Màn hình bán hàng trả 410 thay vì 404 (contracts/man-hinh.md).
	ErrDraftGone = fmt.Errorf("%w (đã xóa)", ErrDraftNotFound)
	// ErrDraftLineNotFound: nháp không có dòng này.
	ErrDraftLineNotFound = errors.New("nháp không có dòng này")
)

// Draft là một đơn nháp, kèm tổng tính theo giá đã điền và thiết lập làm tròn hiện tại.
type Draft struct {
	ID            int64
	CreatedBy     int64
	CreatedByName string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Note          string
	OrderDisc     *int64   // giảm đơn bằng đồng; hoặc
	OrderDiscPct  *big.Rat // giảm đơn %
	Status        string
	OrderID       *int64    // hóa đơn tạo ra khi thanh toán
	BookingID     *int64    // đơn đặt tạo ra khi Lưu đơn đặt (005)
	ExpiresAt     time.Time // nháp đang soạn: lúc bị xóa nếu không ai sửa (FR-075)
	// Khách, thầu (specs/003-khach-hang): thông tin hiện tại, nil = khách lẻ / không thầu. ContractorFrom:
	// mã hóa đơn đã tự điền thầu (research R8), rỗng khi thầu chọn tay hoặc không tự điền.
	Customer       *customers.Customer
	Contractor     *customers.Customer
	ContractorFrom string
	ReservedCode   string    // mã BH đã giữ ở lần xem trước đầu (R5)
	Revision       int       // tăng ở mọi lần sửa nháp (R5)
	SaleDate       time.Time // ngày bán đã chọn (0 giờ, giờ Việt Nam); zero = hôm nay (câu chuyện 9)
	Shipping       Shipping  // ô giao (specs/004-giao-hang)
	Lines          []DraftLine
	Charges        []Charge
	Totals         DraftTotals
}

// DraftLine là một dòng nháp. Mã, tên, đơn vị đọc từ danh mục hiện tại (nháp không chép, FR-017 chỉ áp
// cho hóa đơn); ListPrice là giá lẻ lúc thêm (FR-071).
type DraftLine struct {
	ID          int64
	ProductID   int64
	UnitID      int64 // 0 = đơn vị cơ bản
	ProductCode string
	ProductName string
	UnitName    string
	Qty         *big.Rat
	ListPrice   *int64
	Price       *int64   // giá bán nhập tay; hoặc
	Disc        *int64   // giảm trên đơn giá; hoặc
	DiscPct     *big.Rat // giảm %
	Note        string
	Pieces      []units.Piece // quy cách (FR-083); có thì Qty = tổng các đoạn
	// Tính ra:
	UnitPrice int64
	Amount    int64
	Problem   string // lý do chưa thanh toán được dòng này (chưa có giá, hàng ngừng kinh doanh…); rỗng = ổn
}

// DraftTotals là các tổng của nháp, tính như hóa đơn (câu chuyện 2). Problem: lý do đầu tiên khiến nháp
// chưa thanh toán được, rỗng = ổn (giá sàn kiểm lúc thanh toán).
type DraftTotals struct {
	GoodsTotal     int64
	DiscountAmount int64
	ChargesTotal   int64
	RoundingAdj    int64
	AmountDue      int64
	Problem        string
}

// DraftLineAdd là dữ liệu thêm một dòng: hàng, đơn vị, số lượng; giá lẻ máy chủ điền.
type DraftLineAdd struct {
	ProductID int64
	UnitID    int64
	Qty       *big.Rat
}

// DraftLineEdit là dữ liệu sửa một dòng (thay cả dòng): Price, Disc, DiscPct nhiều nhất một; không có
// thì giá bán = giá lẻ đã điền.
type DraftLineEdit struct {
	Qty     *big.Rat
	Price   *int64
	Disc    *int64
	DiscPct *big.Rat
	Note    string
}

// DraftOrderEdit là phần đơn của nháp (thay cả phần): giảm đơn, thu khác, ghi chú.
type DraftOrderEdit struct {
	OrderDisc    *int64
	OrderDiscPct *big.Rat
	Charges      []ChargeInput
	Note         string
}

// NewDraft tạo nháp trống của actor.
func NewDraft(ctx context.Context, c db.Conn, actor *auth.User, now time.Time) (*Draft, error) {
	if err := auth.Require(actor, auth.PermSell, "bán hàng"); err != nil {
		return nil, err
	}
	var id int64
	if err := c.QueryRow(ctx, `INSERT INTO sale_drafts (created_by, created_at, updated_at) VALUES ($1, $2, $2) RETURNING id`,
		actor.ID, now).Scan(&id); err != nil {
		return nil, err
	}
	return GetDraft(ctx, c, id)
}

// GetDraft đọc nháp id (đang soạn hoặc đã thanh toán). Nháp đã xóa: ErrDraftNotFound.
func GetDraft(ctx context.Context, c db.Conn, id int64) (*Draft, error) {
	d := &Draft{ID: id}
	var pct db.Decimal
	var custID, thauID *int64
	var from, reserved *string
	var saleDate *time.Time
	err := c.QueryRow(ctx, `SELECT d.created_by, u.username, d.created_at, d.updated_at, d.note, d.discount_amount,
			d.discount_pct, d.status, d.order_id, d.customer_id, d.contractor_id, d.contractor_from, d.reserved_code, d.revision,
			d.sale_date, d.booking_id
		FROM sale_drafts d JOIN users u ON u.id = d.created_by WHERE d.id = $1 AND d.status <> 'deleted'`, id).Scan(
		&d.CreatedBy, &d.CreatedByName, &d.CreatedAt, &d.UpdatedAt, &d.Note, &d.OrderDisc, &pct, &d.Status, &d.OrderID,
		&custID, &thauID, &from, &reserved, &d.Revision, &saleDate, &d.BookingID)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_drafts WHERE id = $1)`, id).Scan(&exists); err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrDraftGone
		}
		return nil, ErrDraftNotFound
	}
	if err != nil {
		return nil, err
	}
	d.OrderDiscPct = pct.Rat
	if saleDate != nil {
		d.SaleDate = time.Date(saleDate.Year(), saleDate.Month(), saleDate.Day(), 0, 0, 0, 0, vnZone)
	}
	if from != nil {
		d.ContractorFrom = *from
	}
	if reserved != nil {
		d.ReservedCode = *reserved
	}
	if custID != nil {
		if d.Customer, err = customers.Get(ctx, c, *custID); err != nil {
			return nil, err
		}
	}
	if thauID != nil {
		if d.Contractor, err = customers.Get(ctx, c, *thauID); err != nil {
			return nil, err
		}
	}
	if err := loadShipping(ctx, c, d); err != nil {
		return nil, err
	}
	if err := loadDraftLines(ctx, c, d); err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT name, amount FROM sale_draft_charges WHERE draft_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	if d.Charges, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Charge, error) {
		var ch Charge
		return ch, r.Scan(&ch.Name, &ch.Amount)
	}); err != nil {
		return nil, err
	}
	cfg, err := settings.Sales(ctx, c)
	if err != nil {
		return nil, err
	}
	d.ExpiresAt = draftExpiry(d.UpdatedAt, cfg.DraftKeepDays)
	return d, d.computeTotals(cfg)
}

// draftExpiry: hạn của nháp sửa lần cuối lúc updated = lần sửa + số ngày giữ nháp (FR-075).
func draftExpiry(updated time.Time, keepDays int) time.Time {
	return updated.AddDate(0, 0, keepDays)
}

// Expired: nháp đang soạn đã quá hạn lúc now (coi như đã xóa dù chưa dọn, FR-075).
func (d *Draft) Expired(now time.Time) bool {
	return d.Status == DraftOpen && !now.Before(d.ExpiresAt)
}

// loadDraftLines đọc các dòng nháp, kèm mã, tên, đơn vị, trạng thái hàng hiện tại.
func loadDraftLines(ctx context.Context, c db.Conn, d *Draft) error {
	rows, err := c.Query(ctx, `SELECT l.id, l.product_id, COALESCE(l.product_unit_id, 0), p.code, p.name,
			CASE WHEN l.product_unit_id IS NULL THEN bu.name ELSE COALESCE(uu.name, '') END,
			p.status, p.deleted_at IS NOT NULL, l.product_unit_id IS NULL OR pu.id IS NOT NULL,
			l.qty, l.list_price, l.unit_price, l.discount_per_unit, l.discount_pct, l.note
		FROM sale_draft_lines l
		JOIN products p ON p.id = l.product_id
		JOIN units bu ON bu.id = p.base_unit_id
		LEFT JOIN product_units pu ON pu.id = l.product_unit_id AND pu.product_id = l.product_id
		LEFT JOIN units uu ON uu.id = pu.unit_id
		WHERE l.draft_id = $1 ORDER BY l.position, l.id`, d.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l DraftLine
		var status string
		var deleted, unitOK bool
		var qty, pct db.Decimal
		if err := rows.Scan(&l.ID, &l.ProductID, &l.UnitID, &l.ProductCode, &l.ProductName, &l.UnitName, &status, &deleted,
			&unitOK, &qty, &l.ListPrice, &l.Price, &l.Disc, &pct, &l.Note); err != nil {
			return err
		}
		l.Qty, l.DiscPct = qty.Rat, pct.Rat
		switch {
		case deleted:
			l.Problem = "không còn hàng này (đã xóa)"
		case catalog.Status(status) != catalog.StatusActive:
			l.Problem = l.ProductCode + " đã ngừng kinh doanh"
		case !unitOK:
			l.Problem = "đơn vị không còn thuộc hàng " + l.ProductCode
		}
		d.Lines = append(d.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	ids := make([]int64, len(d.Lines))
	for i := range d.Lines {
		ids[i] = d.Lines[i].ID
	}
	pieces, err := loadPieces(ctx, c, "draft_line_id", ids)
	if err != nil {
		return err
	}
	for i := range d.Lines {
		d.Lines[i].Pieces = pieces[d.Lines[i].ID]
	}
	return nil
}

// computeTotals tính tiền từng dòng và các tổng bằng cùng hàm tính tiền với hóa đơn (priceLine,
// orderDiscount, buildCharges, roundDue).
func (d *Draft) computeTotals(cfg *settings.SalesConfig) error {
	var t DraftTotals
	note := func(msg string) {
		if t.Problem == "" {
			t.Problem = msg
		}
	}
	for i := range d.Lines {
		l := &d.Lines[i]
		calc := Line{Qty: l.Qty, ListPrice: l.ListPrice}
		if err := priceLine(&calc, l.Price, l.Disc, l.DiscPct); err != nil {
			if l.Problem == "" {
				l.Problem = err.Error()
			}
		} else {
			l.UnitPrice, l.Amount = calc.UnitPrice, calc.Amount
		}
		if l.Problem != "" {
			note(fmt.Sprintf("Dòng %d: %s", i+1, l.Problem))
		}
		t.GoodsTotal += l.Amount
	}
	if t.GoodsTotal > maxAmount {
		note("Tổng tiền hàng quá lớn, kiểm lại số lượng, giá")
		d.Totals = t
		return nil
	}
	if len(d.Lines) == 0 {
		note("Nháp chưa có dòng hàng nào")
	}
	disc, _, err := orderDiscount(OrderInput{OrderDisc: d.OrderDisc, OrderDiscPct: d.OrderDiscPct}, t.GoodsTotal)
	if err != nil {
		note(err.Error())
	} else {
		t.DiscountAmount = disc
	}
	for _, ch := range d.Charges {
		t.ChargesTotal += ch.Amount
	}
	o := &Order{GoodsTotal: t.GoodsTotal, DiscountAmount: t.DiscountAmount, ChargesTotal: t.ChargesTotal}
	if err := o.roundDue(cfg); err != nil {
		return err
	}
	t.AmountDue, t.RoundingAdj = o.AmountDue, o.RoundingAdj
	d.Totals = t
	return nil
}

// ListDrafts trả các nháp đang soạn chưa hết hạn lúc now, sửa gần nhất trước (FR-074, FR-075). Mọi người
// bán đều xem được.
func ListDrafts(ctx context.Context, c db.Conn, now time.Time) ([]*Draft, error) {
	rows, err := c.Query(ctx, `SELECT id FROM sale_drafts WHERE status = 'open' ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	out := make([]*Draft, 0, len(ids))
	for _, id := range ids {
		d, err := GetDraft(ctx, c, id)
		if err != nil {
			return nil, err
		}
		if !d.Expired(now) {
			out = append(out, d)
		}
	}
	return out, nil
}

// lockedDraft là nháp đã khóa trong giao dịch.
type lockedDraft struct {
	id, createdBy int64
	status        string
	orderID       *int64
	bookingID     *int64 // nháp đã lưu thành đơn đặt (005)
}

// lockDraft khóa nháp id (FOR UPDATE) và kiểm actor là người lập hoặc chủ. Nháp đã xóa hoặc đang soạn mà
// hết hạn lúc now (FR-075): ErrDraftGone (là ErrDraftNotFound theo errors.Is); không có: ErrDraftNotFound.
func lockDraft(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, id int64, action string) (*lockedDraft, error) {
	if err := auth.Require(actor, auth.PermSell, action); err != nil {
		return nil, err
	}
	d := &lockedDraft{id: id}
	var updated time.Time
	err := tx.QueryRow(ctx, `SELECT created_by, status, order_id, booking_id, updated_at FROM sale_drafts WHERE id = $1 FOR UPDATE`, id).Scan(
		&d.createdBy, &d.status, &d.orderID, &d.bookingID, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDraftNotFound
	}
	if err == nil && d.status == DraftDeleted {
		return nil, ErrDraftGone // vẫn errors.Is ErrDraftNotFound; màn hình bán hàng trả 410
	}
	if err != nil {
		return nil, err
	}
	if d.status == DraftOpen {
		cfg, err := settings.Sales(ctx, tx)
		if err != nil {
			return nil, err
		}
		if !now.Before(draftExpiry(updated, cfg.DraftKeepDays)) {
			return nil, ErrDraftGone
		}
	}
	// Chủ sửa, xóa mọi nháp (FR-074). Chưa có quyền riêng cho việc này: dùng quyền của chủ "Sửa thiết lập"
	// tới khi đặc tả phân quyền (#2) gán theo chức vụ.
	if d.createdBy != actor.ID && !auth.Can(actor, auth.PermAdmin) {
		return nil, &auth.ForbiddenError{Perm: auth.PermAdmin, Action: action + " của người khác"}
	}
	return d, nil
}

// editDraft chạy fn trên nháp đang soạn đã khóa, rồi ghi lúc sửa.
func editDraft(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, action string,
	fn func(tx pgx.Tx, d *lockedDraft) error) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		d, err := lockDraft(ctx, tx, actor, now, id, action)
		if err != nil {
			return err
		}
		if d.status != DraftOpen {
			return inputErr("Nháp #%d đã thanh toán, không sửa được", id)
		}
		if err := fn(tx, d); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE sale_drafts SET updated_at = $2, revision = revision + 1 WHERE id = $1`, id, now)
		return err
	})
}

// AddDraftLine thêm một dòng vào nháp, điền giá lẻ hiện tại của đơn vị (FR-071); trả mã số dòng.
func AddDraftLine(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, in DraftLineAdd) (int64, error) {
	var lineID int64
	err := editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		if err := checkQty(in.Qty); err != nil {
			return inputErr("%s", capitalize(err.Error()))
		}
		ps, err := catalog.ListProductsByID(ctx, tx, []int64{in.ProductID})
		if err != nil {
			return err
		}
		if len(ps) == 0 {
			return inputErr("Không còn hàng này")
		}
		p := ps[0]
		if p.Status != catalog.StatusActive {
			return inputErr("%s đã ngừng kinh doanh", p.Code)
		}
		unitName := p.BaseUnit
		var unitID *int64
		if in.UnitID != 0 {
			found := false
			for _, u := range p.Units {
				if u.ID == in.UnitID {
					unitName, found = u.Unit, true
				}
			}
			if !found {
				return inputErr("Đơn vị không thuộc hàng %s", p.Code)
			}
			unitID = &in.UnitID
		}
		list := p.Prices.Cell(p.BaseUnit, unitName).Price
		return tx.QueryRow(ctx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, product_unit_id, qty, list_price)
			VALUES ($1, (SELECT COALESCE(max(position), 0) + 1 FROM sale_draft_lines WHERE draft_id = $1), $2, $3, $4, $5)
			RETURNING id`, draftID, p.ID, unitID, db.Dec(in.Qty), list).Scan(&lineID)
	})
	if err != nil {
		return 0, err
	}
	return lineID, nil
}

// UpdateDraftLine sửa số lượng, giá bán hoặc giảm, ghi chú của một dòng nháp. Số sai bị từ chối, dòng giữ
// giá trị cũ. Hàng chưa có giá lẻ mà chưa nhập giá bán thì vẫn lưu (dòng báo phải nhập giá).
func UpdateDraftLine(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, lineID int64, in DraftLineEdit) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		var list *int64
		err := tx.QueryRow(ctx, `SELECT list_price FROM sale_draft_lines WHERE id = $1 AND draft_id = $2`, lineID, draftID).Scan(&list)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDraftLineNotFound
		}
		if err != nil {
			return err
		}
		if err := checkQty(in.Qty); err != nil {
			return inputErr("%s", capitalize(err.Error()))
		}
		if err := checkNote("Ghi chú dòng", strings.TrimSpace(in.Note), MaxLineNote); err != nil {
			return err
		}
		var pieceQty db.Decimal
		if err := tx.QueryRow(ctx, `SELECT CASE WHEN EXISTS (SELECT 1 FROM line_pieces WHERE draft_line_id = $1)
			THEN qty END FROM sale_draft_lines WHERE id = $1`, lineID).Scan(&pieceQty); err != nil {
			return err
		}
		if pieceQty.Rat != nil && pieceQty.Rat.Cmp(in.Qty) != 0 {
			return inputErr("Số lượng theo quy cách: sửa quy cách, hoặc bỏ quy cách rồi sửa tay")
		}
		calc := Line{Qty: in.Qty, ListPrice: list}
		// Chưa có giá lẻ mà chưa nhập giá bán: vẫn lưu, dòng báo phải nhập giá (computeTotals), Pay từ chối.
		if err := priceLine(&calc, in.Price, in.Disc, in.DiscPct); err != nil && !errors.Is(err, errNoListPrice) {
			return inputErr("%s", capitalize(err.Error()))
		}
		_, err = tx.Exec(ctx, `UPDATE sale_draft_lines SET qty = $2, unit_price = $3, discount_per_unit = $4, discount_pct = $5,
			note = $6 WHERE id = $1`, lineID, db.Dec(in.Qty), in.Price, in.Disc, db.Dec(in.DiscPct), strings.TrimSpace(in.Note))
		return err
	})
}

// RemoveDraftLine bỏ một dòng nháp (xóa cứng: nháp chưa là chứng từ).
func RemoveDraftLine(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, lineID int64) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		tag, err := tx.Exec(ctx, `DELETE FROM sale_draft_lines WHERE id = $1 AND draft_id = $2`, lineID, draftID)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrDraftLineNotFound
		}
		return err
	})
}

// UpdateDraftOrder sửa phần đơn của nháp: giảm đơn (không lớn hơn tiền hàng hiện có), thu khác (thay cả
// danh sách), ghi chú.
func UpdateDraftOrder(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, in DraftOrderEdit) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		d, err := GetDraft(ctx, tx, draftID)
		if err != nil {
			return err
		}
		if _, _, err := orderDiscount(OrderInput{OrderDisc: in.OrderDisc, OrderDiscPct: in.OrderDiscPct}, d.Totals.GoodsTotal); err != nil {
			return err
		}
		charges, _, err := buildCharges(in.Charges)
		if err != nil {
			return err
		}
		if err := checkNote("Ghi chú đơn", strings.TrimSpace(in.Note), MaxOrderNote); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET discount_amount = $2, discount_pct = $3, note = $4 WHERE id = $1`,
			draftID, in.OrderDisc, db.Dec(in.OrderDiscPct), strings.TrimSpace(in.Note)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sale_draft_charges WHERE draft_id = $1`, draftID); err != nil {
			return err
		}
		for _, ch := range charges {
			if _, err := tx.Exec(ctx, `INSERT INTO sale_draft_charges (draft_id, name, amount) VALUES ($1, $2, $3)`,
				draftID, ch.Name, ch.Amount); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteDraft xóa nháp (đánh dấu đã xóa, giữ dòng), ghi nhật ký. Nháp đã thanh toán không xóa được.
func DeleteDraft(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		ld, err := lockDraft(ctx, tx, actor, now, draftID, "xóa nháp")
		if err != nil {
			return err
		}
		if ld.status != DraftOpen {
			return inputErr("Nháp #%d đã thanh toán, không xóa được", draftID)
		}
		d, err := GetDraft(ctx, tx, draftID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET status = 'deleted', deleted_at = $2, deleted_by = $3 WHERE id = $1`,
			draftID, now, actor.ID); err != nil {
			return err
		}
		text := fmt.Sprintf("Nháp #%d của %s: %d dòng, tổng %s", draftID, d.CreatedByName, len(d.Lines), money.Format(d.Totals.AmountDue))
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.SaleDraft,
			EntityID: draftID, Old: audit.Snapshot(text, map[string]any{
				"created_by": d.CreatedBy, "lines": len(d.Lines), "amount_due": d.Totals.AmountDue,
			})})
	})
}

// vnZone: giờ Việt Nam để ghi giờ trong nhật ký.
var vnZone = time.FixedZone("ICT", 7*3600)

// PurgeExpiredDrafts xóa mọi nháp đang soạn đã hết hạn lúc now (FR-075), như xóa tay, người làm là tài
// khoản "he_thong"; mỗi nháp một dòng nhật ký "Hệ thống xóa nháp hết hạn". Trả số nháp đã xóa. Máy chủ gọi
// lúc khởi động và mỗi giờ; trước khi dọn, nháp hết hạn đã không mở, sửa, thanh toán được (lockDraft).
func PurgeExpiredDrafts(ctx context.Context, c db.Conn, now time.Time) (int, error) {
	n := 0
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		cfg, err := settings.Sales(ctx, tx)
		if err != nil {
			return err
		}
		var sys int64
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, auth.SystemUsername).Scan(&sys); err != nil {
			return fmt.Errorf("tài khoản he_thong: %w", err)
		}
		rows, err := tx.Query(ctx, `SELECT id FROM sale_drafts WHERE status = 'open' AND updated_at <= $1 ORDER BY id FOR UPDATE`,
			now.AddDate(0, 0, -cfg.DraftKeepDays))
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		for _, id := range ids {
			d, err := GetDraft(ctx, tx, id)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET status = 'deleted', deleted_at = $2, deleted_by = $3 WHERE id = $1`,
				id, now, sys); err != nil {
				return err
			}
			text := fmt.Sprintf("Hệ thống xóa nháp hết hạn: Nháp #%d của %s, sửa lần cuối %s, %d dòng, tổng %s", id,
				d.CreatedByName, d.UpdatedAt.In(vnZone).Format("02/01/2006 15:04"), len(d.Lines), money.Format(d.Totals.AmountDue))
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: sys, Action: audit.Delete, EntityType: audit.SaleDraft,
				EntityID: id, Old: audit.Snapshot(text, map[string]any{
					"created_by": d.CreatedBy, "updated_at": d.UpdatedAt, "lines": len(d.Lines), "amount_due": d.Totals.AmountDue,
					"expired": true,
				})}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// capitalize viết hoa chữ đầu của lời báo.
func capitalize(s string) string {
	for i, r := range s {
		return strings.ToUpper(string(r)) + s[i+len(string(r)):]
	}
	return s
}
