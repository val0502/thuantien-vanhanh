package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/pricing"
)

// Giá lẻ, giá sàn trong dòng mở chi tiết (specs/002-ban-hang-tai-quay câu chuyện 1; contracts/man-hinh.md
// "POST /products/{id}/prices", tab "Giá"). Mọi người xem; sửa cần edit_price.

func (s *Server) priceRoutes() {
	s.route("POST /products/{id}/prices", auth.PermEditPrice, s.pricesSave)
}

// priceTabData là tab Giá của một hàng.
type priceTabData struct {
	ProductID int64
	Path      string
	Rows      []priceRow
	Allow     bool
	CanEdit   bool
	Error     string
	Saved     bool
}

// priceRow là giá một đơn vị; Price, Floor là chữ hiển thị hoặc chữ người vừa gõ.
type priceRow struct {
	UnitID       int64 // 0 = đơn vị cơ bản
	Unit         string
	Price, Floor string
}

// priceTab dựng tab Giá từ hàng đã đọc (template product_row.html).
func priceTab(p *catalog.Product, canEdit bool) priceTabData {
	d := priceTabData{ProductID: p.ID, Path: "/products/" + strconv.FormatInt(p.ID, 10) + "/prices",
		Allow: p.Prices.AllowBelowFloor, CanEdit: canEdit}
	d.Rows = append(d.Rows, priceRow{Unit: p.BaseUnit, Price: catalog.MoneyText(p.Prices.Base.Price),
		Floor: catalog.MoneyText(p.Prices.Base.Floor)})
	for _, u := range p.Units {
		c := p.Prices.Units[u.Unit]
		d.Rows = append(d.Rows, priceRow{UnitID: u.ID, Unit: u.Unit, Price: catalog.MoneyText(c.Price), Floor: catalog.MoneyText(c.Floor)})
	}
	return d
}

func (s *Server) pricesSave(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && p.DeletedAt != nil {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	unitIDs, prices, floors := r.PostForm["unit"], r.PostForm["price"], r.PostForm["floor_price"]
	if len(unitIDs) != len(prices) || len(unitIDs) != len(floors) {
		http.Error(w, "số ô đơn vị, giá lẻ, giá sàn không khớp", http.StatusBadRequest)
		return
	}
	tab := priceTab(p, true)
	typed := map[int64][2]string{}
	var in []pricing.UnitPriceInput
	var msg string
	for i, raw := range unitIDs {
		uid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "đơn vị sai", http.StatusBadRequest)
			return
		}
		typed[uid] = [2]string{prices[i], floors[i]}
		price, err1 := catalogfile.ParsePrice(prices[i])
		floor, err2 := catalogfile.ParsePrice(floors[i])
		for _, e := range []error{err1, err2} {
			if e != nil && msg == "" {
				msg = "Ô giá sai: " + e.Error()
			}
		}
		in = append(in, pricing.UnitPriceInput{UnitID: uid, Price: price, Floor: floor})
	}
	var allow *bool
	if v := r.PostForm["allow_below_floor"]; len(v) > 0 {
		b := v[len(v)-1] == "1" // ô ẩn "0" rồi hộp chọn "1"
		allow = &b
	}
	if msg == "" {
		err = pricing.Set(r.Context(), s.DB, pricing.Op{User: currentUser(r)}, id, in, allow)
		var ie *pricing.InputError
		var fe *auth.ForbiddenError
		switch {
		case errors.As(err, &fe):
			s.forbidden(w, r, auth.PermEditPrice)
			return
		case errors.Is(err, pricing.ErrNoProduct):
			http.NotFound(w, r)
			return
		case errors.As(err, &ie):
			msg = ie.Msg
		case err != nil:
			s.serverError(w, "lưu giá", err)
			return
		}
	}
	if msg != "" {
		for i, row := range tab.Rows {
			if t, ok := typed[row.UnitID]; ok {
				tab.Rows[i].Price, tab.Rows[i].Floor = t[0], t[1]
			}
		}
		if allow != nil {
			tab.Allow = *allow
		}
		tab.Error = msg
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "product_row", "prices_block", p.Code, tab)
		return
	}
	if r.Header.Get("HX-Request") == "" {
		http.Redirect(w, r, "/products?"+url.Values{"q": {p.Code}, "status": {"all"}}.Encode(), http.StatusSeeOther)
		return
	}
	p, err = catalog.GetProduct(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	tab = priceTab(p, true)
	tab.Saved = true
	s.renderBlock(w, r, http.StatusOK, "product_row", "prices_block", p.Code, tab)
}
