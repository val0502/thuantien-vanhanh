package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
)

// Bán hàng: phần máy chủ và trang tạm (specs/002-ban-hang-tai-quay contracts/man-hinh.md). Giao diện bán
// hàng thật làm ở đợt riêng trên cùng các địa chỉ.

func (s *Server) salesRoutes() {
	s.route("GET /sales/products", auth.PermSell, s.saleProducts)
	s.route("GET /sales", auth.PermSell, s.saleList)
	s.route("GET /sales/{id}", auth.PermSell, s.saleView)
	s.route("GET /sales/debts", auth.PermSell, s.salesDebts)
	s.route("POST /sales/{id}/receipts", auth.PermSell, s.saleReceipt)
	s.route("POST /sales/{id}/cancel", auth.PermCancelSale, s.saleCancel)
	s.draftRoutes()
	s.sellRoutes()
	s.printRoutes()
	s.bookingRoutes()
	s.returnRoutes()
}

// saleProductJSON là một hàng tìm thấy để bán, dạng JSON (cho test và đợt giao diện).
type saleProductJSON struct {
	ID       int64          `json:"id"`
	Code     string         `json:"code"`
	Name     string         `json:"name"`
	Attrs    string         `json:"attrs"`
	BaseUnit string         `json:"base_unit"`
	Units    []saleUnitJSON `json:"units"`
}

// saleUnitJSON là một đơn vị bán: unit_id 0 = đơn vị cơ bản; price null = chưa có giá lẻ; floor_price
// null = không giá sàn.
type saleUnitJSON struct {
	UnitID int64  `json:"unit_id"`
	Name   string `json:"name"`
	Price  *int64 `json:"price"`
	Floor  *int64 `json:"floor_price"`
}

// saleProducts: GET /sales/products?q= tìm hàng để bán (tiêu chí 2.1). Accept: application/json thì
// trả JSON, không thì mảnh HTML.
func (s *Server) saleProducts(w http.ResponseWriter, r *http.Request) {
	hits, err := sales.SearchProducts(r.Context(), s.DB, r.URL.Query().Get("q"))
	if err != nil {
		s.serverError(w, "tìm hàng để bán", err)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		out := make([]saleProductJSON, len(hits))
		for i, h := range hits {
			out[i] = saleProductJSON{ID: h.ID, Code: h.Code, Name: h.Name, Attrs: h.Attrs, BaseUnit: h.BaseUnit,
				Units: make([]saleUnitJSON, len(h.Units))}
			for j, u := range h.Units {
				out[i].Units[j] = saleUnitJSON{UnitID: u.UnitID, Name: u.UnitName, Price: u.Price, Floor: u.Floor}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "sale_products", "results", "Tìm hàng để bán", hits)
}
