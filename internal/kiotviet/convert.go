package kiotviet

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/textnorm"
	"thuantien/internal/units"
)

// Cách đổi một quy đổi (trang QuyDoi).
const (
	HowKeep     = "giữ"
	HowRule6000 = "luật 6000mm"
	HowFix      = "sửa tay"
)

// Loại mã đổi sang in hoa (trang DoiMa).
const (
	CodeKindProduct = "mã hàng"
	CodeKindUnit    = "mã đơn vị"
	CodeKindFamily  = "mã nhóm cùng loại"
)

// Summary là trang TongHop.
type Summary struct {
	Lines, Products, Processed, ProductsWithUnits, UnitRows int
	Categories, TopCategories, Brands, Barcodes, Families   int
}

// ConversionLine là một dòng trang QuyDoi.
type ConversionLine struct {
	Code     string // mã hàng (sau khi đổi)
	Unit     string
	OldCode  string // mã KiotViet của dòng đơn vị
	KiotViet string // quy đổi KiotViet (1 đơn vị này = q đơn vị cơ bản)
	Sentence string // câu quy đổi mới
	How      string
}

// UnitLine là một dòng trang DonVi.
type UnitLine struct {
	Name      string
	Spellings []string // cách viết gốc trong KiotViet
	Products  int      // số hàng dùng (làm đơn vị cơ bản hoặc quy đổi)
}

// CodeChange là một dòng trang DoiMa.
type CodeChange struct {
	Kind, Old, New string
}

// FixResult là một dòng trang SuaTay.
type FixResult struct {
	Fix
	Applied bool
	Note    string // đã áp vào đâu, hoặc vì sao không áp được
}

// ErrorLine là một dòng trang Loi.
type ErrorLine struct {
	Line   int
	Code   string
	Reason string
}

// Report là báo cáo của công cụ (FR-022).
type Report struct {
	Summary     Summary
	Conversions []ConversionLine
	Units       []UnitLine
	CodeChanges []CodeChange
	MadeToOrder []string // mã hàng có "theo đơn" trong tên (FR-014)
	Fixes       []FixResult
	Errors      []ErrorLine
}

// unitRow là một đơn vị quy đổi đang dựng, nhớ dòng KiotViet gốc.
type unitRow struct {
	catalogfile.UnitRow
	kvCode   string
	kvFactor string
	how      string
}

type converter struct {
	rep       *Report
	products  []*catalogfile.ProductRow
	byCode    map[string]*catalogfile.ProductRow
	units     []*unitRow
	byKVCode  map[string]*unitRow
	spellings map[string]map[string]bool // cách viết gốc → tên đơn vị lúc đọc (trước sửa tay)
	origUnit  map[*string]string         // ô đơn vị → cách viết gốc
}

// Convert đổi các dòng KiotViet sang mẫu nhập: chuyển cột, luật tự động (FR-020), rồi bảng sửa tay
// (FR-021, áp sau nên luôn thắng). Không dừng vì dòng lỗi: dòng lỗi vào trang Loi.
func Convert(rows []Row, fixes []Fix) (*catalogfile.File, *Report) {
	cv := &converter{rep: &Report{}, byCode: map[string]*catalogfile.ProductRow{}, byKVCode: map[string]*unitRow{},
		spellings: map[string]map[string]bool{}, origUnit: map[*string]string{}}
	cv.rep.Summary.Lines = len(rows)
	families := map[string]bool{}
	for _, r := range rows {
		if r.BaseCode == "" {
			cv.product(r, families)
		}
	}
	for _, r := range rows {
		if r.BaseCode != "" {
			cv.unit(r)
		}
	}
	for _, f := range fixes {
		cv.rep.Fixes = append(cv.rep.Fixes, cv.apply(f))
	}
	return cv.finish()
}

func (cv *converter) fail(r Row, format string, args ...any) {
	cv.rep.Errors = append(cv.rep.Errors, ErrorLine{Line: r.Line, Code: r.Code, Reason: fmt.Sprintf(format, args...)})
}

func (cv *converter) upper(kind, code string) string {
	up := catalog.NormalizeCode(code)
	if up != strings.TrimSpace(code) {
		cv.rep.CodeChanges = append(cv.rep.CodeChanges, CodeChange{Kind: kind, Old: code, New: up})
	}
	return up
}

func (cv *converter) unitName(spelling string) string {
	return catalog.NormalizeUnitName(spelling)
}

func (cv *converter) product(r Row, families map[string]bool) {
	code := catalog.NormalizeCode(r.Code)
	if code == "" {
		cv.fail(r, "thiếu mã hàng")
		return
	}
	if _, dup := cv.byCode[code]; dup {
		cv.fail(r, "mã %s trùng với một hàng khác khi đổi sang in hoa", code)
		return
	}
	cv.upper(CodeKindProduct, r.Code)
	p := &catalogfile.ProductRow{Code: code, Name: catalog.NormalizeName(r.Name), Brand: catalog.NormalizeName(r.Brand),
		BaseUnit: cv.unitName(r.Unit), Barcode: r.Barcode, ImageURLs: catalogfile.SplitList(r.Images), Active: r.Active != "0"}
	cv.origUnit[&p.BaseUnit] = r.Unit
	if parts := strings.Split(r.Category, catalog.CategoryPathSep); r.Category != "" {
		for i := range parts {
			parts[i] = catalog.NormalizeName(parts[i])
		}
		p.CategoryPath = catalog.JoinCategoryPath(parts)
	}
	if w, err := catalogfile.ParseNumber(r.Weight); err != nil {
		cv.fail(r, "trọng lượng: %v", err)
	} else if w != nil && w.Sign() > 0 {
		p.WeightKg = w
	}
	if a, err := catalogfile.ParseAttributes(r.Attributes); err != nil {
		cv.fail(r, "thuộc tính: %v", err)
	} else {
		p.Attributes = a
	}
	if r.Related != "" {
		fam := catalog.NormalizeCode(r.Related)
		if !families[fam] {
			families[fam] = true
			cv.upper(CodeKindFamily, r.Related)
		}
		p.FamilyCode = fam
	}
	if r.Components != "" {
		parts := strings.Split(r.Components, ",")
		m, q, ok := strings.Cut(parts[0], ":")
		qty, err := catalogfile.ParseNumber(strings.TrimSpace(q))
		switch {
		case len(parts) > 1:
			cv.fail(r, "combo có %d thành phần; hàng chế biến chỉ có một nguyên liệu", len(parts))
		case !ok || err != nil || qty == nil || qty.Sign() <= 0:
			cv.fail(r, "cột %s viết sai dạng MÃ:số lượng (%q)", ColComponents, r.Components)
		default:
			p.MaterialCode, p.MaterialQty = catalog.NormalizeCode(m), qty
		}
	} else if r.Type == TypeCombo {
		cv.fail(r, "combo không có hàng thành phần")
	}
	if strings.Contains(textnorm.Fold(p.Name), "theo don") {
		cv.rep.MadeToOrder = append(cv.rep.MadeToOrder, code)
	}
	cv.products = append(cv.products, p)
	cv.byCode[code] = p
}

var six = big.NewRat(6, 1)
var rounded6 = big.NewRat(167, 1000)

func (cv *converter) unit(r Row) {
	base := catalog.NormalizeCode(r.BaseCode)
	p, ok := cv.byCode[base]
	if !ok {
		cv.fail(r, "dòng đơn vị trỏ tới mã %s không có", base)
		return
	}
	kv := cv.upper(CodeKindUnit, r.Code)
	if _, dup := cv.byKVCode[kv]; dup || cv.byCode[kv] != nil {
		cv.fail(r, "mã %s trùng với một mã khác khi đổi sang in hoa", kv)
		return
	}
	q, err := catalogfile.ParseNumber(r.Conversion)
	if err != nil || q == nil || q.Sign() <= 0 {
		cv.fail(r, "quy đổi %q phải là số dương", r.Conversion)
		return
	}
	kvText, _ := units.FormatDecimal(q)
	u := &unitRow{UnitRow: catalogfile.UnitRow{ProductCode: base, Unit: cv.unitName(r.Unit), Barcode: r.Barcode, OldCodes: []string{kv}},
		kvCode: kv, kvFactor: kvText, how: HowKeep}
	cv.origUnit[&u.Unit] = r.Unit
	u.BigUnit, u.N = u.Unit, q
	// Luật 3: KiotViet làm tròn 1/6 thành 0.167 cho mét của hàng dài 6000 mm.
	if u.Unit == "m" && q.Cmp(rounded6) == 0 && hasAttr(p.Attributes, "CHIỀU DÀI", "6000mm") {
		u.BigUnit, u.N, u.how = p.BaseUnit, new(big.Rat).Set(six), HowRule6000
	}
	cv.units = append(cv.units, u)
	cv.byKVCode[kv] = u
}

func hasAttr(as []catalog.Attr, name, value string) bool {
	for _, a := range as {
		if textnorm.Fold(a.Name) == textnorm.Fold(name) && textnorm.Fold(a.Value) == textnorm.Fold(value) {
			return true
		}
	}
	return false
}

// apply áp một dòng sửa tay; không áp được thì nói lý do.
func (cv *converter) apply(f Fix) FixResult {
	res := FixResult{Fix: f}
	no := func(format string, args ...any) FixResult { res.Note = fmt.Sprintf(format, args...); return res }
	ok := func(format string, args ...any) FixResult {
		res.Applied, res.Note = true, fmt.Sprintf(format, args...)
		return res
	}
	switch f.Kind {
	case FixMergeUnit:
		if f.Old == "" || f.New == "" {
			return no("thiếu đơn vị cũ hoặc mới")
		}
		n := 0
		for _, p := range cv.products {
			if p.BaseUnit == f.Old {
				cv.renameBase(p, f.New)
				n++
			}
		}
		for _, u := range cv.units {
			if u.Unit == f.Old {
				cv.renameUnit(u, f.New)
				n++
			}
		}
		if n == 0 {
			return no("không có chỗ nào dùng đơn vị %q", f.Old)
		}
		return ok("đổi %d chỗ", n)
	case FixRenameUnit:
		if f.New == "" {
			return no("thiếu tên đơn vị mới")
		}
		if u, found := cv.byKVCode[f.Code]; found {
			if u.Unit != f.Old {
				return no("dòng %s có đơn vị %q, không phải %q", f.Code, u.Unit, f.Old)
			}
			cv.renameUnit(u, f.New)
			return ok("đơn vị của %s (hàng %s): %s → %s", f.Code, u.ProductCode, f.Old, f.New)
		}
		if p, found := cv.byCode[f.Code]; found {
			if p.BaseUnit != f.Old {
				return no("hàng %s có đơn vị cơ bản %q, không phải %q", f.Code, p.BaseUnit, f.Old)
			}
			cv.renameBase(p, f.New)
			return ok("đơn vị cơ bản của %s: %s → %s", f.Code, f.Old, f.New)
		}
		return no("không có mã %s trong file KiotViet", f.Code)
	case FixConversion:
		u, found := cv.byKVCode[f.Code]
		if !found {
			if cv.byCode[f.Code] != nil {
				return no("%s là mã hàng, không phải dòng đơn vị quy đổi", f.Code)
			}
			return no("không có dòng đơn vị %s trong file KiotViet", f.Code)
		}
		bigU, small, n, err := units.ParseSentence(f.New)
		if err != nil {
			return no("%v", err)
		}
		base := cv.byCode[u.ProductCode].BaseUnit
		if !((bigU == u.Unit && small == base) || (bigU == base && small == u.Unit)) {
			return no("câu %q không khớp đơn vị %q và đơn vị cơ bản %q", f.New, u.Unit, base)
		}
		u.BigUnit, u.N, u.how = bigU, n, HowFix
		return ok("hàng %s: %s", u.ProductCode, f.New)
	}
	return no("loại sửa %q không biết (có %s, %s, %s)", f.Kind, FixMergeUnit, FixRenameUnit, FixConversion)
}

func (cv *converter) renameBase(p *catalogfile.ProductRow, name string) {
	for _, u := range cv.units {
		if u.ProductCode == p.Code && u.BigUnit == p.BaseUnit {
			u.BigUnit = name
		}
	}
	p.BaseUnit = name
}

func (cv *converter) renameUnit(u *unitRow, name string) {
	if u.BigUnit == u.Unit {
		u.BigUnit = name
	}
	u.Unit = name
}

func (cv *converter) finish() (*catalogfile.File, *Report) {
	rep := cv.rep
	f := &catalogfile.File{}
	sort.Slice(cv.products, func(i, j int) bool { return cv.products[i].Code < cv.products[j].Code })
	sort.SliceStable(cv.units, func(i, j int) bool {
		if cv.units[i].ProductCode != cv.units[j].ProductCode {
			return cv.units[i].ProductCode < cv.units[j].ProductCode
		}
		return cv.units[i].kvCode < cv.units[j].kvCode
	})
	s := &rep.Summary
	cats, tops, brands, fams := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	type use struct {
		spellings map[string]bool
		products  map[string]bool
	}
	unitUse := map[string]*use{}
	useUnit := func(name, spelling, code string) {
		uu := unitUse[name]
		if uu == nil {
			uu = &use{spellings: map[string]bool{}, products: map[string]bool{}}
			unitUse[name] = uu
		}
		uu.spellings[spelling] = true
		uu.products[code] = true
	}
	for _, p := range cv.products {
		f.Products = append(f.Products, *p)
		s.Products++
		if p.MaterialCode != "" {
			s.Processed++
		}
		if p.Barcode != "" {
			s.Barcodes++
		}
		if p.CategoryPath != "" {
			cats[strings.ToLower(p.CategoryPath)] = true
			top, _, _ := strings.Cut(p.CategoryPath, catalog.CategoryPathSep)
			tops[strings.ToLower(top)] = true
		}
		if p.Brand != "" {
			brands[strings.ToLower(p.Brand)] = true
		}
		if p.FamilyCode != "" {
			fams[p.FamilyCode] = true
		}
		useUnit(p.BaseUnit, cv.origUnit[&p.BaseUnit], p.Code)
	}
	withUnits := map[string]bool{}
	for _, u := range cv.units {
		f.Units = append(f.Units, u.UnitRow)
		s.UnitRows++
		withUnits[u.ProductCode] = true
		if u.Barcode != "" {
			s.Barcodes++
		}
		useUnit(u.Unit, cv.origUnit[&u.Unit], u.ProductCode)
		base := cv.byCode[u.ProductCode].BaseUnit
		c := units.Conversion{Unit: u.Unit, BigSide: units.BigBase, Factor: u.N}
		if u.BigUnit == u.Unit {
			c.BigSide = units.BigUnit
		}
		rep.Conversions = append(rep.Conversions, ConversionLine{Code: u.ProductCode, Unit: u.Unit, OldCode: u.kvCode,
			KiotViet: u.kvFactor, Sentence: c.Sentence(base), How: u.how})
	}
	s.ProductsWithUnits, s.Categories, s.TopCategories, s.Brands, s.Families = len(withUnits), len(cats), len(tops), len(brands), len(fams)
	for name, uu := range unitUse {
		ul := UnitLine{Name: name, Products: len(uu.products)}
		for sp := range uu.spellings {
			ul.Spellings = append(ul.Spellings, sp)
		}
		sort.Strings(ul.Spellings)
		rep.Units = append(rep.Units, ul)
	}
	sort.Slice(rep.Units, func(i, j int) bool { return rep.Units[i].Name < rep.Units[j].Name })
	sort.Slice(rep.CodeChanges, func(i, j int) bool {
		if rep.CodeChanges[i].Kind != rep.CodeChanges[j].Kind {
			return rep.CodeChanges[i].Kind < rep.CodeChanges[j].Kind
		}
		return rep.CodeChanges[i].Old < rep.CodeChanges[j].Old
	})
	sort.Strings(rep.MadeToOrder)
	sort.SliceStable(rep.Errors, func(i, j int) bool { return rep.Errors[i].Line < rep.Errors[j].Line })
	return f, rep
}
