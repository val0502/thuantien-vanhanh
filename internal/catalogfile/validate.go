package catalogfile

import (
	"fmt"
	"sort"
	"strings"

	"thuantien/internal/catalog"
	"thuantien/internal/pricing"
)

// Result là kết quả kiểm file: dòng lỗi và tập mã hàng lỗi (bỏ qua cả hàng, kể cả các dòng đơn vị
// quy đổi của nó, quy tắc 6).
type Result struct {
	Errors []RowError
	Bad    map[string]bool
}

func (r *Result) add(sheet string, row int, code, format string, args ...any) {
	r.Errors = append(r.Errors, RowError{Sheet: sheet, Row: row, Code: code, Reason: fmt.Sprintf(format, args...)})
	r.Bad[code] = true
}

// Validate kiểm các dòng lỗi thấy được chỉ từ file (quy tắc 5 của mẫu nhập). Lỗi cần so với danh mục
// đang có (mã trùng hàng khác, nguyên liệu không có…) kiểm ở bước so khác (diff.go).
func Validate(f *File) *Result {
	r := &Result{Bad: map[string]bool{}}
	for _, e := range f.Errors {
		r.Errors = append(r.Errors, e)
		r.Bad[e.Code] = true
	}

	prods := map[string]*ProductRow{}
	count := map[string]int{}
	for i := range f.Products {
		count[f.Products[i].Code]++
		if _, ok := prods[f.Products[i].Code]; !ok {
			prods[f.Products[i].Code] = &f.Products[i]
		}
	}

	// owner: mọi mã trong file (mã hàng, mã cũ của hàng, mã cũ của đơn vị) → mã hàng sở hữu.
	owner := map[string]string{}
	claim := func(sheet string, row int, code, by string) {
		if code == "" {
			return
		}
		if o, ok := owner[code]; ok && o != by {
			r.add(sheet, row, by, "mã %s trùng với mã của hàng %s trong file", code, o)
			return
		}
		owner[code] = by
	}
	for _, p := range f.Products {
		if p.Code != "" {
			owner[p.Code] = p.Code
		}
	}
	// barcodeOwner: mã vạch → mã hàng sở hữu (mã vạch của hàng và của đơn vị quy đổi).
	barcodeOwner := map[string]string{}
	claimBarcode := func(sheet string, row int, bc, by string) {
		if bc == "" {
			return
		}
		if o, ok := barcodeOwner[bc]; ok {
			r.add(sheet, row, by, "mã vạch %s trùng với mã vạch của hàng %s trong file", bc, o)
			return
		}
		barcodeOwner[bc] = by
	}

	for _, p := range f.Products {
		row := p.Row
		if p.Code == "" {
			r.add(SheetProducts, row, "", "thiếu mã hàng")
			continue
		}
		if count[p.Code] > 1 {
			r.add(SheetProducts, row, p.Code, "mã %s trùng trong file (%d dòng)", p.Code, count[p.Code])
		}
		if p.WeightKg != nil && p.WeightKg.Sign() <= 0 {
			r.add(SheetProducts, row, p.Code, "trọng lượng phải lớn hơn 0 (bỏ trống nếu chưa biết)")
		}
		if p.Name == "" {
			r.add(SheetProducts, row, p.Code, "thiếu tên hàng")
		}
		if p.CategoryPath == "" {
			r.add(SheetProducts, row, p.Code, "thiếu nhóm hàng")
		}
		if p.BaseUnit == "" {
			r.add(SheetProducts, row, p.Code, "thiếu đơn vị cơ bản")
		}
		if err := pricing.Validate(p.BaseUnit, p.Price, p.Floor); err != nil {
			r.add(SheetProducts, row, p.Code, "%s", err)
		}
		for _, oc := range p.OldCodes {
			claim(SheetProducts, row, oc, p.Code)
		}
		claimBarcode(SheetProducts, row, p.Barcode, p.Code)
		switch {
		case p.MaterialCode == "" && p.MaterialQty != nil:
			r.add(SheetProducts, row, p.Code, "có số lượng nguyên liệu nhưng không có nguyên liệu")
		case p.MaterialCode == "":
		case p.MaterialCode == p.Code:
			r.add(SheetProducts, row, p.Code, "nguyên liệu là chính nó")
		case p.MadeToOrder: // FR-039: một hàng một loại
			r.add(SheetProducts, row, p.Code, "hàng chế biến không đánh dấu hàng đặt được (một hàng chỉ một loại)")
		case p.MaterialQty == nil || p.MaterialQty.Sign() <= 0:
			r.add(SheetProducts, row, p.Code, "số lượng nguyên liệu phải là số dương")
		}
	}

	// Nguyên liệu thêm (dòng sau cùng mã). Vòng (kể cả qua hàng đã có) kiểm ở bước so với danh mục.
	type matKey struct{ code, mat string }
	seenMat := map[matKey]bool{}
	for _, p := range f.Products {
		if p.MaterialCode != "" {
			seenMat[matKey{p.Code, p.MaterialCode}] = true
		}
	}
	for _, m := range f.Materials {
		row := m.Row
		p, ok := prods[m.ProductCode]
		switch {
		case !ok:
			r.add(SheetProducts, row, m.ProductCode, "hàng %s không có trong file", m.ProductCode)
			continue
		case m.Code == "":
			r.add(SheetProducts, row, m.ProductCode, "có số lượng nguyên liệu nhưng không có nguyên liệu")
			continue
		}
		if m.Code == m.ProductCode {
			r.add(SheetProducts, row, m.ProductCode, "nguyên liệu là chính nó")
		}
		if m.Qty == nil || m.Qty.Sign() <= 0 {
			r.add(SheetProducts, row, m.ProductCode, "số lượng nguyên liệu phải là số dương")
		}
		if p.MadeToOrder { // FR-039: một hàng một loại
			r.add(SheetProducts, row, m.ProductCode, "hàng chế biến không đánh dấu hàng đặt được (một hàng chỉ một loại)")
		}
		k := matKey{m.ProductCode, m.Code}
		if seenMat[k] {
			r.add(SheetProducts, row, m.ProductCode, "nguyên liệu %s ghi hai lần cho hàng %s", m.Code, m.ProductCode)
		}
		seenMat[k] = true
	}

	type unitKey struct{ code, unit string }
	seenUnit := map[unitKey]bool{}
	for _, u := range f.Units {
		row := u.Row
		if u.ProductCode == "" {
			r.add(SheetProducts, row, "", "thiếu mã hàng")
			continue
		}
		p, ok := prods[u.ProductCode]
		if !ok {
			r.add(SheetProducts, row, u.ProductCode, "hàng %s không có trong file", u.ProductCode)
			continue
		}
		if u.Unit == "" {
			r.add(SheetProducts, row, u.ProductCode, "thiếu đơn vị")
			continue
		}
		if u.Unit == p.BaseUnit {
			r.add(SheetProducts, row, u.ProductCode, "đơn vị quy đổi %s trùng đơn vị cơ bản", u.Unit)
		}
		k := unitKey{u.ProductCode, u.Unit}
		if seenUnit[k] {
			r.add(SheetProducts, row, u.ProductCode, "đơn vị %s ghi hai lần cho hàng %s", u.Unit, u.ProductCode)
		}
		seenUnit[k] = true
		if err := pricing.Validate(u.Unit, u.Price, u.Floor); err != nil {
			r.add(SheetProducts, row, u.ProductCode, "%s", err)
		}
		if u.BigUnit != p.BaseUnit && u.BigUnit != u.Unit {
			r.add(SheetProducts, row, u.ProductCode, "Đơn vị lớn %q phải là đơn vị cơ bản (%s) hoặc chính đơn vị %s", u.BigUnit, p.BaseUnit, u.Unit)
		}
		if u.N == nil || u.N.Sign() <= 0 {
			r.add(SheetProducts, row, u.ProductCode, "N phải là số dương")
		}
		for _, oc := range u.OldCodes {
			claim(SheetProducts, row, oc, u.ProductCode)
		}
		claimBarcode(SheetProducts, row, u.Barcode, u.ProductCode)
	}

	validateFamilies(f, r)

	sort.SliceStable(r.Errors, func(i, j int) bool {
		if r.Errors[i].Sheet != r.Errors[j].Sheet {
			return r.Errors[i].Sheet == SheetProducts
		}
		return r.Errors[i].Row < r.Errors[j].Row
	})
	return r
}

func validateFamilies(f *File, r *Result) {
	families := map[string][]ProductRow{}
	var order []string
	for _, p := range f.Products {
		if p.FamilyCode == "" || p.Code == "" {
			continue
		}
		if _, ok := families[p.FamilyCode]; !ok {
			order = append(order, p.FamilyCode)
		}
		families[p.FamilyCode] = append(families[p.FamilyCode], p)
	}
	for _, fc := range order {
		members := families[fc]
		first := members[0]
		same := true
		for _, m := range members[1:] {
			if !strings.EqualFold(m.Name, first.Name) || !strings.EqualFold(m.CategoryPath, first.CategoryPath) || !strings.EqualFold(m.Brand, first.Brand) {
				same = false
				break
			}
		}
		if !same {
			for _, m := range members {
				r.add(SheetProducts, m.Row, m.Code, "hàng cùng mã nhóm cùng loại %s khác tên, nhóm hoặc thương hiệu", fc)
			}
			continue
		}
		sigOwner := map[string]string{}
		for _, m := range members {
			sig := catalog.AttrSignature(m.Attributes)
			if o, ok := sigOwner[sig]; ok {
				r.add(SheetProducts, m.Row, m.Code, "trùng toàn bộ thuộc tính với hàng %s trong nhóm cùng loại %s", o, fc)
				continue
			}
			sigOwner[sig] = m.Code
		}
	}
}
