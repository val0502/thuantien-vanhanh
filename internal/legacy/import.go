package legacy

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/inventory"
	"thuantien/internal/money"
	"thuantien/internal/units"
)

// Result là kết quả một lần nhập. Errors khác rỗng: không ghi gì (ImportID 0).
type Result struct {
	ImportID                 int64
	Added, Same, Diff        int
	Expenses, Returns, Costs int
	CostsKept                []string // mã hàng đã có giá vốn: giữ, không ghi đè (T8)
	Errors                   []error
}

// CancelReason: lý do hủy ghi trên hóa đơn cũ đã hủy.
const CancelReason = "Hủy trên KiotViet"

// HDO thật: HDO + số + "_" + số (bán khi mất mạng, file 30/12).
var codeRe = regexp.MustCompile(`^(HD[0-9]{6,}|HDO[0-9]{6,}(_[0-9]+)?)(\.[0-9]{2})?$`)

// product là hàng của một dòng sau khi tra mã.
type product struct {
	id         int64
	code, name string
	unitID     int64 // product_units.id; 0 = đơn vị cơ bản
	unitName   string
	bigSide    string
	factor     *big.Rat
}

type lineRef struct {
	product
	base *big.Rat // số quy về đơn vị cơ bản
}

type existing struct {
	id        int64
	cancelled bool
	paid      int64
	lines     string
}

// Import nhập f (câu chuyện 2, 3; T9): kiểm hết rồi ghi trong một giao dịch; có lỗi thì không ghi gì. Hai người
// nhập cùng lúc thì người sau chờ. Chỉ chủ (quyền Sửa thiết lập).
func Import(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, fileName string, f *File) (*Result, error) {
	if err := auth.Require(actor, auth.PermAdmin, "nhập hóa đơn cũ KiotViet"); err != nil {
		return nil, err
	}
	var res *Result
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('legacy_import'))`); err != nil {
			return err
		}
		im := &importer{tx: tx, actor: actor, now: now, f: f, res: &Result{}}
		if err := im.check(ctx); err != nil {
			return err
		}
		if len(im.errs) > 0 {
			sortErrors(im.errs)
			res = &Result{Errors: im.errs}
			return nil
		}
		if err := im.write(ctx, fileName); err != nil {
			return err
		}
		res = im.res
		return nil
	})
	return res, err
}

type importer struct {
	tx    pgx.Tx
	actor *auth.User
	now   time.Time
	f     *File
	res   *Result
	errs  []error

	customers map[string]int64
	lines     map[*Line]lineRef
	products  map[string]int64 // mã hàng (trang trả hàng, giá vốn) → id
	old       map[string]existing
	counted   map[int64]time.Time // hàng → giờ kiểm kê đầu tiên (câu chuyện 3)
}

func (im *importer) fail(sheet string, row int, format string, args ...any) {
	im.errs = append(im.errs, &RowError{Sheet: sheet, Row: row, Msg: fmt.Sprintf(format, args...)})
}

func sortErrors(errs []error) {
	sort.SliceStable(errs, func(i, j int) bool {
		a, b := errs[i].(*RowError), errs[j].(*RowError)
		if a.Sheet != b.Sheet {
			return sheetOrder[a.Sheet] < sheetOrder[b.Sheet]
		}
		return a.Row < b.Row
	})
}

// check tra mã khách, mã hàng, đơn vị, Sửa từ, ngày chốt; đọc các đơn đã nhập.
func (im *importer) check(ctx context.Context) error {
	cut, err := Cutover(ctx, im.tx)
	if err != nil {
		return err
	}
	var custCodes, prodCodes, orderCodes []string
	for _, o := range im.f.Orders {
		custCodes = append(custCodes, o.CustomerCode)
		orderCodes = append(orderCodes, o.Code, o.EditedFrom)
		for _, l := range o.Lines {
			prodCodes = append(prodCodes, l.ProductCode)
		}
	}
	for _, r := range im.f.Returns {
		custCodes = append(custCodes, r.CustomerCode)
		prodCodes = append(prodCodes, r.ProductCode)
	}
	for _, c := range im.f.Costs {
		prodCodes = append(prodCodes, c.ProductCode)
	}
	if im.customers, err = im.loadCustomers(ctx, custCodes); err != nil {
		return err
	}
	codes, err := im.loadProducts(ctx, prodCodes)
	if err != nil {
		return err
	}
	if im.old, err = im.loadOrders(ctx, orderCodes); err != nil {
		return err
	}
	inFile := map[string]bool{}
	for _, o := range im.f.Orders {
		inFile[o.Code] = true
	}
	im.lines = map[*Line]lineRef{}
	im.products = map[string]int64{}
	for i := range im.f.Orders {
		o := &im.f.Orders[i]
		if !codeRe.MatchString(o.Code) {
			im.fail(SheetOrders, o.Row, "mã hóa đơn %q không phải mã KiotViet (HD…, HDO…)", o.Code)
		}
		if o.CustomerCode != "" && im.customers[o.CustomerCode] == 0 {
			im.fail(SheetOrders, o.Row, "không có mã khách %s", o.CustomerCode)
		}
		if !cut.IsZero() && !o.At.Before(cut) {
			im.fail(SheetOrders, o.Row, "thời gian %s từ ngày chốt %s trở đi (đơn từ ngày chốt nhập trên hệ thống mới)",
				o.At.In(VN).Format("02/01/2006 15:04"), dayText(cut))
		}
		if o.EditedFrom != "" && !inFile[o.EditedFrom] {
			if _, ok := im.old[o.EditedFrom]; !ok {
				im.fail(SheetOrders, o.Row, "Sửa từ %s: không có hóa đơn này", o.EditedFrom)
			}
		}
		if o.EditedFrom == o.Code && o.Code != "" {
			im.fail(SheetOrders, o.Row, "Sửa từ chính nó")
		}
		if o.Discount > o.GoodsTotal {
			im.fail(SheetOrders, o.Row, "Giảm giá %s lớn hơn Tổng tiền hàng %s", money.Format(o.Discount), money.Format(o.GoodsTotal))
		}
		for j := range o.Lines {
			l := &o.Lines[j]
			p, ok := im.resolve(codes, l.ProductCode, l.Unit, SheetLines, l.Row)
			if !ok {
				continue
			}
			im.lines[l] = lineRef{product: p, base: units.ToBase(l.Qty, p.bigSide, p.factor)}
		}
	}
	if im.counted, err = im.firstCounts(ctx); err != nil {
		return err
	}
	for _, r := range im.f.Returns {
		if r.CustomerCode != "" && im.customers[r.CustomerCode] == 0 {
			im.fail(SheetReturns, r.Row, "không có mã khách %s", r.CustomerCode)
		}
		if p, ok := im.resolve(codes, r.ProductCode, r.Unit, SheetReturns, r.Row); ok {
			im.products[r.ProductCode] = p.id
		}
	}
	for _, c := range im.f.Costs {
		p, ok := im.resolve(codes, c.ProductCode, "", SheetCosts, c.Row)
		if !ok {
			continue
		}
		var processed bool
		if err := im.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_recipes WHERE product_id = $1)`, p.id).Scan(&processed); err != nil {
			return err
		}
		if processed {
			im.fail(SheetCosts, c.Row, "%s là hàng chế biến: giá vốn theo nguyên liệu", p.code)
			continue
		}
		im.products[c.ProductCode] = p.id
	}
	return nil
}

// firstCounts đọc giờ kiểm kê đầu tiên của các hàng có trong dòng hàng: giờ ghi số đếm của dòng phiếu kiểm (kể cả
// đếm khớp, phiếu chưa duyệt: duyệt cộng đếm − tồn máy lúc đếm, nên bán sau giờ đếm trừ ngay vẫn đúng).
func (im *importer) firstCounts(ctx context.Context) (map[int64]time.Time, error) {
	var ids []int64
	for _, r := range im.lines {
		ids = append(ids, r.id)
	}
	// Hàng chế biến không có tồn riêng (inventory.ErrProcessed): giờ kiểm là giờ kiểm nguyên liệu.
	rows, err := im.tx.Query(ctx, `SELECT p.id, min(coalesce(l.counted_at, c.sent_at, c.created_at))
		FROM unnest($1::bigint[]) AS p(id) LEFT JOIN product_recipes r ON r.product_id = p.id
		JOIN stock_count_lines l ON l.product_id = coalesce(r.material_id, p.id) JOIN stock_counts c ON c.id = l.count_id
		WHERE l.qty IS NOT NULL GROUP BY p.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// deducts: dòng của đơn hoàn thành, thời gian sau lần kiểm kê đầu tiên của hàng thì trừ tồn (3.2, 3.3).
func (im *importer) deducts(o *Order, r lineRef) bool {
	at, ok := im.counted[r.id]
	return ok && !o.Cancelled && o.At.After(at)
}

func (im *importer) loadCustomers(ctx context.Context, codes []string) (map[string]int64, error) {
	out := map[string]int64{}
	rows, err := im.tx.Query(ctx, `SELECT code, id FROM customers WHERE code = ANY($1)`, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var id int64
		if err := rows.Scan(&code, &id); err != nil {
			return nil, err
		}
		out[code] = id
	}
	return out, rows.Err()
}

// codeHit: một mã tra ra hàng (và đơn vị nếu là mã cũ của đơn vị).
type codeHit struct {
	product
	units map[string]product // tên đơn vị → đơn vị của hàng (kể cả đơn vị cơ bản)
}

// loadProducts tra các mã: mã hiện tại, mã cũ, mã cũ của đơn vị (product_codes), hàng chưa xóa (kể cả ngừng bán).
func (im *importer) loadProducts(ctx context.Context, codes []string) (map[string]*codeHit, error) {
	up := make([]string, len(codes))
	for i, c := range codes {
		up[i] = strings.ToUpper(strings.TrimSpace(c))
	}
	rows, err := im.tx.Query(ctx, `SELECT pc.code, p.id, p.code, p.name, bu.name, coalesce(pc.product_unit_id, 0)
		FROM product_codes pc JOIN products p ON p.id = pc.product_id JOIN units bu ON bu.id = p.base_unit_id
		WHERE pc.code = ANY($1) AND pc.released_at IS NULL AND p.deleted_at IS NULL`, up)
	if err != nil {
		return nil, err
	}
	out := map[string]*codeHit{}
	unitOf := map[string]int64{}
	var ids []int64
	for rows.Next() {
		h := &codeHit{}
		var code string
		var unit int64
		if err := rows.Scan(&code, &h.id, &h.code, &h.name, &h.unitName, &unit); err != nil {
			rows.Close()
			return nil, err
		}
		out[code] = h
		unitOf[code] = unit
		ids = append(ids, h.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Đơn vị của các hàng đã tra.
	byProduct := map[int64]map[string]product{}
	urows, err := im.tx.Query(ctx, `SELECT pu.product_id, pu.id, u.name, pu.big_side, pu.factor FROM product_units pu
		JOIN units u ON u.id = pu.unit_id WHERE pu.product_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer urows.Close()
	for urows.Next() {
		var pid int64
		var p product
		var f db.Decimal
		if err := urows.Scan(&pid, &p.unitID, &p.unitName, &p.bigSide, &f); err != nil {
			return nil, err
		}
		p.factor = f.Rat
		if byProduct[pid] == nil {
			byProduct[pid] = map[string]product{}
		}
		byProduct[pid][strings.ToLower(p.unitName)] = p
	}
	if err := urows.Err(); err != nil {
		return nil, err
	}
	for code, h := range out {
		us := map[string]product{strings.ToLower(h.unitName): {unitName: h.unitName}} // đơn vị cơ bản: unitID 0
		for k, v := range byProduct[h.id] {
			us[k] = v
		}
		h.units = us
		if u := unitOf[code]; u != 0 {
			for _, v := range byProduct[h.id] {
				if v.unitID == u {
					h.unitID, h.unitName, h.bigSide, h.factor = v.unitID, v.unitName, v.bigSide, v.factor
				}
			}
		}
	}
	return out, nil
}

// resolve tìm hàng và đơn vị của một dòng: ĐVT trống thì theo mã (đơn vị của mã cũ, hoặc đơn vị cơ bản).
func (im *importer) resolve(codes map[string]*codeHit, code, unit, sheet string, row int) (product, bool) {
	h := codes[strings.ToUpper(strings.TrimSpace(code))]
	if h == nil {
		im.fail(sheet, row, "không có mã hàng %q", code)
		return product{}, false
	}
	if unit == "" {
		return h.product, true
	}
	u, ok := h.units[strings.ToLower(unit)]
	if !ok {
		im.fail(sheet, row, "hàng %s không có đơn vị %q", h.code, unit)
		return product{}, false
	}
	p := h.product
	p.unitID, p.unitName, p.bigSide, p.factor = u.unitID, u.unitName, u.bigSide, u.factor
	return p, true
}

// loadOrders đọc các hóa đơn cũ đã nhập có mã trong codes (so lần nhập lại, T9; Sửa từ).
func (im *importer) loadOrders(ctx context.Context, codes []string) (map[string]existing, error) {
	rows, err := im.tx.Query(ctx, `SELECT o.code, o.id, o.status = 'cancelled', o.paid_cash + o.paid_transfer,
		coalesce((SELECT string_agg(l.product_code||' '||l.unit_name||' '||trim_scale(l.qty)::text||' '||l.amount, ', ' ORDER BY l.position)
			FROM sale_lines l WHERE l.order_id = o.id), '')
		FROM sale_orders o WHERE o.source = 'kiotviet' AND o.code = ANY($1)`, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]existing{}
	for rows.Next() {
		var code string
		var e existing
		if err := rows.Scan(&code, &e.id, &e.cancelled, &e.paid, &e.lines); err != nil {
			return nil, err
		}
		out[code] = e
	}
	return out, rows.Err()
}

func (im *importer) lineText(o *Order) string {
	parts := make([]string, len(o.Lines))
	for i := range o.Lines {
		l := &o.Lines[i]
		r := im.lines[l]
		parts[i] = fmt.Sprintf("%s %s %s %d", r.code, r.unitName, qtyText(l.Qty), l.Amount)
	}
	return strings.Join(parts, ", ")
}

func statusText(cancelled bool) string {
	if cancelled {
		return StatusCancelled
	}
	return StatusDone
}

// write ghi lần nhập: đơn mới (gốc trước đơn sửa), lệch của đơn đã có.
func (im *importer) write(ctx context.Context, fileName string) error {
	if err := im.tx.QueryRow(ctx, `INSERT INTO legacy_imports (created_at, created_by, file_name) VALUES ($1, $2, $3) RETURNING id`,
		im.now, im.actor.ID, fileName).Scan(&im.res.ImportID); err != nil {
		return err
	}
	// Giá vốn đầu kỳ trước đơn: dòng hóa đơn cũ cùng file lấy giá vốn này (T12).
	if err := im.writeCosts(ctx); err != nil {
		return err
	}
	if err := im.writeExpenses(ctx); err != nil {
		return err
	}
	if err := im.writeReturns(ctx); err != nil {
		return err
	}
	ids := map[string]int64{}
	for code, e := range im.old {
		ids[code] = e.id
	}
	pending := make([]*Order, 0, len(im.f.Orders))
	for i := range im.f.Orders {
		o := &im.f.Orders[i]
		if e, ok := im.old[o.Code]; ok {
			if err := im.compare(ctx, o, e); err != nil {
				return err
			}
			continue
		}
		pending = append(pending, o)
	}
	for len(pending) > 0 {
		var next []*Order
		for _, o := range pending {
			if o.EditedFrom != "" && ids[o.EditedFrom] == 0 {
				next = append(next, o)
				continue
			}
			id, err := im.insert(ctx, o, ids[o.EditedFrom])
			if err != nil {
				return fmt.Errorf("ghi %s: %w", o.Code, err)
			}
			ids[o.Code] = id
			im.res.Added++
		}
		if len(next) == len(pending) {
			return fmt.Errorf("hóa đơn sửa từ nhau thành vòng: %s", next[0].Code)
		}
		pending = next
	}
	_, err := im.tx.Exec(ctx, `UPDATE legacy_imports SET orders_added = $2, orders_same = $3, orders_diff = $4,
		expenses_added = $5, returns_added = $6, costs_set = $7 WHERE id = $1`, im.res.ImportID, im.res.Added, im.res.Same,
		im.res.Diff, im.res.Expenses, im.res.Returns, im.res.Costs)
	return err
}

// writeCosts đặt giá vốn bình quân cho món chưa có giá vốn (T8); món đã có thì giữ, ghi vào CostsKept.
func (im *importer) writeCosts(ctx context.Context) error {
	for _, c := range im.f.Costs {
		id := im.products[c.ProductCode]
		tag, err := im.tx.Exec(ctx, `INSERT INTO product_stock (product_id, qty, avg_cost) VALUES ($1, 0, $2)
			ON CONFLICT (product_id) DO UPDATE SET avg_cost = EXCLUDED.avg_cost WHERE product_stock.avg_cost IS NULL`, id, c.Cost)
		if err != nil {
			return fmt.Errorf("giá vốn %s: %w", c.ProductCode, err)
		}
		if tag.RowsAffected() == 0 {
			im.res.CostsKept = append(im.res.CostsKept, c.ProductCode)
			continue
		}
		im.res.Costs++
	}
	return nil
}

// writeExpenses thêm phiếu chi cũ (T6), bỏ qua mã đã có.
func (im *importer) writeExpenses(ctx context.Context) error {
	for _, x := range im.f.Expenses {
		tag, err := im.tx.Exec(ctx, `INSERT INTO legacy_expenses (code, at, category, amount, note, import_id) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (code) DO NOTHING`, x.Code, x.At, x.Category, x.Amount, x.Note, im.res.ImportID)
		if err != nil {
			return fmt.Errorf("phiếu chi %s: %w", x.Code, err)
		}
		im.res.Expenses += int(tag.RowsAffected())
	}
	return nil
}

// writeReturns thêm phiếu trả hàng cũ (T6) làm lịch sử: không đổi tồn, quỹ, nợ. Một mã phiếu nhiều dòng: chỉ thêm
// khi mã chưa có trong cơ sở dữ liệu.
func (im *importer) writeReturns(ctx context.Context) error {
	skip := map[string]bool{}
	for _, r := range im.f.Returns {
		if _, seen := skip[r.Code]; !seen {
			var exists bool
			if err := im.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM legacy_returns WHERE code = $1)`, r.Code).Scan(&exists); err != nil {
				return err
			}
			skip[r.Code] = exists
			if !exists {
				im.res.Returns++
			}
		}
		if skip[r.Code] {
			continue
		}
		var cust *int64
		if id := im.customers[r.CustomerCode]; id != 0 {
			cust = &id
		}
		if _, err := im.tx.Exec(ctx, `INSERT INTO legacy_returns (code, at, customer_id, product_code, unit_name, qty, amount, import_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, r.Code, r.At, cust, r.ProductCode, r.Unit, db.Dec(r.Qty), r.Amount, im.res.ImportID); err != nil {
			return fmt.Errorf("trả hàng %s: %w", r.Code, err)
		}
	}
	return nil
}

func (im *importer) compare(ctx context.Context, o *Order, e existing) error {
	type diff struct{ what, old, new string }
	var ds []diff
	if o.Cancelled != e.cancelled {
		ds = append(ds, diff{"status", statusText(e.cancelled), statusText(o.Cancelled)})
	}
	if paid := o.Cash + o.Transfer; paid != e.paid {
		ds = append(ds, diff{"paid", "đã trả " + money.Format(e.paid), "đã trả " + money.Format(paid)})
	}
	if lt := im.lineText(o); lt != e.lines {
		ds = append(ds, diff{"lines", e.lines, lt})
	}
	if len(ds) == 0 {
		im.res.Same++
		return nil
	}
	im.res.Diff++
	for _, x := range ds {
		if _, err := im.tx.Exec(ctx, `INSERT INTO legacy_diffs (import_id, order_id, what, old_value, new_value) VALUES ($1, $2, $3, $4, $5)`,
			im.res.ImportID, e.id, x.what, x.old, x.new); err != nil {
			return err
		}
	}
	return nil
}

func nilText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// insert ghi một hóa đơn cũ mới, dòng, thu khác.
func (im *importer) insert(ctx context.Context, o *Order, editedFrom int64) (int64, error) {
	var custID *int64
	var cc, cn, cp, ca *string
	if o.CustomerCode != "" {
		var id int64
		var code, name, phone, addr string
		if err := im.tx.QueryRow(ctx, `SELECT id, code, name, phone, address FROM customers WHERE id = $1`,
			im.customers[o.CustomerCode]).Scan(&id, &code, &name, &phone, &addr); err != nil {
			return 0, err
		}
		custID, cc, cn, cp, ca = &id, &code, &name, &phone, &addr
	}
	var cancelledAt *time.Time
	var cancelledBy *int64
	var reason *string
	var refund *int64
	status := "completed"
	if o.Cancelled {
		status = "cancelled"
		at, by, r, zero := o.At, im.actor.ID, CancelReason, int64(0)
		cancelledAt, cancelledBy, reason, refund = &at, &by, &r, &zero
	}
	var edited *int64
	if editedFrom != 0 {
		edited = &editedFrom
	}
	adj := o.Due - (o.GoodsTotal - o.Discount + o.Charges)
	var id int64
	if err := im.tx.QueryRow(ctx, `INSERT INTO sale_orders (code, source, created_at, seller_name, price_list_name, note,
			goods_total, discount_amount, charges_total, rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash,
			paid_transfer, cash_given, customer_id, customer_code, customer_name, customer_phone, customer_address, status,
			cancelled_at, cancelled_by, cancel_reason, cancel_refund, edited_from_id, legacy_import_id)
		VALUES ($1, 'kiotviet', $2, $3, $4, $5, $6, $7, $8, 1, 'nearest', $9, $10, $11, $12, $11, $13, $14, $15, $16, $17, $18,
			$19, $20, $21, $22, $23, $24) RETURNING id`,
		o.Code, o.At, nilText(o.Seller), nilText(o.PriceList), o.Note, o.GoodsTotal, o.Discount, o.Charges, adj, o.Due,
		o.Cash, o.Transfer, custID, cc, cn, cp, ca, status, cancelledAt, cancelledBy, reason, refund, edited,
		im.res.ImportID).Scan(&id); err != nil {
		return 0, err
	}
	amounts := make([]int64, len(o.Lines))
	for i, l := range o.Lines {
		amounts[i] = l.Amount
	}
	shares, err := money.Allocate(o.Discount, amounts)
	if err != nil {
		return 0, err
	}
	var lock []int64
	for i := range o.Lines {
		if r := im.lines[&o.Lines[i]]; im.deducts(o, r) {
			lock = append(lock, r.id)
		}
	}
	if len(lock) > 0 {
		if err := inventory.Lock(ctx, im.tx, lock); err != nil {
			return 0, err
		}
	}
	for i := range o.Lines {
		l := &o.Lines[i]
		r := im.lines[l]
		cost, err := inventory.CostOf(ctx, im.tx, r.id, r.base)
		if err != nil {
			return 0, err
		}
		var costV *int64
		if cost != nil {
			v := money.Round(cost)
			costV = &v
		}
		var unitID *int64
		var bigSide *string
		if r.unitID != 0 {
			unitID, bigSide = &r.unitID, &r.bigSide
		}
		var lineID int64
		if err := im.tx.QueryRow(ctx, `INSERT INTO sale_lines (order_id, position, product_id, product_unit_id, product_code,
				product_name, unit_name, unit_big_side, unit_factor, qty, unit_price, discount_per_unit, amount,
				order_discount_share, note, cost)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id`,
			id, i+1, r.id, unitID, r.code, r.name, r.unitName, bigSide, db.Dec(r.factor), db.Dec(l.Qty), l.UnitPrice,
			l.Discount, l.Amount, shares[i], l.Note, costV).Scan(&lineID); err != nil {
			return 0, err
		}
		if im.deducts(o, r) {
			if _, err := inventory.Apply(ctx, im.tx, im.actor.ID, []inventory.Move{{ProductID: r.id, Kind: inventory.KindSale,
				Qty: new(big.Rat).Neg(r.base), SaleLineID: lineID}}); err != nil {
				return 0, err
			}
		}
	}
	if o.Charges > 0 {
		if _, err := im.tx.Exec(ctx, `INSERT INTO sale_charges (order_id, name, amount) VALUES ($1, 'Thu khác', $2)`, id, o.Charges); err != nil {
			return 0, err
		}
	}
	return id, nil
}
