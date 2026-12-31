package sales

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
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
	"thuantien/internal/pricing"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// LineInput là một dòng đơn người lập gửi (contracts/man-hinh.md "Tham số dòng và phần đơn"; FR-011).
// Price, Disc, DiscPct: nhiều nhất một trong ba; không có thì giá bán = giá lẻ.
type LineInput struct {
	ProductID int64
	UnitID    int64    // product_units.id; 0 = đơn vị cơ bản
	Qty       *big.Rat // > 0, tối đa 3 chữ số lẻ
	Price     *int64   // giá bán nhập tay; bắt buộc khi hàng chưa có giá lẻ (tiêu chí 2.9)
	Disc      *int64   // giảm trên đơn giá (đồng)
	DiscPct   *big.Rat // giảm % trên giá lẻ
	Note      string
	Pieces    []units.Piece // quy cách (FR-083); có thì Qty phải bằng tổng các đoạn

	// Thanh toán nháp (Pay): giá lẻ đã điền lúc thêm vào nháp thay cho giá lẻ hiện tại (FR-071).
	fromDraft bool
	draftList *int64
}

// ChargeInput là một khoản thu khác (vd phụ xe; tên khoản theo docs/tai-lieu-chot/mau-in.md).
type ChargeInput struct {
	Name   string
	Amount int64
}

// OrderInput là dữ liệu đủ để lưu một hóa đơn (FR-011, FR-013). Người bán, thời gian, khách lẻ, bảng giá
// máy chủ tự ghi.
type OrderInput struct {
	Lines        []LineInput
	OrderDisc    *int64   // giảm đơn bằng đồng; hoặc
	OrderDiscPct *big.Rat // giảm đơn % trên tổng tiền hàng
	Charges      []ChargeInput
	Note         string
	Cash         int64 // tiền mặt khách đưa (dư thì thối, FR-025)
	Transfer     int64 // chuyển khoản, ≤ khách cần trả
	// BankAccountID: tài khoản nhận chuyển khoản (specs/009-so-quy FR-903); nil = tài khoản mặc định.
	BankAccountID *int64
	CustomerID    int64 // 0 = khách lẻ; hóa đơn chép tên, số, địa chỉ lúc lưu (specs/003-khach-hang FR-103)
	ContractorID  int64 // thầu dẫn khách; 0 = không

	code string // mã BH đã giữ cho nháp (Pay, research R5); rỗng = lấy mã mới
	// enteredAt: đơn lùi ngày (003 câu chuyện 9): lúc nhập thật; nil = nhập lúc bán (now của Create).
	enteredAt *time.Time
}

// Trạng thái đơn (data-model.md sale_orders.status).
const (
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
)

// Order là một hóa đơn đã lưu, đúng như lúc lập (data-model.md sale_orders).
type Order struct {
	ID             int64
	Code           string
	CreatedAt      time.Time
	SellerID       int64
	Seller         string         // tên đăng nhập người bán
	CustomerID     *int64         // nil = khách lẻ
	Customer       *customers.Ref // bản chép khách lúc bán; nil = khách lẻ
	Contractor     *customers.Ref // thầu dẫn khách (mã, tên hiện tại); nil = không
	PriceList      string         // mã bảng giá đã dùng (pricing.RetailCode)
	Note           string
	GoodsTotal     int64
	DiscountPct    *big.Rat
	DiscountAmount int64
	ChargesTotal   int64
	RoundingStep   int64
	RoundingMode   money.Mode
	RoundingAdj    int64
	AmountDue      int64
	PaidCash       int64 // tiền mặt tính vào đơn (đã trừ tiền thối)
	PaidTransfer   int64
	BankAccountID  *int64 // tài khoản nhận phần chuyển khoản; nil = tiền mặt hoặc chưa rõ tài khoản (009 T5)
	CashGiven      int64  // tiền mặt khách đưa
	ChangeGiven    int64  // tiền thối
	Debt           int64  // còn nợ hiện tại (view sale_order_balances, FR-026)
	Status         string
	DraftID        *int64     // nháp đã thanh toán thành đơn này; nil = lập thẳng (dải bước, AC 11.7)
	EnteredAt      *time.Time // đơn lùi ngày: lúc nhập thật (CreatedAt là 23:59 ngày bán); nil = đơn thường
	// Hủy (FR-044): nil/rỗng khi đơn chưa hủy. CancelRefund là tiền đã thu phải hoàn cho khách.
	CancelledAt        *time.Time
	CancelledByName    string
	CancelReason       string
	CancelRefund       int64
	CancelRefundMethod string
	Lines              []Line // dòng của đơn (không gồm hàng mới của phiếu đổi trả)
	Charges            []Charge
	Receipts           []Receipt
	// Refundable: tiền phải hoàn nếu hủy đơn (FR-044): đã thu lúc bán + phiếu thu. Hóa đơn cũ KiotViet (011 FR-1107):
	// chỉ phiếu thu trên hệ thống mới, vì tiền trả thời KiotViet không vào sổ quỹ.
	Refundable int64
	Returns            []ReturnRef
	Log                []audit.Row    // nhật ký đơn, phiếu thu, phiếu đổi trả; cũ trước
	Delivery           *delivery.Info // thông tin giao (specs/004-giao-hang); nil = Khách lấy

	Part bool // hóa đơn phần của đơn đặt (005): không hủy ở đây (Cancel chặn), hủy qua trang Chờ giao

	// Hóa đơn cũ KiotViet (specs/011-chuyen-du-lieu): Source SourceKiotViet, Seller là tên theo file (SellerID 0),
	// PriceListName là bảng giá theo file (PriceList trống). Sửa từ / đã sửa thành (T2).
	Source                       string
	PriceListName                string
	EditedFromID                 int64
	EditedFromCode, EditedToCode string

	// Hóa đơn phần (CreatePart): đơn đặt, số phần, bảng giá lúc đặt; 0 = hóa đơn thường.
	bookingID, partNo, priceListID int64
}

// Line là một dòng hóa đơn (data-model.md sale_lines).
type Line struct {
	ID          int64
	Position    int
	ProductID   int64
	UnitID      int64 // 0 = đơn vị cơ bản
	ProductCode string
	ProductName string
	UnitName    string
	// Câu quy đổi của đơn vị bán lúc lập, như product_units; rỗng/nil = đơn vị cơ bản.
	UnitBigSide        units.BigSide
	UnitFactor         *big.Rat
	Qty                *big.Rat
	ListPrice          *int64 // nil: hàng chưa có giá lẻ lúc bán
	FloorPrice         *int64
	UnitPrice          int64
	DiscountPct        *big.Rat
	DiscountPerUnit    int64
	Amount             int64
	OrderDiscountShare int64
	BelowFloor         bool
	Note               string
	ReturnedQty        *big.Rat      // đã trả qua các phiếu đổi trả
	Pieces             []units.Piece // quy cách (FR-083), theo thứ tự

	allowBelowFloor bool   // hàng có dấu cho bán dưới giá sàn lúc lập (chỉ dùng khi kiểm, không lưu)
	bookingLineID   *int64 // dòng hóa đơn phần: dòng đơn đặt lấy hàng (CreatePart)
}

// Charge là một khoản thu khác trên hóa đơn.
type Charge struct {
	Name   string
	Amount int64
}

// InputError: dữ liệu người lập gửi sai (số lượng, giá, giảm, hàng không bán được). Màn hình báo lại
// cho người lập; lỗi khác là lỗi máy chủ.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, args ...any) error {
	return &InputError{Msg: fmt.Sprintf(format, args...)}
}

// Giới hạn ghi chú (FR-011, FR-013): đếm ký tự (chữ có dấu tính 1), sau khi bỏ khoảng trắng đầu cuối.
const (
	MaxLineNote  = 250
	MaxOrderNote = 500
)

// checkNote trả lỗi nhập nếu note (đã bỏ khoảng trắng) dài quá max; what là tên ô trong lời báo.
func checkNote(what, note string, max int) error {
	if n := utf8.RuneCountInString(note); n > max {
		return inputErr("%s dài %d ký tự, tối đa %d", what, n, max)
	}
	return nil
}

func lineErr(i int, format string, args ...any) error {
	return &InputError{Msg: fmt.Sprintf("Dòng %d: ", i+1) + fmt.Sprintf(format, args...)}
}

// Create lưu một hóa đơn từ in trong một giao dịch (FR-010–FR-019): đọc hàng, đơn vị, giá lẻ hiện tại;
// tính thành tiền, chia giảm đơn, làm tròn theo thiết lập lúc lưu; lấy mã BH; chép mọi giá trị lúc lập;
// ghi nhật ký. Cần quyền bán hàng. Dữ liệu sai trả *InputError; dòng dưới giá sàn khi không được phép trả
// *BelowFloorError (FR-021); cả hai không ghi gì.
func Create(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in OrderInput) (*Order, error) {
	if err := auth.Require(actor, auth.PermSell, "bán hàng"); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		o, err := build(ctx, tx, in)
		if err != nil {
			return err
		}
		cfg, err := settings.Sales(ctx, tx)
		if err != nil {
			return err
		}
		if err := checkFloor(o, actor, cfg); err != nil {
			return err
		}
		if err := o.roundDue(cfg); err != nil {
			return err
		}
		if err := applyPayment(o, in.Cash, in.Transfer); err != nil {
			return err
		}
		if o.BankAccountID, err = resolveAcct(ctx, tx, in.BankAccountID, o.PaidTransfer); err != nil {
			return err
		}
		if err := attachCustomer(ctx, tx, o, in); err != nil {
			return err
		}
		if o.Code = in.code; o.Code == "" {
			if o.Code, err = nextCode(ctx, tx, "BH"); err != nil {
				return err
			}
		}
		o.EnteredAt = in.enteredAt
		id, err = insert(ctx, tx, actor, now, o)
		return err
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// roundDue tính khách cần trả: tiền hàng − giảm đơn + thu khác, làm tròn theo thiết lập (FR-031).
func (o *Order) roundDue(cfg *settings.SalesConfig) error {
	o.RoundingStep, o.RoundingMode = cfg.RoundingStep, cfg.RoundingMode
	raw := o.GoodsTotal - o.DiscountAmount + o.ChargesTotal
	due, err := money.RoundTo(raw, o.RoundingStep, o.RoundingMode)
	if err != nil {
		return err
	}
	o.AmountDue, o.RoundingAdj = due, due-raw
	return nil
}

// build kiểm và tính các dòng, giảm đơn, thu khác (chưa làm tròn).
func build(ctx context.Context, tx pgx.Tx, in OrderInput) (*Order, error) {
	if len(in.Lines) == 0 {
		return nil, inputErr("Đơn chưa có dòng hàng nào")
	}
	o := &Order{Note: strings.TrimSpace(in.Note)}
	if err := checkNote("Ghi chú đơn", o.Note, MaxOrderNote); err != nil {
		return nil, err
	}
	var err error
	if o.Lines, o.GoodsTotal, err = buildLines(ctx, tx, in.Lines); err != nil {
		return nil, err
	}
	if o.DiscountAmount, o.DiscountPct, err = orderDiscount(in, o.GoodsTotal); err != nil {
		return nil, err
	}
	amounts := make([]int64, len(o.Lines))
	for i, l := range o.Lines {
		amounts[i] = l.Amount
	}
	shares, err := money.Allocate(o.DiscountAmount, amounts)
	if err != nil {
		return nil, inputErr("Giảm đơn: %s", err)
	}
	for i := range o.Lines {
		o.Lines[i].OrderDiscountShare = shares[i]
	}
	if o.Charges, o.ChargesTotal, err = buildCharges(in.Charges); err != nil {
		return nil, err
	}
	return o, nil
}

// buildLines đọc hàng, đơn vị, giá lẻ hiện tại và tính các dòng in (chưa chia giảm đơn); trả dòng và tổng
// thành tiền. Dùng cho đơn và hàng mới của phiếu đổi trả (FR-042).
func buildLines(ctx context.Context, tx pgx.Tx, in []LineInput) ([]Line, int64, error) {
	ids := make([]int64, len(in))
	for i, l := range in {
		ids[i] = l.ProductID
	}
	ps, err := catalog.ListProductsByID(ctx, tx, ids) // không có hàng đã xóa
	if err != nil {
		return nil, 0, err
	}
	byID := make(map[int64]*catalog.Product, len(ps))
	for _, p := range ps {
		byID[p.ID] = p
	}
	var out []Line
	var total int64
	for i, li := range in {
		l, err := buildLine(i, li, byID[li.ProductID])
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
		total += l.Amount
		if total > maxAmount {
			return nil, 0, inputErr("Tổng tiền hàng quá lớn, kiểm lại số lượng, giá")
		}
	}
	return out, total, nil
}

// buildCharges kiểm các khoản thu khác, trả khoản đã chuẩn hóa và tổng.
func buildCharges(in []ChargeInput) ([]Charge, int64, error) {
	var out []Charge
	var total int64
	for _, ch := range in {
		name := strings.TrimSpace(ch.Name)
		if name == "" {
			return nil, 0, inputErr("Thu khác phải có tên khoản")
		}
		if ch.Amount <= 0 {
			return nil, 0, inputErr("Thu khác %q phải lớn hơn 0 đồng", name)
		}
		if ch.Amount > maxAmount-total {
			return nil, 0, inputErr("Thu khác quá lớn, kiểm lại số tiền")
		}
		out = append(out, Charge{Name: name, Amount: ch.Amount})
		total += ch.Amount
	}
	return out, total, nil
}

var thousand = big.NewInt(1000)

// maxAmount chặn số tiền quá lớn (gõ nhầm số lượng) trước khi tràn int64: 10^15 đồng, xa mọi đơn thật.
const maxAmount int64 = 1_000_000_000_000_000

var maxAmountRat = new(big.Rat).SetInt64(maxAmount)

func buildLine(i int, li LineInput, p *catalog.Product) (Line, error) {
	if p == nil {
		return Line{}, lineErr(i, "không còn hàng này")
	}
	if p.Status != catalog.StatusActive {
		return Line{}, lineErr(i, "%s đã ngừng kinh doanh", p.Code)
	}
	l := Line{Position: i + 1, ProductID: p.ID, UnitID: li.UnitID, ProductCode: p.Code, ProductName: p.Name,
		UnitName: p.BaseUnit, Note: strings.TrimSpace(li.Note)}
	if n := utf8.RuneCountInString(l.Note); n > MaxLineNote {
		return Line{}, lineErr(i, "ghi chú dài %d ký tự, tối đa %d", n, MaxLineNote)
	}
	if li.UnitID != 0 {
		var found bool
		for _, u := range p.Units {
			if u.ID == li.UnitID {
				l.UnitName, l.UnitBigSide, l.UnitFactor, found = u.Unit, u.BigSide, new(big.Rat).Set(u.Factor), true
			}
		}
		if !found {
			return Line{}, lineErr(i, "đơn vị không thuộc hàng %s", p.Code)
		}
	}
	if err := checkQty(li.Qty); err != nil {
		return Line{}, lineErr(i, "%s", err)
	}
	l.Qty = new(big.Rat).Set(li.Qty)
	if q, err := checkPieces(l.UnitName, li.Pieces); err != nil {
		return Line{}, lineErr(i, "%s", err)
	} else if q != nil && q.Cmp(l.Qty) != 0 {
		return Line{}, lineErr(i, "số lượng khác tổng quy cách")
	}
	l.Pieces = li.Pieces
	cell := p.Prices.Cell(p.BaseUnit, l.UnitName)
	l.ListPrice, l.FloorPrice = cell.Price, cell.Floor
	if li.fromDraft {
		l.ListPrice = li.draftList
	}
	l.allowBelowFloor = p.Prices.AllowBelowFloor
	if err := priceLine(&l, li.Price, li.Disc, li.DiscPct); err != nil {
		if errors.Is(err, errNoListPrice) {
			return Line{}, lineErr(i, "%s (%s) chưa có giá lẻ, phải nhập giá bán", p.Code, l.UnitName)
		}
		return Line{}, lineErr(i, "%s", err)
	}
	return l, nil
}

// checkQty: số lượng > 0, tối đa 3 chữ số lẻ (FR-011).
func checkQty(q *big.Rat) error {
	if q == nil || q.Sign() <= 0 {
		return errors.New("số lượng phải lớn hơn 0")
	}
	if !new(big.Rat).Mul(q, new(big.Rat).SetInt(thousand)).IsInt() {
		return errors.New("số lượng tối đa 3 chữ số lẻ")
	}
	return nil
}

// errNoListPrice: hàng chưa có giá lẻ mà chưa nhập giá bán (tiêu chí 2.9).
var errNoListPrice = errors.New("chưa có giá lẻ, phải nhập giá bán")

// priceLine tính giá bán, giảm trên đơn giá, thành tiền của l (đã có Qty, ListPrice) từ giá bán nhập tay
// price, hoặc giảm đồng disc, hoặc giảm % pct (nhiều nhất một). Dùng chung cho hóa đơn và nháp.
func priceLine(l *Line, price, disc *int64, pct *big.Rat) error {
	set := 0
	for _, b := range []bool{price != nil, disc != nil, pct != nil} {
		if b {
			set++
		}
	}
	if set > 1 {
		return errors.New("chỉ nhập một trong giá bán, giảm đồng, giảm %")
	}
	l.DiscountPct, l.DiscountPerUnit = nil, 0
	switch {
	case price != nil:
		if *price < 0 {
			return errors.New("giá bán không được âm")
		}
		l.UnitPrice = *price
		if l.ListPrice != nil && *l.ListPrice > l.UnitPrice {
			l.DiscountPerUnit = *l.ListPrice - l.UnitPrice
		}
	case l.ListPrice == nil:
		return errNoListPrice
	case disc != nil:
		if *disc < 0 {
			return errors.New("giảm giá không được âm")
		}
		if *disc > *l.ListPrice {
			return fmt.Errorf("giảm %s lớn hơn giá lẻ %s", money.Format(*disc), money.Format(*l.ListPrice))
		}
		l.DiscountPerUnit = *disc
		l.UnitPrice = *l.ListPrice - l.DiscountPerUnit
	case pct != nil:
		if err := checkPct(pct); err != nil {
			return fmt.Errorf("giảm %s", err)
		}
		l.DiscountPct = new(big.Rat).Set(pct)
		l.DiscountPerUnit = money.Percent(*l.ListPrice, pct)
		l.UnitPrice = *l.ListPrice - l.DiscountPerUnit
	default:
		l.UnitPrice = *l.ListPrice
	}
	amount := new(big.Rat).Mul(l.Qty, new(big.Rat).SetInt64(l.UnitPrice))
	if amount.Cmp(maxAmountRat) > 0 {
		return errors.New("thành tiền quá lớn, kiểm lại số lượng, giá")
	}
	l.Amount = money.Round(amount)
	return nil
}

var hundred = big.NewRat(100, 1)

func checkPct(p *big.Rat) error {
	if p.Sign() < 0 || p.Cmp(hundred) > 0 {
		return errors.New("phần trăm phải từ 0 tới 100")
	}
	if _, exact := units.FormatDecimal(p); !exact {
		return errors.New("phần trăm phải là số thập phân")
	}
	return nil
}

// orderDiscount trả giảm đơn ra đồng và phần trăm (nếu nhập theo %).
func orderDiscount(in OrderInput, goods int64) (int64, *big.Rat, error) {
	switch {
	case in.OrderDisc != nil && in.OrderDiscPct != nil:
		return 0, nil, inputErr("Giảm đơn: chỉ nhập số tiền hoặc phần trăm")
	case in.OrderDisc != nil:
		if *in.OrderDisc < 0 {
			return 0, nil, inputErr("Giảm đơn không được âm")
		}
		if *in.OrderDisc > goods {
			return 0, nil, inputErr("Giảm đơn %s lớn hơn tiền hàng %s", money.Format(*in.OrderDisc), money.Format(goods))
		}
		return *in.OrderDisc, nil, nil
	case in.OrderDiscPct != nil:
		if err := checkPct(in.OrderDiscPct); err != nil {
			return 0, nil, inputErr("Giảm đơn: %s", err)
		}
		return money.Percent(goods, in.OrderDiscPct), new(big.Rat).Set(in.OrderDiscPct), nil
	}
	return 0, nil, nil
}

func insert(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, o *Order) (int64, error) {
	listID, err := pricing.RetailListID(ctx, tx)
	if err != nil {
		return 0, err
	}
	if o.priceListID != 0 {
		listID = o.priceListID
	}
	seller := actor.ID
	if o.SellerID != 0 { // hóa đơn phần: người lập đơn đặt
		seller = o.SellerID
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO sale_orders (code, created_at, seller_id, price_list_id, note, goods_total,
			discount_pct, discount_amount, charges_total, rounding_step, rounding_mode, rounding_adj, amount_due,
			paid_cash, paid_transfer, cash_given, change_given, customer_id, customer_code, customer_name, customer_phone,
			customer_address, contractor_id, entered_at, booking_id, part_no, bank_account_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24,
			$25, $26, $27)
		RETURNING id`,
		o.Code, now, seller, listID, o.Note, o.GoodsTotal, db.Dec(o.DiscountPct), o.DiscountAmount, o.ChargesTotal,
		o.RoundingStep, string(o.RoundingMode), o.RoundingAdj, o.AmountDue,
		o.PaidCash, o.PaidTransfer, o.CashGiven, o.ChangeGiven, o.CustomerID, snap(o.Customer, "code"), snap(o.Customer, "name"),
		snap(o.Customer, "phone"), snap(o.Customer, "address"), refPtr(o.Contractor), o.EnteredAt, nilIf0(o.bookingID), nilIf0(o.partNo), o.BankAccountID).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertLines(ctx, tx, actor.ID, id, nil, o.Lines); err != nil {
		return 0, err
	}
	for _, ch := range o.Charges {
		if _, err := tx.Exec(ctx, `INSERT INTO sale_charges (order_id, name, amount) VALUES ($1, $2, $3)`, id, ch.Name, ch.Amount); err != nil {
			return 0, err
		}
	}
	text := fmt.Sprintf("%s: %d dòng, khách cần trả %s, đã trả %s", o.Code, len(o.Lines), money.Format(o.AmountDue),
		money.Format(o.PaidCash+o.PaidTransfer))
	return id, audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.SaleOrder,
		EntityID: id, New: audit.Snapshot(text, map[string]any{
			"code": o.Code, "lines": len(o.Lines), "goods_total": o.GoodsTotal, "discount_amount": o.DiscountAmount,
			"charges_total": o.ChargesTotal, "rounding_adj": o.RoundingAdj, "amount_due": o.AmountDue,
			"paid_cash": o.PaidCash, "paid_transfer": o.PaidTransfer, "cash_given": o.CashGiven, "change_given": o.ChangeGiven,
		})})
}

func nilIf0(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

// insertLines ghi các dòng vào đơn orderID; returnID khác nil là hàng mới của phiếu đổi trả đó (FR-042). Mỗi dòng
// trừ kho, ghi giá vốn lúc xuất (specs/006-nhap-hang câu chuyện 2; sale_lines không sửa được nên giá vốn tính trước).
func insertLines(ctx context.Context, tx pgx.Tx, actor, orderID int64, returnID *int64, lines []Line) error {
	costs, err := lockLines(ctx, tx, lines)
	if err != nil {
		return err
	}
	for i, l := range lines {
		var unitID *int64
		var bigSide *string
		if l.UnitID != 0 {
			unitID = &l.UnitID
			s := string(l.UnitBigSide)
			bigSide = &s
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO sale_lines (order_id, return_id, position, product_id, product_unit_id,
				product_code, product_name, unit_name, unit_big_side, unit_factor, qty, list_price, floor_price, unit_price,
				discount_pct, discount_per_unit, amount, order_discount_share, below_floor, note, booking_line_id, cost)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22) RETURNING id`,
			orderID, returnID, l.Position, l.ProductID, unitID, l.ProductCode, l.ProductName, l.UnitName, bigSide,
			db.Dec(l.UnitFactor), db.Dec(l.Qty), l.ListPrice, l.FloorPrice, l.UnitPrice, db.Dec(l.DiscountPct),
			l.DiscountPerUnit, l.Amount, l.OrderDiscountShare, l.BelowFloor, l.Note, l.bookingLineID, costs[i]).Scan(&id); err != nil {
			return err
		}
		if err := stockOut(ctx, tx, actor, id, l); err != nil {
			return err
		}
		if err := insertPieces(ctx, tx, "sale_line_id", id, l.Pieces); err != nil {
			return err
		}
	}
	return nil
}

// Nguồn hóa đơn (sale_orders.source).
const (
	SourceApp      = "app"
	SourceKiotViet = "kiotviet"
)

// ErrNotFound: không có đơn này.
var ErrNotFound = errors.New("không có đơn này")

// Get đọc một hóa đơn đúng như lúc lập (dòng theo thứ tự, thu khác).
func Get(ctx context.Context, c db.Conn, id int64) (*Order, error) {
	o := &Order{ID: id}
	var disc db.Decimal
	var mode string
	var cc, cn, cp, ca, tc, tn *string
	var thau *int64
	err := c.QueryRow(ctx, `SELECT o.code, o.created_at, coalesce(o.seller_id, 0), coalesce(u.username, o.seller_name, ''), o.customer_id, coalesce(l.code, ''), o.note,
			o.goods_total, o.discount_pct, o.discount_amount, o.charges_total, o.rounding_step, o.rounding_mode,
			o.rounding_adj, o.amount_due, o.paid_cash, o.paid_transfer, o.cash_given, o.change_given, b.debt, o.status,
			o.cancelled_at, COALESCE(cu.username, ''), COALESCE(o.cancel_reason, ''), COALESCE(o.cancel_refund, 0),
			COALESCE(o.cancel_refund_method, ''), (SELECT d.id FROM sale_drafts d WHERE d.order_id = o.id),
			o.customer_code, o.customer_name, o.customer_phone, o.customer_address, o.contractor_id, t.code, t.name, o.entered_at,
			o.booking_id IS NOT NULL, o.bank_account_id, o.source, coalesce(o.price_list_name, ''), coalesce(o.edited_from_id, 0),
			coalesce(ef.code, ''), coalesce((SELECT e.code FROM sale_orders e WHERE e.edited_from_id = o.id ORDER BY e.id LIMIT 1), '')
		FROM sale_orders o LEFT JOIN users u ON u.id = o.seller_id LEFT JOIN price_lists l ON l.id = o.price_list_id
			LEFT JOIN sale_orders ef ON ef.id = o.edited_from_id
			JOIN sale_order_balances b ON b.order_id = o.id LEFT JOIN users cu ON cu.id = o.cancelled_by
			LEFT JOIN customers t ON t.id = o.contractor_id
		WHERE o.id = $1`, id).Scan(&o.Code, &o.CreatedAt, &o.SellerID, &o.Seller, &o.CustomerID, &o.PriceList, &o.Note,
		&o.GoodsTotal, &disc, &o.DiscountAmount, &o.ChargesTotal, &o.RoundingStep, &mode, &o.RoundingAdj, &o.AmountDue,
		&o.PaidCash, &o.PaidTransfer, &o.CashGiven, &o.ChangeGiven, &o.Debt, &o.Status,
		&o.CancelledAt, &o.CancelledByName, &o.CancelReason, &o.CancelRefund, &o.CancelRefundMethod, &o.DraftID,
		&cc, &cn, &cp, &ca, &thau, &tc, &tn, &o.EnteredAt, &o.Part, &o.BankAccountID, &o.Source, &o.PriceListName,
		&o.EditedFromID, &o.EditedFromCode, &o.EditedToCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if o.CustomerID != nil {
		o.Customer = &customers.Ref{ID: *o.CustomerID, Code: *cc, Name: *cn, Phone: *cp, Address: *ca}
	}
	if thau != nil {
		o.Contractor = &customers.Ref{ID: *thau, Code: *tc, Name: *tn}
	}
	o.DiscountPct, o.RoundingMode = disc.Rat, money.Mode(mode)
	if o.Lines, err = readLines(ctx, c, "order_id = $1 AND return_id IS NULL", id); err != nil {
		return nil, err
	}
	charges, err := c.Query(ctx, `SELECT name, amount FROM sale_charges WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer charges.Close()
	for charges.Next() {
		var ch Charge
		if err := charges.Scan(&ch.Name, &ch.Amount); err != nil {
			return nil, err
		}
		o.Charges = append(o.Charges, ch)
	}
	if err := charges.Err(); err != nil {
		return nil, err
	}
	charges.Close()
	if o.Receipts, err = receipts(ctx, c, id); err != nil {
		return nil, err
	}
	if o.Refundable, err = refundable(ctx, c, id); err != nil {
		return nil, err
	}
	if err := loadHistory(ctx, c, o); err != nil {
		return nil, err
	}
	if o.Delivery, err = delivery.InfoFor(ctx, c, id); err != nil {
		return nil, err
	}
	return o, nil
}

// readLines đọc các dòng thỏa cond (tham số $1 = arg) theo thứ tự, cùng số đã trả của từng dòng.
func readLines(ctx context.Context, c db.Conn, cond string, arg int64) ([]Line, error) {
	rows, err := c.Query(ctx, `SELECT id, position, product_id, COALESCE(product_unit_id, 0), product_code, product_name,
			unit_name, COALESCE(unit_big_side, ''), unit_factor, qty, list_price, floor_price, unit_price, discount_pct,
			discount_per_unit, amount, order_discount_share, below_floor, note,
			(SELECT COALESCE(sum(r.qty), 0) FROM return_lines r WHERE r.sale_line_id = sale_lines.id)
		FROM sale_lines WHERE `+cond+` ORDER BY return_id NULLS FIRST, position`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Line
	for rows.Next() {
		var l Line
		var bigSide string
		var factor, qty, pct, returned db.Decimal
		if err := rows.Scan(&l.ID, &l.Position, &l.ProductID, &l.UnitID, &l.ProductCode, &l.ProductName, &l.UnitName,
			&bigSide, &factor, &qty, &l.ListPrice, &l.FloorPrice, &l.UnitPrice, &pct, &l.DiscountPerUnit, &l.Amount,
			&l.OrderDiscountShare, &l.BelowFloor, &l.Note, &returned); err != nil {
			return nil, err
		}
		l.UnitBigSide, l.UnitFactor, l.Qty, l.DiscountPct, l.ReturnedQty = units.BigSide(bigSide), factor.Rat, qty.Rat, pct.Rat, returned.Rat
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ids := make([]int64, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	pieces, err := loadPieces(ctx, c, "sale_line_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Pieces = pieces[out[i].ID]
	}
	return out, nil
}

// refundSQL: tiền phải hoàn khi hủy đơn $1 (xem Order.Refundable).
const refundSQL = `SELECT CASE WHEN o.source = 'kiotviet' THEN 0 ELSE o.paid_cash + o.paid_transfer END + b.receipts_total
	FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id WHERE o.id = $1`

func refundable(ctx context.Context, c db.Conn, id int64) (int64, error) {
	var v int64
	err := c.QueryRow(ctx, refundSQL, id).Scan(&v)
	return v, err
}
