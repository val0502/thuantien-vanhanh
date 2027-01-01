package catalogfile

import (
	"bytes"
	"context"
	"io"
	"math/big"
	"sort"

	"github.com/jackc/pgx/v5"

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
	BatchID   int64
	FileName  string
	Added     []Item
	Updated   []Item
	Unchanged int
	Errors    []RowError
	// ImageWarnings: link ảnh không chép được (FR-038, tiêu chí 2.14). Chỉ là cảnh báo: hàng vẫn nhập,
	// không có ảnh đó.
	ImageWarnings []RowError
	BadProducts   int // số hàng sẽ bị bỏ qua nếu chọn "bỏ qua các dòng lỗi"
	NewNames      catalog.NewNames
	ExtraColumns  []string
	// PriceChanges: xác nhận lần nhập này sẽ đổi giá, cần quyền sửa giá (contracts/mau-nhap-gia.md).
	PriceChanges bool
}

// FormatError: file không đúng mẫu (không đọc được, thiếu trang, thiếu cột). Lời báo dành cho người
// nhập.
type FormatError struct{ Err error }

func (e *FormatError) Error() string { return e.Err.Error() }
func (e *FormatError) Unwrap() error { return e.Err }

// Upload, PreviewBatch, Confirm, Cancel không có kho ảnh: link ảnh ngoài thành cảnh báo. Máy chủ web
// dùng Importer có kho ảnh.
func Upload(ctx context.Context, c db.Conn, op catalog.Op, fileName string, content []byte) (int64, *Preview, error) {
	return (&Importer{}).Upload(ctx, c, op, fileName, content)
}

func PreviewBatch(ctx context.Context, c db.Conn, id int64) (*Preview, error) {
	return (&Importer{}).PreviewBatch(ctx, c, id)
}

func Confirm(ctx context.Context, c db.Conn, op catalog.Op, id int64, opts catalog.ImportOptions) (*catalog.ImportResult, error) {
	return (&Importer{}).Confirm(ctx, c, op, id, opts)
}

// Upload lưu file thành một lần nhập chờ xác nhận và trả xem trước. Không ghi hàng nào; link ảnh ngoài
// được tải, cất vào kho ngay ở bước này (để báo link hỏng), xác nhận mới gắn ảnh vào hàng.
func (imp *Importer) Upload(ctx context.Context, c db.Conn, op catalog.Op, fileName string, content []byte) (int64, *Preview, error) {
	f, err := Read(bytes.NewReader(content))
	if err != nil {
		return 0, nil, &FormatError{err}
	}
	imgs, err := imp.resolveImages(ctx, c, f)
	if err != nil {
		return 0, nil, err
	}
	pv, err := preview(ctx, c, f, imgs)
	if err != nil {
		return 0, nil, err
	}
	imageMap, err := encodeImageMap(imgs)
	if err != nil {
		return 0, nil, err
	}
	id, err := catalog.CreateBatch(ctx, c, op, fileName, content, imageMap)
	if err != nil {
		return 0, nil, err
	}
	pv.BatchID, pv.FileName = id, fileName
	return id, pv, nil
}

// PreviewBatch dựng lại xem trước của một lần nhập đã tải lên (ảnh theo kết quả đã chép, không tải lại).
func (imp *Importer) PreviewBatch(ctx context.Context, c db.Conn, id int64) (*Preview, error) {
	b, err := catalog.GetBatch(ctx, c, id)
	if err != nil {
		return nil, err
	}
	f, err := Read(bytes.NewReader(b.Content))
	if err != nil {
		return nil, err
	}
	imgs, err := decodeImageMap(b.ImageMap)
	if err != nil {
		return nil, err
	}
	pv, err := preview(ctx, c, f, imgs)
	if err != nil {
		return nil, err
	}
	pv.BatchID, pv.FileName = id, b.FileName
	return pv, nil
}

func preview(ctx context.Context, c db.Conn, f *File, imgs map[string]imageResult) (*Preview, error) {
	res := Validate(f)
	inputs, rows := toInputs(f, res.Bad)
	existing, err := existingImages(ctx, c, inputs)
	if err != nil {
		return nil, err
	}
	warns := applyImages(f, inputs, imgs, rows, existing)
	plan, err := catalog.PlanImport(ctx, c, inputs)
	if err != nil {
		return nil, err
	}
	pv := &Preview{Errors: res.Errors, ImageWarnings: warns, NewNames: plan.NewNames, ExtraColumns: f.ExtraColumns,
		BadProducts: countBad(f, res.Bad), PriceChanges: plan.PriceChanges()}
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

// Confirm xác nhận một lần nhập: đọc lại đúng file và ảnh đã chép lúc xem trước, ghi trong một giao
// dịch.
func (imp *Importer) Confirm(ctx context.Context, c db.Conn, op catalog.Op, id int64, opts catalog.ImportOptions) (*catalog.ImportResult, error) {
	b, err := catalog.GetBatch(ctx, c, id)
	if err != nil {
		return nil, err
	}
	f, err := Read(bytes.NewReader(b.Content))
	if err != nil {
		return nil, err
	}
	imgs, err := decodeImageMap(b.ImageMap)
	if err != nil {
		return nil, err
	}
	res := Validate(f)
	inputs, rows := toInputs(f, res.Bad)
	var out *catalog.ImportResult
	// Ảnh cũ đọc trong cùng giao dịch ghi, sau khi khóa bảng hàng: ai đổi ảnh cùng lúc thì lần nhập
	// thấy ảnh mới, không ghi đè bằng danh sách cũ.
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := catalog.LockForImport(ctx, tx); err != nil {
			return err
		}
		existing, err := existingImages(ctx, tx, inputs)
		if err != nil {
			return err
		}
		applyImages(f, inputs, imgs, rows, existing)
		out, err = catalog.ApplyImport(ctx, tx, op, id, inputs, countBad(f, res.Bad), opts)
		return err
	})
	return out, err
}

// Cancel hủy một lần nhập đang chờ.
func Cancel(ctx context.Context, c db.Conn, op catalog.Op, id int64) error {
	return catalog.CancelBatch(ctx, c, op, id)
}

// Cancel hủy một lần nhập đang chờ (ảnh đã cất vào kho thì để đó, vô hại).
func (imp *Importer) Cancel(ctx context.Context, c db.Conn, op catalog.Op, id int64) error {
	return Cancel(ctx, c, op, id)
}

// Export ghi toàn bộ danh mục (trừ hàng đã xóa, kể cả hàng đã ngừng) ra file mẫu (FR-024). Link ảnh
// ghi không có tên máy (/images/…); máy chủ web dùng ExportImages.
func Export(ctx context.Context, c db.Conn, w io.Writer) error {
	return ExportImages(ctx, c, w, "")
}

// ExportImages như Export, link ảnh ghi đầy đủ theo địa chỉ trang imageBase (FR-038).
func ExportImages(ctx context.Context, c db.Conn, w io.Writer, imageBase string) error {
	ps, err := catalog.ListProducts(ctx, c)
	if err != nil {
		return err
	}
	return Write(w, FromProducts(ps, imageBase))
}

// ExportProducts như ExportImages nhưng chỉ các hàng có mã số trong ids (xuất theo bộ lọc, hàng đã chọn;
// T094). File vẫn đúng mẫu nhập; ids rỗng thì file chỉ có tiêu đề.
func ExportProducts(ctx context.Context, c db.Conn, w io.Writer, imageBase string, ids []int64) error {
	ps, err := catalog.ListProductsByID(ctx, c, ids)
	if err != nil {
		return err
	}
	return Write(w, FromProducts(ps, imageBase))
}

// FromProducts đổi các hàng đã lưu sang nội dung file mẫu.
func FromProducts(ps []*catalog.Product, imageBase string) *File {
	f := &File{PriceColumns: AllPriceColumns}
	for _, p := range ps {
		in := p.Input()
		var links []string
		for _, im := range in.Images {
			links = append(links, ImageLink(imageBase, im.Key))
		}
		var matCode string
		var matQty *big.Rat
		for i, m := range in.Materials { // nguyên liệu đầu ở dòng hàng, còn lại mỗi cái một dòng
			if i == 0 {
				matCode, matQty = m.Code, m.Qty
				continue
			}
			f.Materials = append(f.Materials, MaterialRow{ProductCode: in.Code, Code: m.Code, Qty: m.Qty})
		}
		f.Products = append(f.Products, ProductRow{
			Code: in.Code, Name: in.Name, CategoryPath: in.CategoryPath, Brand: in.Brand, BaseUnit: in.BaseUnit,
			Barcode: in.Barcode, WeightKg: in.WeightKg, Attributes: in.Attributes, FamilyCode: in.FamilyCode,
			MaterialCode: matCode, MaterialQty: matQty, MadeToOrder: in.MadeToOrder, Active: in.Active,
			ImageURLs: links, Description: in.Description, OldCodes: in.OldCodes,
			Price: p.Prices.Base.Price, Floor: p.Prices.Base.Floor, AllowBelowFloor: p.Prices.AllowBelowFloor,
		})
		for _, u := range in.Units {
			big := in.BaseUnit
			if u.BigSide == units.BigUnit {
				big = u.Unit
			}
			pc := p.Prices.Units[u.Unit]
			f.Units = append(f.Units, UnitRow{ProductCode: in.Code, Unit: u.Unit, BigUnit: big, N: u.Factor, Barcode: u.Barcode,
				OldCodes: u.OldCodes, Price: pc.Price, Floor: pc.Floor})
		}
	}
	return f
}

// toInputs đổi các hàng không lỗi sang catalog.ProductInput (đơn vị quy đổi gắn theo mã hàng); trả
// thêm số dòng Excel của từng mã để báo lỗi.
func toInputs(f *File, bad map[string]bool) ([]catalog.ProductInput, map[string]int) {
	unitsBy := map[string][]catalog.UnitInput{}
	pricesBy := map[string]map[string]catalog.PriceCell{}
	for _, u := range f.Units {
		if pricesBy[u.ProductCode] == nil {
			pricesBy[u.ProductCode] = map[string]catalog.PriceCell{}
		}
		pricesBy[u.ProductCode][u.Unit] = catalog.PriceCell{Price: u.Price, Floor: u.Floor}
		side := units.BigUnit
		if u.BigUnit != u.Unit {
			side = units.BigBase
		}
		unitsBy[u.ProductCode] = append(unitsBy[u.ProductCode], catalog.UnitInput{Unit: u.Unit, BigSide: side, Factor: u.N, Barcode: u.Barcode, OldCodes: u.OldCodes})
	}
	matsBy := map[string][]catalog.MaterialLine{}
	for _, m := range f.Materials {
		matsBy[m.ProductCode] = append(matsBy[m.ProductCode], catalog.MaterialLine{Code: m.Code, Qty: m.Qty})
	}
	rows := map[string]int{}
	keep := f.keepFields()
	var out []catalog.ProductInput
	for _, p := range f.Products {
		if _, ok := rows[p.Code]; !ok {
			rows[p.Code] = p.Row // mã trùng: báo ở dòng đầu
		}
		if bad[p.Code] || p.Code == "" {
			continue
		}
		var mats []catalog.MaterialLine
		if p.MaterialCode != "" {
			mats = []catalog.MaterialLine{{Code: p.MaterialCode, Qty: p.MaterialQty}}
		}
		mats = append(mats, matsBy[p.Code]...)
		in := catalog.ProductInput{
			Code: p.Code, Name: p.Name, CategoryPath: p.CategoryPath, Brand: p.Brand, BaseUnit: p.BaseUnit, Barcode: p.Barcode,
			WeightKg: p.WeightKg, Description: p.Description, FamilyCode: p.FamilyCode,
			Attributes: p.Attributes, Units: unitsBy[p.Code], OldCodes: p.OldCodes, Materials: mats,
			MadeToOrder: p.MadeToOrder, Active: p.Active, Keep: keep,
		}
		if pc := f.PriceColumns; pc.Any() {
			in.Prices = &catalog.PriceInput{HasPrice: pc.Price, HasFloor: pc.Floor, HasAllow: pc.Allow,
				Prices: catalog.Prices{Base: catalog.PriceCell{Price: p.Price, Floor: p.Floor}, Units: pricesBy[p.Code],
					AllowBelowFloor: p.AllowBelowFloor}}
		}
		out = append(out, in)
	}
	return out, rows
}
