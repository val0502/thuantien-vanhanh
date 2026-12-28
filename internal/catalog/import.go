package catalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/pricing"
)

// Kind là việc sẽ làm với một hàng khi nhập.
type Kind string

const (
	KindAdd       Kind = "add"
	KindUpdate    Kind = "update"
	KindUnchanged Kind = "unchanged"
	KindError     Kind = "error"
)

// ImportItem là một hàng trong lần nhập.
type ImportItem struct {
	Input    ProductInput
	Existing *Product
	Kind     Kind
	Changes  []FieldChange
	Errors   []string
}

// NameUse là một tên sẽ tạo mới và số hàng dùng tên đó (tiêu chí 2.9).
type NameUse struct {
	Name  string
	Count int
}

// NewNames là các tên sẽ tạo mới khi xác nhận nhập.
type NewNames struct {
	Categories []NameUse // đường dẫn đầy đủ của từng nhóm (mọi cấp) chưa có
	Brands     []NameUse
	Units      []NameUse
	Attributes []NameUse
}

// ImportPlan là kết quả so file với danh mục đang có (FR-025, FR-026).
type ImportPlan struct {
	Items    []*ImportItem
	NewNames NewNames
}

// Count đếm số hàng theo việc.
func (p *ImportPlan) Count(k Kind) int {
	n := 0
	for _, it := range p.Items {
		if it.Kind == k {
			n++
		}
	}
	return n
}

// ErrHasErrors: còn dòng lỗi mà người nhập chưa chọn "bỏ qua các dòng lỗi" (tiêu chí 2.6).
var ErrHasErrors = errors.New("file còn dòng lỗi: sửa file hoặc chọn bỏ qua các dòng lỗi")

// ErrBatchClosed: lần nhập không còn chờ xác nhận.
var ErrBatchClosed = errors.New("lần nhập này không còn chờ xác nhận")

// PlanImport so các hàng (đã qua kiểm trong file, mã không trùng nhau) với danh mục đang có: thêm,
// sửa (từng trường), không đổi, hoặc lỗi cần danh mục mới thấy (quy tắc 5): mã trùng mã, mã cũ, mã
// vạch của hàng khác; nguyên liệu không có hoặc là hàng chế biến; nhóm cùng loại không khớp. Không
// ghi gì.
func PlanImport(ctx context.Context, c db.Conn, inputs []ProductInput) (*ImportPlan, error) {
	all, err := ListProducts(ctx, c)
	if err != nil {
		return nil, err
	}
	byCode := map[string]*Product{}
	for _, p := range all {
		byCode[p.Code] = p
	}
	codeOwner, err := liveCodes(ctx, c, `SELECT pc.code, p.code FROM product_codes pc JOIN products p ON p.id = pc.product_id
		WHERE pc.released_at IS NULL AND p.deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	barcodeOwner, err := liveCodes(ctx, c, `SELECT b.barcode, p.code FROM barcodes b JOIN products p ON p.id = b.product_id
		WHERE b.released_at IS NULL AND p.deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}

	plan := &ImportPlan{}
	inFile := map[string]*ImportItem{}
	for _, in := range inputs {
		if ex := byCode[in.Code]; ex != nil && len(in.Keep) > 0 {
			in = in.KeepFrom(ex.Input())
		}
		in.Keep = nil
		in.Normalize()
		it := &ImportItem{Input: in, Existing: byCode[in.Code]}
		plan.Items = append(plan.Items, it)
		inFile[in.Code] = it
		fail := func(format string, args ...any) { it.Errors = append(it.Errors, fmt.Sprintf(format, args...)) }
		check := func(owners map[string]string, what, code string) {
			if o, ok := owners[code]; ok && o != in.Code {
				fail("%s %s đã thuộc hàng %s", what, code, o)
			}
		}
		check(codeOwner, "mã", in.Code)
		for _, oc := range allOldCodes(in) {
			check(codeOwner, "mã", oc)
		}
		check(barcodeOwner, "mã vạch", in.Barcode)
		for _, u := range in.Units {
			check(barcodeOwner, "mã vạch", u.Barcode)
		}
		for _, e := range priceErrors(in, it.Existing) {
			fail("%s", e)
		}
	}

	// Trạng thái sau khi nhập: hàng trong file (không lỗi) thay bản đang có. Lặp tới khi không còn lỗi
	// mới, vì một hàng lỗi bị bỏ qua có thể làm hàng khác lỗi theo (vd nó là nguyên liệu).
	for {
		changed := false
		final := func(code string) (ProductInput, bool) {
			if it, ok := inFile[code]; ok && len(it.Errors) == 0 {
				return it.Input, true
			}
			if p, ok := byCode[code]; ok {
				return p.Input(), true
			}
			return ProductInput{}, false
		}
		// Tính lỗi của cả lượt trên cùng một trạng thái rồi mới ghi, để hai hàng làm nguyên liệu của
		// nhau cùng báo vòng.
		found := map[*ImportItem][]string{}
		for _, it := range plan.Items {
			if len(it.Errors) > 0 {
				continue
			}
			for _, m := range it.Input.Materials {
				if _, ok := final(m.Code); !ok {
					found[it] = append(found[it], fmt.Sprintf("nguyên liệu %s không có", m.Code))
				} else if path := materialPath(final, m.Code, it.Input.Code); path != nil {
					found[it] = append(found[it], fmt.Sprintf("nguyên liệu thành vòng: %s → %s", it.Input.Code, strings.Join(path, " → ")))
				}
			}
		}
		for it, errs := range found {
			it.Errors = append(it.Errors, errs...)
			changed = true
		}
		if familyErrors(plan, byCode, final) {
			changed = true
		}
		if !changed {
			break
		}
	}

	for _, it := range plan.Items {
		switch {
		case len(it.Errors) > 0:
			it.Kind = KindError
		case it.Existing == nil:
			it.Kind = KindAdd
		default:
			it.Changes = Diff(it.Existing.Input(), it.Input)
			if len(it.Changes) == 0 {
				it.Kind = KindUnchanged
			} else {
				it.Kind = KindUpdate
			}
		}
	}
	names, err := LoadNames(ctx, c)
	if err != nil {
		return nil, err
	}
	plan.NewNames = newNames(plan, names)
	return plan, nil
}

// priceErrors kiểm giá sau khi gộp với giá đang có (file chỉ có cột Giá lẻ vẫn phải ≥ giá sàn đang có).
func priceErrors(in ProductInput, existing *Product) []string {
	if in.Prices == nil {
		return nil
	}
	var cur Prices
	if existing != nil {
		cur = existing.Prices.current(existing.BaseUnit, in.BaseUnit)
	}
	var out []string
	check := func(unit string, o, n PriceCell) {
		m := in.Prices.merge(o, n)
		if err := pricing.Validate(unit, m.Price, m.Floor); err != nil {
			out = append(out, err.Error())
		}
	}
	check(in.BaseUnit, cur.Base, in.Prices.Base)
	for _, u := range in.Units {
		check(u.Unit, cur.Units[u.Unit], in.Prices.Units[u.Unit])
	}
	return out
}

// ChangesPrice: ghi mục này sẽ đổi giá (cần quyền edit_price; contracts/mau-nhap-gia.md).
func (it *ImportItem) ChangesPrice() bool {
	switch it.Kind {
	case KindAdd:
		p := it.Input.Prices
		if p == nil {
			return false
		}
		if p.AllowBelowFloor || p.Base.Price != nil || p.Base.Floor != nil {
			return true
		}
		for _, c := range p.Units {
			if c.Price != nil || c.Floor != nil {
				return true
			}
		}
	case KindUpdate:
		for _, ch := range it.Changes {
			if IsPriceField(ch.Field) {
				return true
			}
		}
	}
	return false
}

// PriceChanges: lần nhập có đổi giá.
func (p *ImportPlan) PriceChanges() bool {
	for _, it := range p.Items {
		if it.ChangesPrice() {
			return true
		}
	}
	return false
}

func liveCodes(ctx context.Context, c db.Conn, sql string) (map[string]string, error) {
	rows, err := c.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var code, owner string
		if err := rows.Scan(&code, &owner); err != nil {
			return nil, err
		}
		out[code] = owner
	}
	return out, rows.Err()
}

// familyErrors kiểm nhóm cùng loại theo trạng thái sau nhập: cùng tên, nhóm, thương hiệu; không trùng
// toàn bộ thuộc tính (FR-009, FR-011). Trả true nếu có lỗi mới.
func familyErrors(plan *ImportPlan, byCode map[string]*Product, final func(string) (ProductInput, bool)) bool {
	members := map[string][]string{}
	seen := map[string]bool{}
	add := func(code string) {
		if seen[code] {
			return
		}
		seen[code] = true
		if in, ok := final(code); ok && in.FamilyCode != "" {
			members[in.FamilyCode] = append(members[in.FamilyCode], code)
		}
	}
	for _, it := range plan.Items {
		add(it.Input.Code)
	}
	for code := range byCode {
		add(code)
	}
	items := map[string]*ImportItem{}
	for _, it := range plan.Items {
		items[it.Input.Code] = it
	}
	changed := false
	for fam, codes := range members {
		// Hàng không ghi trong lần nhập này (không có trong file, hoặc dòng lỗi) giữ nguyên: là mốc để so.
		// Hàng ghi được so sau; nhóm toàn hàng trong file thì lấy hàng đầu (theo mã) làm mốc.
		sort.SliceStable(codes, func(i, j int) bool {
			ci, cj := items[codes[i]], items[codes[j]]
			fi := ci == nil || len(ci.Errors) > 0
			fj := cj == nil || len(cj.Errors) > 0
			if fi != fj {
				return fi
			}
			return codes[i] < codes[j]
		})
		ref, _ := final(codes[0])
		sig := map[string]string{}
		for _, code := range codes {
			in, _ := final(code)
			it := items[code]
			if it == nil || len(it.Errors) > 0 {
				sig[AttrSignature(in.Attributes)] = code
				continue
			}
			if code != codes[0] && (!strings.EqualFold(in.Name, ref.Name) || !strings.EqualFold(in.CategoryPath, ref.CategoryPath) || !strings.EqualFold(in.Brand, ref.Brand)) {
				it.Errors = append(it.Errors, fmt.Sprintf("hàng cùng mã nhóm cùng loại %s khác tên, nhóm hoặc thương hiệu với hàng %s", fam, codes[0]))
				changed = true
				continue
			}
			s := AttrSignature(in.Attributes)
			if o, ok := sig[s]; ok && o != code {
				it.Errors = append(it.Errors, fmt.Sprintf("trùng toàn bộ thuộc tính với hàng %s trong nhóm cùng loại %s", o, fam))
				changed = true
				continue
			}
			sig[s] = code
		}
	}
	return changed
}

// newNames liệt kê tên chưa có mà các hàng (không lỗi) sẽ dùng, kèm số hàng.
func newNames(plan *ImportPlan, names *Names) NewNames {
	type counter struct {
		order []string
		shown map[string]string
		count map[string]int
	}
	newCounter := func() *counter { return &counter{shown: map[string]string{}, count: map[string]int{}} }
	cats, brands, unitsC, attrs := newCounter(), newCounter(), newCounter(), newCounter()
	use := func(c *counter, key, shown string, perProduct map[*counter]map[string]bool) {
		if perProduct[c] == nil {
			perProduct[c] = map[string]bool{}
		}
		if perProduct[c][key] {
			return
		}
		perProduct[c][key] = true
		if _, ok := c.shown[key]; !ok {
			c.shown[key] = shown
			c.order = append(c.order, key)
		}
		c.count[key]++
	}
	for _, it := range plan.Items {
		if it.Kind == KindError {
			continue
		}
		in := it.Input
		seen := map[*counter]map[string]bool{}
		if parts, err := SplitCategoryPath(in.CategoryPath); err == nil {
			for i := range parts {
				p := JoinCategoryPath(parts[:i+1])
				if !names.HasCategory(p) {
					use(cats, strings.ToLower(p), p, seen)
				}
			}
		}
		if in.Brand != "" && !names.HasBrand(in.Brand) {
			use(brands, strings.ToLower(in.Brand), in.Brand, seen)
		}
		for _, u := range append([]string{in.BaseUnit}, unitNames(in)...) {
			if u != "" && !names.HasUnit(u) {
				use(unitsC, u, u, seen)
			}
		}
		for _, a := range in.Attributes {
			if !names.HasAttribute(a.Name) {
				use(attrs, strings.ToLower(a.Name), a.Name, seen)
			}
		}
	}
	list := func(c *counter) []NameUse {
		out := make([]NameUse, 0, len(c.order))
		for _, k := range c.order {
			out = append(out, NameUse{Name: c.shown[k], Count: c.count[k]})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out
	}
	return NewNames{Categories: list(cats), Brands: list(brands), Units: list(unitsC), Attributes: list(attrs)}
}

func unitNames(in ProductInput) []string {
	out := make([]string, 0, len(in.Units))
	for _, u := range in.Units {
		out = append(out, u.Unit)
	}
	return out
}

// ImportOptions là lựa chọn khi xác nhận nhập.
type ImportOptions struct {
	// SkipErrors: người nhập chọn "bỏ qua các dòng lỗi".
	SkipErrors bool
	// FailAfter > 0: báo lỗi sau khi ghi đủ số hàng này. Chỉ dùng trong test (tiêu chí 2.7).
	FailAfter int
}

// ImportResult là kết quả một lần nhập.
type ImportResult struct {
	Added, Updated, Unchanged, Skipped int
}

// ApplyImport ghi một lần nhập trong MỘT giao dịch: lập lại kế hoạch ngay trong giao dịch (danh mục
// có thể đã đổi từ lúc xem trước), ghi hàng, nhật ký từng thay đổi, cập nhật lần nhập batchID. fileErrors
// là số hàng đã lỗi ở bước kiểm trong file (không có trong inputs). Lỗi giữa chừng: không ghi gì.
func ApplyImport(ctx context.Context, c db.Conn, op Op, batchID int64, inputs []ProductInput, fileErrors int, opts ImportOptions) (*ImportResult, error) {
	var res *ImportResult
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM import_batches WHERE id = $1 FOR UPDATE`, batchID).Scan(&status); err != nil {
			return fmt.Errorf("lần nhập %d: %w", batchID, err)
		}
		if status != "pending" {
			return fmt.Errorf("%w (%s)", ErrBatchClosed, map[string]string{"confirmed": "đã xác nhận", "cancelled": "đã hủy"}[status])
		}
		if err := LockForImport(ctx, tx); err != nil {
			return err
		}
		plan, err := PlanImport(ctx, tx, inputs)
		if err != nil {
			return err
		}
		errs := plan.Count(KindError)
		if (errs > 0 || fileErrors > 0) && !opts.SkipErrors {
			return ErrHasErrors
		}
		if plan.PriceChanges() {
			u, err := auth.UserByID(ctx, tx, op.ActorID)
			if err != nil {
				return err
			}
			if err := auth.Require(u, auth.PermEditPrice, "sửa giá (file có đổi giá)"); err != nil {
				return err
			}
		}
		res = &ImportResult{Unchanged: plan.Count(KindUnchanged), Skipped: errs + fileErrors}
		// Hàng không chế biến trước, để nguyên liệu có trước công thức.
		var todo []*ImportItem
		for _, it := range plan.Items {
			if it.Kind == KindAdd || it.Kind == KindUpdate {
				todo = append(todo, it)
			}
		}
		todo = materialsFirst(todo)
		bop := op
		bop.BatchID = &batchID
		for i, it := range todo {
			if opts.FailAfter > 0 && i == opts.FailAfter {
				return errors.New("lỗi giả lập giữa chừng (test)")
			}
			if _, err := SaveProduct(ctx, tx, bop, it.Input, it.Existing); err != nil {
				return err
			}
			if it.Kind == KindAdd {
				res.Added++
			} else {
				res.Updated++
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE import_batches SET status = 'confirmed', confirmed_at = now(), skip_error_rows = $2,
				added = $3, updated = $4, unchanged = $5, skipped = $6 WHERE id = $1`,
			batchID, opts.SkipErrors, res.Added, res.Updated, res.Unchanged, res.Skipped); err != nil {
			return err
		}
		summary := fmt.Sprintf("thêm %d, sửa %d, không đổi %d, bỏ qua %d", res.Added, res.Updated, res.Unchanged, res.Skipped)
		return bop.record(ctx, tx, audit.Entry{Action: audit.Import, EntityType: audit.ImportBatch, EntityID: batchID, New: audit.Text(summary)})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// LockForImport giữ bảng hàng tới hết giao dịch nhập: đọc vẫn được, mọi thao tác ghi khác (sửa, ngừng,
// xóa) chờ lần nhập xong, để lần nhập lập lại và ghi theo đúng danh mục đang có, không ghi vào hàng vừa
// bị xóa. Khóa cả bảng một lần (không khóa từng hàng) nên không kẹt chéo với sửa hàng. Gọi trước khi đọc
// dữ liệu hàng dùng để lập lần nhập; gọi lại trong cùng giao dịch không sao.
func LockForImport(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `LOCK TABLE products IN EXCLUSIVE MODE`)
	return err
}

// CreateBatch lưu file vừa tải lên thành một lần nhập chờ xác nhận. imageMap (JSON) là kết quả chép
// ảnh ở bước xem trước (link → ảnh trong kho hoặc lời báo lỗi), để xác nhận không phải tải lại.
func CreateBatch(ctx context.Context, c db.Conn, op Op, fileName string, content, imageMap []byte) (int64, error) {
	if len(imageMap) == 0 {
		imageMap = []byte("{}")
	}
	var id int64
	err := c.QueryRow(ctx, `INSERT INTO import_batches (created_by, file_name, file_content, image_map) VALUES ($1, $2, $3, $4) RETURNING id`,
		op.ActorID, fileName, content, string(imageMap)).Scan(&id)
	return id, err
}

// Batch là một lần nhập.
type Batch struct {
	ID       int64
	FileName string
	Content  []byte
	Status   string
	ImageMap []byte // JSON, xem CreateBatch
}

// GetBatch đọc một lần nhập.
func GetBatch(ctx context.Context, c db.Conn, id int64) (*Batch, error) {
	b := &Batch{ID: id}
	var imageMap string
	err := c.QueryRow(ctx, `SELECT file_name, file_content, status, image_map::text FROM import_batches WHERE id = $1`, id).Scan(&b.FileName, &b.Content, &b.Status, &imageMap)
	b.ImageMap = []byte(imageMap)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("không có lần nhập %d", id)
	}
	return b, err
}

// CancelBatch hủy một lần nhập đang chờ (tiêu chí 2.7).
func CancelBatch(ctx context.Context, c db.Conn, op Op, id int64) error {
	tag, err := c.Exec(ctx, `UPDATE import_batches SET status = 'cancelled' WHERE id = $1 AND status = 'pending'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrBatchClosed
	}
	return nil
}

// materialPath tìm đường từ hàng from đi xuống các nguyên liệu (theo trạng thái sau nhập) tới hàng to;
// trả mã các hàng trên đường (from … to), nil nếu không tới.
func materialPath(final func(string) (ProductInput, bool), from, to string) []string {
	seen := map[string]bool{}
	var walk func(code string) []string
	walk = func(code string) []string {
		if code == to {
			return []string{code}
		}
		if seen[code] {
			return nil
		}
		seen[code] = true
		in, ok := final(code)
		if !ok {
			return nil
		}
		for _, m := range in.Materials {
			if rest := walk(m.Code); rest != nil {
				return append([]string{code}, rest...)
			}
		}
		return nil
	}
	return walk(from)
}

// materialsFirst xếp các hàng sẽ ghi sao cho nguyên liệu (nếu cũng trong danh sách) ghi trước hàng
// dùng nó; giữ thứ tự cũ khi không phụ thuộc. Đồ thị không vòng (đã kiểm ở bước xem trước).
func materialsFirst(todo []*ImportItem) []*ImportItem {
	byCode := map[string]*ImportItem{}
	for _, it := range todo {
		byCode[it.Input.Code] = it
	}
	done := map[*ImportItem]bool{}
	out := make([]*ImportItem, 0, len(todo))
	var visit func(it *ImportItem)
	visit = func(it *ImportItem) {
		if done[it] {
			return
		}
		done[it] = true
		for _, m := range it.Input.Materials {
			if dep, ok := byCode[m.Code]; ok {
				visit(dep)
			}
		}
		out = append(out, it)
	}
	for _, it := range todo {
		visit(it)
	}
	return out
}
