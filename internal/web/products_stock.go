package web

import (
	"errors"
	"net/http"
	"strconv"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
)

// Tab Tồn kho ở chi tiết hàng (specs/006-nhap-hang câu chuyện 6 tiêu chí 3): tồn hiện tại và sổ kho mới trước.

const stockHistoryLimit = 50

var moveKinds = map[inventory.Kind]string{
	inventory.KindPurchase:       "Nhập hàng",
	inventory.KindPurchaseCancel: "Hủy phiếu nhập",
	inventory.KindSale:           "Bán",
	inventory.KindSaleCancel:     "Hủy hóa đơn",
	inventory.KindReturn:         "Đổi trả",
	inventory.KindCount:          "Kiểm kho",
}

type moveRow struct {
	E     inventory.Entry
	Kind  string
	Qty   string
	After string
}

type stockView struct {
	Product   *catalog.Product
	Processed bool
	Qty       string
	Rows      []moveRow
	More      bool
}

func (s *Server) productStock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	p, err := catalog.GetProduct(ctx, s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && p.DeletedAt != nil && !auth.Can(currentUser(r), auth.PermAdmin) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	v := stockView{Product: p, Processed: p.IsProcessed()}
	if !v.Processed {
		lv, err := inventory.Stock(ctx, s.DB, []int64{id})
		if err != nil {
			s.serverError(w, "đọc tồn", err)
			return
		}
		v.Qty = pnShow(lv[id].Qty)
		list, err := inventory.History(ctx, s.DB, id, stockHistoryLimit+1)
		if err != nil {
			s.serverError(w, "đọc sổ kho", err)
			return
		}
		if len(list) > stockHistoryLimit {
			list, v.More = list[:stockHistoryLimit], true
		}
		for _, e := range list {
			q := pnShow(e.Qty)
			if e.Qty.Sign() > 0 {
				q = "+" + q
			}
			v.Rows = append(v.Rows, moveRow{E: e, Kind: moveKinds[e.Kind], Qty: q, After: pnShow(e.QtyAfter)})
		}
	}
	if isHX(r) {
		s.renderBlock(w, r, http.StatusOK, "product_stock", "stock", "", v)
		return
	}
	s.render(w, r, http.StatusOK, "product_stock", "Tồn kho "+p.Code, v)
}
