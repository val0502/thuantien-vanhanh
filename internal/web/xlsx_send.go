package web

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"thuantien/internal/xlsx"
)

// Xuất Excel (specs/010-bao-cao câu chuyện 6, T12, FR-1008) [QT-05]: mọi danh sách nhận ?format=xlsx, cùng hàm lọc
// với trang, bỏ phân trang; tên file <trang>-<ngày>.xlsx; quá 50.000 dòng thì báo, không tải.

// exportMax là số dòng tối đa một file; test hạ xuống để thử câu báo.
var exportMax = xlsx.MaxRows

const tooManyRows = "Quá 50.000 dòng, lọc hẹp lại rồi xuất."

// wantXLSX: yêu cầu xin file Excel.
func wantXLSX(r *http.Request) bool { return r.URL.Query().Get("format") == "xlsx" }

// xlsxHref là đường dẫn trang hiện tại kèm format=xlsx (nút "Xuất Excel").
func xlsxHref(r *http.Request) string {
	q := url.Values{}
	for k, v := range r.URL.Query() {
		q[k] = append([]string(nil), v...)
	}
	q.Del("page")
	q.Set("format", "xlsx")
	return r.URL.Path + "?" + q.Encode()
}

// sendXLSX gửi s thành file name-<ngày hôm nay>.xlsx; quá exportMax dòng thì 422 kèm câu báo.
func (s *Server) sendXLSX(w http.ResponseWriter, r *http.Request, name string, sh xlsx.Sheet) {
	if len(sh.Rows) > exportMax {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	}
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, sh); errors.Is(err, xlsx.ErrTooMany) {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	} else if err != nil {
		s.serverError(w, "ghi file Excel", err)
		return
	}
	s.sendFile(w, name, buf.Bytes())
}

// sendFile gửi file Excel tên `name-<yyyy-mm-dd>.xlsx` (T12).
func (s *Server) sendFile(w http.ResponseWriter, name string, b []byte) {
	file := name + "-" + s.Now().In(vnZone).Format("2006-01-02") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b)
}

// ratio là a/b cho cột tỷ lệ (0.163 = 16,3%); b = 0 thì ô trống.
func ratio(a, b int64) any {
	if b == 0 {
		return nil
	}
	return float64(a) / float64(b)
}
