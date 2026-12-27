package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

// Sổ địa chỉ giao của khách (specs/008-so-dia-chi-giao, bản vẽ 15) [GH-08]: danh sách cho khung chọn địa chỉ, thêm
// từ khung chọn. Sửa, xóa ở khung chi tiết khách (customers_page.go).

func (s *Server) addressRoutes() {
	s.route("GET /customers/{id}/addresses", auth.PermSell, s.customerAddresses)
	s.route("POST /customers/{id}/addresses", auth.PermSell, s.customerAddressAdd)
	s.route("POST /customers/{id}/addresses/{aid}", auth.PermSell, s.customerAddressEdit)
	s.route("POST /customers/{id}/addresses/{aid}/delete", auth.PermSell, s.customerAddressDelete)
}

// addrForm: chữ đã gõ ở dòng sửa (ID) hoặc dòng thêm (ID 0) của mục Địa chỉ giao, giữ lại khi báo lỗi.
type addrForm struct {
	ID             int64
	Address, Phone string
}

// bookRows: các dòng sổ cho mục Địa chỉ giao (không gồm địa chỉ của khách, câu chuyện 2 tiêu chí 7).
func bookRows(ctx context.Context, s *Server, custID int64) ([]delivery.Address, error) {
	list, err := delivery.Book(ctx, s.DB, custID, "")
	out := list[:0]
	for _, a := range list {
		if !a.FromCustomer {
			out = append(out, a)
		}
	}
	return out, err
}

// addrFail trả lỗi sửa, thêm, xóa ở khung chi tiết khách; true nếu đã trả.
func (s *Server) addrFail(w http.ResponseWriter, r *http.Request, id int64, f *addrForm, err error) bool {
	var ie *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil:
		return false
	case errors.Is(err, delivery.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie):
		s.renderCustDetail(w, r, http.StatusUnprocessableEntity, id, custDetailData{Error: ie.Msg, AddrForm: f})
	default:
		s.serverError(w, "sổ địa chỉ giao", err)
	}
	return true
}

// customerAddressEdit: POST /customers/{id}/addresses/{aid} sửa một dòng sổ (câu chuyện 2 tiêu chí 2).
func (s *Server) customerAddressEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	aid, ok := pathID(w, r, "aid")
	if !ok {
		return
	}
	f := &addrForm{ID: aid, Address: r.PostFormValue("address"), Phone: r.PostFormValue("phone")}
	if s.addrFail(w, r, id, f, delivery.UpdateAddress(r.Context(), s.DB, currentUser(r), id, aid, f.Address, f.Phone)) {
		return
	}
	s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{Notice: "Đã sửa địa chỉ giao"})
}

// customerAddressDelete: POST /customers/{id}/addresses/{aid}/delete xóa một dòng sổ (câu chuyện 2 tiêu chí 3).
func (s *Server) customerAddressDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := custID(w, r)
	if !ok {
		return
	}
	aid, ok := pathID(w, r, "aid")
	if !ok {
		return
	}
	if s.addrFail(w, r, id, nil, delivery.DeleteAddress(r.Context(), s.DB, currentUser(r), id, aid)) {
		return
	}
	s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{Notice: "Đã xóa địa chỉ khỏi sổ"})
}

// customerExists: false thì đã trả 404.
func (s *Server) customerExists(w http.ResponseWriter, r *http.Request, id int64) bool {
	var ok bool
	if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1)`, id).Scan(&ok); err != nil {
		s.serverError(w, "đọc khách", err)
		return false
	}
	if !ok {
		http.NotFound(w, r)
	}
	return ok
}

// customerAddresses: GET /customers/{id}/addresses?q= các dòng sổ (mới trước, lọc theo q) và địa chỉ của khách
// (câu chuyện 1 tiêu chí 3, 4).
func (s *Server) customerAddresses(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok || !s.customerExists(w, r, id) {
		return
	}
	q := r.URL.Query().Get("q")
	list, err := delivery.Book(r.Context(), s.DB, id, q)
	if err != nil {
		s.serverError(w, "đọc sổ địa chỉ", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "addr_picks", "", struct {
		List []delivery.Address
		Q    string
	}{list, q})
}

// customerAddressAdd: POST /customers/{id}/addresses thêm địa chỉ vào sổ ngay (FR-802); trả JSON địa chỉ, SĐT đã
// lưu (dòng cũ nếu trùng) và lời báo để khung chọn điền vào ô giao. Sai ô: 422 lời báo chữ.
func (s *Server) customerAddressAdd(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	a, dup, err := delivery.AddAddress(r.Context(), s.DB, currentUser(r), id, r.PostFormValue("address"), r.PostFormValue("phone"))
	if r.PostFormValue("sec") == "1" { // từ mục Địa chỉ giao của khung chi tiết khách: trả lại khung (tiêu chí 2.4)
		if s.addrFail(w, r, id, &addrForm{Address: r.PostFormValue("address"), Phone: r.PostFormValue("phone")}, err) {
			return
		}
		msg := "Địa chỉ này đã có trong sổ"
		if !dup {
			code, err := customerCode(r.Context(), s, id)
			if err != nil {
				s.serverError(w, "đọc khách", err)
				return
			}
			msg = "Đã thêm vào sổ địa chỉ của " + code
		}
		s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{Notice: msg})
		return
	}
	var ie *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.Is(err, delivery.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
		return
	case errors.As(err, &ie):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(ie.Msg))
		return
	case err != nil:
		s.serverError(w, "thêm địa chỉ giao", err)
		return
	}
	code, err := customerCode(r.Context(), s, id)
	if err != nil {
		s.serverError(w, "đọc khách", err)
		return
	}
	msg := "Đã thêm vào sổ địa chỉ của " + code
	if dup {
		msg = "Địa chỉ này đã có trong sổ, đã chọn"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(map[string]any{"address": a.Address, "phone": a.Phone, "dup": dup, "message": msg}); err != nil {
		s.serverError(w, "ghi địa chỉ", err)
	}
}

func customerCode(ctx context.Context, s *Server, id int64) (string, error) {
	var code string
	err := s.DB.QueryRow(ctx, `SELECT code FROM customers WHERE id = $1`, id).Scan(&code)
	return code, err
}
