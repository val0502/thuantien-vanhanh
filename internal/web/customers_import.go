package web

import (
	"errors"
	"net/http"

	"thuantien/internal/customers"
	"thuantien/internal/kiotviet"
)

// Câu chuyện 6 của specs/003-khach-hang: trang nhập danh sách khách KiotViet (một lần, vào ngày chốt; chỉ người
// quản lý khách). contracts/man-hinh.md "GET /customers/import", "POST /customers/import".

type custImportPage struct {
	Error  string
	Rows   []customers.RowError
	Done   int
	Others int // số khách đang có trong hệ thống (nhắc trước khi nhập)
}

func (s *Server) customerImportForm(w http.ResponseWriter, r *http.Request) {
	s.renderCustImport(w, r, http.StatusOK, custImportPage{})
}

func (s *Server) renderCustImport(w http.ResponseWriter, r *http.Request, status int, d custImportPage) {
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM customers`).Scan(&d.Others); err != nil {
		s.serverError(w, "đếm khách", err)
		return
	}
	s.render(w, r, status, "customers_import", "Nhập danh sách khách", d)
}

func (s *Server) customerImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, _, err := r.FormFile("file")
	if err != nil {
		s.renderCustImport(w, r, http.StatusBadRequest, custImportPage{Error: "Chưa chọn file hoặc file quá lớn."})
		return
	}
	defer file.Close()
	rows, err := kiotviet.ReadCustomers(file)
	if err != nil {
		s.renderCustImport(w, r, http.StatusUnprocessableEntity, custImportPage{Error: err.Error()})
		return
	}
	in := make([]customers.ImportRow, len(rows))
	for i, x := range rows {
		in[i] = customers.ImportRow{Line: x.Line, Code: x.Code, Name: x.Name, Phone: x.Phone, Address: x.Address,
			CreatedAt: x.CreatedAt, CreatedRaw: x.CreatedRaw}
	}
	n, err := customers.Import(r.Context(), s.DB, currentUser(r), s.Now(), in)
	var ie *customers.ImportError
	var inErr *customers.InputError
	switch {
	case errors.As(err, &ie):
		s.renderCustImport(w, r, http.StatusUnprocessableEntity, custImportPage{Error: "File có lỗi, chưa nhập khách nào. Sửa các dòng sau rồi gửi lại:", Rows: ie.Rows})
	case errors.As(err, &inErr):
		s.renderCustImport(w, r, http.StatusUnprocessableEntity, custImportPage{Error: inErr.Msg})
	case err != nil:
		s.serverError(w, "nhập khách", err)
	default:
		s.renderCustImport(w, r, http.StatusOK, custImportPage{Done: n})
	}
}
