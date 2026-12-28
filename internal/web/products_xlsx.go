package web

import (
	"bytes"
	"math/big"
	"net/http"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// exportCatalog: GET, POST /catalog/export, nút "Xuất Excel" của trang Hàng hóa (specs/010-bao-cao câu chuyện 6, anh Dũng
// chốt 28/12/2026; FR-1011) [QT-05]: hàng theo exportIDs (đã chọn, hoặc khớp lọc, hoặc cả danh mục), cột như bảng đang
// xem của người xuất nhưng theo mẫu nhập: 4 cột bắt buộc luôn có, cột của mẫu mang tên cột mẫu, cột Đơn vị hiện thì có
// dòng đơn vị; cột không thuộc mẫu (Nhãn, Tồn, Giá vốn…) là cột chỉ xem, ghi sau cùng; cột người xem không có quyền
// không có. Cột Ảnh không xuất. File nhập lại được (cột vắng thì giữ nguyên, specs/001 câu chuyện 2).
func (s *Server) exportCatalog(w http.ResponseWriter, r *http.Request) {
	ids, all, bad, err := s.exportIDs(r)
	if bad != nil {
		http.Error(w, bad.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		s.serverError(w, "tìm hàng để xuất", err)
		return
	}
	n := len(ids)
	if all {
		if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM products WHERE deleted_at IS NULL`).Scan(&n); err != nil {
			s.serverError(w, "đếm hàng", err)
			return
		}
	}
	if n > exportMax {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	}
	var ps []*catalog.Product
	if all {
		ps, err = catalog.ListProducts(r.Context(), s.DB)
	} else {
		ps, err = catalog.ListProductsByID(r.Context(), s.DB, ids)
	}
	if err != nil {
		s.serverError(w, "đọc hàng để xuất", err)
		return
	}
	t, _, err := s.tableLayout(r)
	if err != nil {
		s.serverError(w, "đọc cách bày bảng", err)
		return
	}
	f := catalogfile.FromProducts(ps, s.baseURL(r))
	f.PriceColumns = catalogfile.PriceColumns{}
	f.Columns = map[string]bool{}
	u := currentUser(r)
	var view []column
	for _, c := range t.Cols {
		if c.Perm != "" && !auth.Can(u, c.Perm) {
			continue
		}
		if tc, ok := templateCols[c.Key]; ok {
			for _, x := range tc {
				f.Columns[x] = true
			}
			continue
		}
		if c.Key == "image" || c.Key == "name" || c.Key == "category" {
			continue
		}
		view = append(view, c)
		f.View = append(f.View, catalogfile.ViewCol{Label: c.Label, Kind: productViewKind(c)})
	}
	if len(view) > 0 {
		t.Cols = view
		rows := make([]catalog.ListRow, len(ps))
		hits := make([]catalog.Hit, len(ps))
		for i, p := range ps {
			hits[i] = catalog.Hit{ID: p.ID, Code: p.Code, Status: p.Status, MadeToOrder: p.MadeToOrder, Processed: len(p.Recipes) > 0}
			rows[i] = catalog.ListRow{Hit: &hits[i]}
		}
		if err := s.loadExtras(r.Context(), &t, rows); err != nil {
			s.serverError(w, "dữ liệu cột", err)
			return
		}
		f.ViewCells = map[string][]any{}
		for i := range hits {
			h := &hits[i]
			var e *catalog.RowExtra
			if t.Extras != nil {
				e = t.Extras[h.ID]
			}
			cells := make([]any, len(view))
			for j, c := range view {
				cells[j] = productCell(c, h, e)
			}
			f.ViewCells[h.Code] = cells
		}
	}
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		s.serverError(w, "ghi file Excel", err)
		return
	}
	s.sendFile(w, "hang-hoa", buf.Bytes())
}

// templateCols: cột của bảng Hàng hóa → cột của mẫu nhập (specs/001 contracts/mau-nhap-danh-muc.md). Cột Đơn vị: các
// cột của dòng đơn vị quy đổi (Đơn vị cơ bản là cột bắt buộc, luôn có).
var templateCols = map[string][]string{
	"unit":     {catalogfile.ColUnit, catalogfile.ColBigUnit, catalogfile.ColN, catalogfile.ColUnitBarcode, catalogfile.ColUnitOldCodes},
	"brand":    {catalogfile.ColBrand},
	"barcode":  {catalogfile.ColBarcode},
	"old_code": {catalogfile.ColOldCodes},
	"attrs":    {catalogfile.ColAttributes},
	"weight":   {catalogfile.ColWeight},
	"status":   {catalogfile.ColActive},
}

func productViewKind(c column) catalogfile.ViewKind {
	switch c.Key {
	case "created", "counted":
		return catalogfile.ViewDate
	case "booked", "stock":
		return catalogfile.ViewQty
	case "cost":
		return catalogfile.ViewMoney
	}
	return catalogfile.ViewText
}

func ratAny(r *big.Rat) any {
	if r == nil {
		return nil
	}
	f, _ := r.Float64()
	return f
}

// productCell là giá trị ô cột c của hàng h, như ô "cellin" của bảng (product_list.html) nhưng số là số, ngày là ngày.
func productCell(c column, h *catalog.Hit, e *catalog.RowExtra) any {
	switch c.Key {
	case "name":
		return h.Name
	case "category":
		return h.CategoryPath
	case "brand":
		return h.Brand
	case "unit":
		return h.BaseUnit
	case "tags":
		var tags []string
		if h.MadeToOrder {
			tags = append(tags, "hàng đặt")
		}
		if h.Processed {
			tags = append(tags, "chế biến")
		}
		if h.Status == "discontinued" {
			tags = append(tags, "đã ngừng")
		}
		return strings.Join(tags, ", ")
	case "attrs":
		return h.Attrs
	case "status":
		if h.Status == "discontinued" {
			return "Đã ngừng"
		}
		return "Đang kinh doanh"
	}
	if e == nil {
		return nil
	}
	if c.AttrID != 0 {
		return e.Attrs[c.AttrID]
	}
	switch c.Key {
	case "barcode":
		return strings.Join(e.Barcodes, ", ")
	case "old_code":
		return strings.Join(e.OldCodes, ", ")
	case "weight":
		if e.Weight == "" {
			return nil
		}
		return e.Weight + " kg"
	case "created":
		return e.CreatedAt
	case "booked":
		return ratAny(e.Booked)
	case "stock":
		return ratAny(e.Stock)
	case "cost":
		if h.Processed || e.Avg == nil {
			return nil
		}
		f, _ := e.Avg.Float64()
		return int64(f + 0.5)
	case "counted":
		if h.Processed || e.CountedOn == nil {
			return nil
		}
		return *e.CountedOn
	}
	return nil
}
