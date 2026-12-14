package catalogfile

import (
	"bytes"
	"context"
	"io"
	"sort"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/units"
)

// Item là một hàng trong xem trước.
type Item struct {
	Code    string
	Name    string
	Changes []catalog.FieldChange
}

// Preview là trang xem trước một lần nhập (FR-026): số hàng thêm, sửa, không đổi; từng trường sửa;
// tên sẽ tạo mới; dòng lỗi và lý do.
type Preview struct {
	BatchID      int64
	FileName     string
	Added        []Item
	Updated      []Item
	Unchanged    int
	Errors       []RowError
	BadProducts  int // số hàng sẽ bị bỏ qua nếu chọn "bỏ qua các dòng lỗi"
	NewNames     catalog.NewNames
	ExtraColumns []string
}

// FormatError: file không đúng mẫu (không đọc được, thiếu trang, thiếu cột). Lời báo dành cho người
// nhập.
type FormatError struct{ Err error }

func (e *FormatError) Error() string { return e.Err.Error() }
func (e *FormatError) Unwrap() error { return e.Err }

// Upload lưu file thành một lần nhập chờ xác nhận và trả xem trước. Không ghi hàng nào.
func Upload(ctx context.Context, c db.Conn, op catalog.Op, fileName string, content []byte) (int64, *Preview, error) {
	f, err := Read(bytes.NewReader(content))
	if err != nil {
		return 0, nil, &FormatError{err}
	}
	pv, err := preview(ctx, c, f)
	if err != nil {
		return 0, nil, err
	}
	id, err := catalog.CreateBatch(ctx, c, op, fileName, content)
	if err != nil {
		return 0, nil, err
	}
	pv.BatchID, pv.FileName = id, fileName
	return id, pv, nil
}

// PreviewBatch dựng lại xem trước của một lần nhập đã tải lên.
func PreviewBatch(ctx context.Context, c db.Conn, id int64) (*Preview, error) {
	b, err := catalog.GetBatch(ctx, c, id)
	if err != nil {
		return nil, err
	}
	f, err := Read(bytes.NewReader(b.Content))
	if err != nil {
		return nil, err
	}
	pv, err := preview(ctx, c, f)
	if err != nil {
		return nil, err
	}
	pv.BatchID, pv.FileName = id, b.FileName
	return pv, nil
}

func preview(ctx context.Context, c db.Conn, f *File) (*Preview, error) {
	res := Validate(f)
	inputs, rows := toInputs(f, res.Bad)
	plan, err := catalog.PlanImport(ctx, c, inputs)
	if err != nil {
		return nil, err
	}
	pv := &Preview{Errors: res.Errors, NewNames: plan.NewNames, ExtraColumns: f.ExtraColumns, BadProducts: countBad(f, res.Bad)}
	for _, it := range plan.Items {
		item := Item{Code: it.Input.Code, Name: it.Input.Name, Changes: it.Changes}
		switch it.Kind {
		case catalog.KindAdd:
			pv.Added = append(pv.Added, item)
		case catalog.KindUpdate:
			pv.Updated = append(pv.Updated, item)
		case catalog.KindUnchanged:
			pv.Unchanged++
		case catalog.KindError:
			pv.BadProducts++
			for _, e := range it.Errors {
				pv.Errors = append(pv.Errors, RowError{Sheet: SheetProducts, Row: rows[it.Input.Code], Code: it.Input.Code, Reason: e})
			}
		}
	}
	sort.SliceStable(pv.Errors, func(i, j int) bool {
		if pv.Errors[i].Sheet != pv.Errors[j].Sheet {
			return pv.Errors[i].Sheet == SheetProducts
		}
		return pv.Errors[i].Row < pv.Errors[j].Row
	})
	return pv, nil
}

// countBad đếm số dòng hàng bị lỗi ở bước kiểm file (mã trùng trong file tính mỗi dòng).
func countBad(f *File, bad map[string]bool) int {
	n := 0
	for _, p := range f.Products {
		if bad[p.Code] {
			n++
		}
	}
	return n
}

// Confirm xác nhận một lần nhập: đọc lại đúng file đã xem trước và ghi trong một giao dịch.
func Confirm(ctx context.Context, c db.Conn, op catalog.Op, id int64, opts catalog.ImportOptions) (*catalog.ImportResult, error) {
	b, err := catalog.GetBatch(ctx, c, id)
	if err != nil {
		return nil, err
	}
	f, err := Read(bytes.NewReader(b.Content))
	if err != nil {
		return nil, err
	}
	res := Validate(f)
	inputs, _ := toInputs(f, res.Bad)
	return catalog.ApplyImport(ctx, c, op, id, inputs, countBad(f, res.Bad), opts)
}

// Cancel hủy một lần nhập đang chờ.
func Cancel(ctx context.Context, c db.Conn, op catalog.Op, id int64) error {
	return catalog.CancelBatch(ctx, c, op, id)
}

// Export ghi toàn bộ danh mục (trừ hàng đã xóa, kể cả hàng đã ngừng) ra file mẫu (FR-024).
func Export(ctx context.Context, c db.Conn, w io.Writer) error {
	ps, err := catalog.ListProducts(ctx, c)
	if err != nil {
		return err
	}
	return Write(w, FromProducts(ps))
}

// FromProducts đổi các hàng đã lưu sang nội dung file mẫu.
func FromProducts(ps []*catalog.Product) *File {
	f := &File{}
	for _, p := range ps {
		in := p.Input()
		f.Products = append(f.Products, ProductRow{
			Code: in.Code, Name: in.Name, CategoryPath: in.CategoryPath, Brand: in.Brand, BaseUnit: in.BaseUnit,
			Barcode: in.Barcode, WeightKg: in.WeightKg, Attributes: in.Attributes, FamilyCode: in.FamilyCode,
			MaterialCode: in.MaterialCode, MaterialQty: in.MaterialQty, MadeToOrder: in.MadeToOrder, Active: in.Active,
			ImageURLs: in.ImageURLs, Description: in.Description, OldCodes: in.OldCodes,
		})
		for _, u := range in.Units {
			big := in.BaseUnit
			if u.BigSide == units.BigUnit {
				big = u.Unit
			}
			f.Units = append(f.Units, UnitRow{ProductCode: in.Code, Unit: u.Unit, BigUnit: big, N: u.Factor, Barcode: u.Barcode, OldCodes: u.OldCodes})
		}
	}
	return f
}

// toInputs đổi các hàng không lỗi sang catalog.ProductInput (đơn vị quy đổi gắn theo mã hàng); trả
// thêm số dòng Excel của từng mã để báo lỗi.
func toInputs(f *File, bad map[string]bool) ([]catalog.ProductInput, map[string]int) {
	unitsBy := map[string][]catalog.UnitInput{}
	for _, u := range f.Units {
		side := units.BigUnit
		if u.BigUnit != u.Unit {
			side = units.BigBase
		}
		unitsBy[u.ProductCode] = append(unitsBy[u.ProductCode], catalog.UnitInput{Unit: u.Unit, BigSide: side, Factor: u.N, Barcode: u.Barcode, OldCodes: u.OldCodes})
	}
	rows := map[string]int{}
	var out []catalog.ProductInput
	for _, p := range f.Products {
		if _, ok := rows[p.Code]; !ok {
			rows[p.Code] = p.Row // mã trùng: báo ở dòng đầu
		}
		if bad[p.Code] || p.Code == "" {
			continue
		}
		out = append(out, catalog.ProductInput{
			Code: p.Code, Name: p.Name, CategoryPath: p.CategoryPath, Brand: p.Brand, BaseUnit: p.BaseUnit, Barcode: p.Barcode,
			WeightKg: p.WeightKg, Description: p.Description, ImageURLs: p.ImageURLs, FamilyCode: p.FamilyCode,
			Attributes: p.Attributes, Units: unitsBy[p.Code], OldCodes: p.OldCodes, MaterialCode: p.MaterialCode,
			MaterialQty: p.MaterialQty, MadeToOrder: p.MadeToOrder, Active: p.Active,
		})
	}
	return out, rows
}
