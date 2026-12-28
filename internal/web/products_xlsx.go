package web

import (
	"math/big"
	"net/http"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/xlsx"
)

// Xuất danh sách hàng theo cột đang hiện (specs/010-bao-cao câu chuyện 6.2, T12) [QT-05]: mọi hàng khớp lọc, mỗi hàng
// một dòng; cột người xem không có quyền (giá vốn) không có trong file. Cột ảnh không xuất.
func (s *Server) exportProducts(w http.ResponseWriter, r *http.Request, d productListData, t tableView) {
	u := currentUser(r)
	hits, err := catalog.Search(r.Context(), s.DB, d.query)
	if err != nil {
		s.serverError(w, "tìm hàng", err)
		return
	}
	if len(hits) > exportMax {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	}
	var cols []column
	for _, c := range t.Cols {
		if c.Key == "image" || c.Perm != "" && !auth.Can(u, c.Perm) {
			continue
		}
		cols = append(cols, c)
	}
	t.Cols = cols
	rows := make([]catalog.ListRow, len(hits))
	for i := range hits {
		rows[i] = catalog.ListRow{Hit: &hits[i]}
	}
	if err := s.loadExtras(r.Context(), &t, rows); err != nil {
		s.serverError(w, "dữ liệu cột", err)
		return
	}
	sh := xlsx.Sheet{Name: "Hàng hóa", Cols: []xlsx.Col{{Label: "Mã hàng"}}}
	if d.Q != "" {
		sh.Notes = append(sh.Notes, "Tìm: "+d.Q)
	}
	for _, c := range cols {
		sh.Cols = append(sh.Cols, xlsx.Col{Label: c.Label, Kind: productColKind(c)})
	}
	for i := range hits {
		h := &hits[i]
		var e *catalog.RowExtra
		if t.Extras != nil {
			e = t.Extras[h.ID]
		}
		row := []any{h.Code}
		for _, c := range cols {
			row = append(row, productCell(c, h, e))
		}
		sh.Rows = append(sh.Rows, row)
	}
	s.sendXLSX(w, r, "hang-hoa", sh)
}

func productColKind(c column) xlsx.Kind {
	switch c.Key {
	case "created", "counted":
		return xlsx.Date
	case "booked", "stock":
		return xlsx.Qty
	case "cost":
		return xlsx.Money
	}
	return xlsx.Text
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
