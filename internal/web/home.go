package web

import (
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/reports"
)

// Trang chính (specs/010-bao-cao câu chuyện 1, T10, T11, bản vẽ 17 tab 0) [QT-03]: người có "Xem báo cáo" thấy số bán
// hàng, quỹ, công nợ, biểu đồ 14 ngày, hàng bán chạy, việc cần để ý; người khác thấy bản rút gọn việc của mình.

type homeView struct {
	H     *reports.Home
	Chart *chartData
}

var weekdayName = [...]string{"chủ nhật", "thứ hai", "thứ ba", "thứ tư", "thứ năm", "thứ sáu", "thứ bảy"}

// DayText: "thứ hai 28/12/2026".
func (v homeView) DayText() string {
	return weekdayName[v.H.Today.Weekday()] + " " + v.H.Today.Format("02/01/2006")
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	h, err := reports.LoadHome(r.Context(), s.DB, currentUser(r), s.Now(), r.URL.Query().Get("k"))
	if err != nil {
		s.serverError(w, "đọc trang chính", err)
		return
	}
	v := homeView{H: h}
	if h.Full {
		c := &chartData{Kind: "cols", Series: []chartSeries{{Name: "Doanh thu"}, {Name: "Lãi gộp", Color: 1}}}
		for _, d := range h.Days {
			c.Labels = append(c.Labels, d.Label)
			c.Series[0].Values = append(c.Series[0].Values, d.Revenue)
			c.Series[1].Values = append(c.Series[1].Values, d.Gross)
		}
		v.Chart = c
	}
	s.render(w, r, http.StatusOK, "home", "Trang chính", v)
}

// landing là trang vào sau đăng nhập (T11): có "Xem báo cáo" → Trang chính; có "Bán hàng" → màn Bán hàng; còn lại →
// Chờ giao nếu mở được, không thì Trang chính rút gọn (ghi khi làm câu chuyện 1.7, chờ anh Dũng quyết).
func landing(u *auth.User) string {
	switch {
	case auth.Can(u, auth.PermViewReports):
		return "/"
	case auth.Can(u, auth.PermSell):
		return "/sell"
	case auth.Can(u, auth.PermView): // thủ kho: Chờ giao chỉ xem (specs/010-bao-cao T11, FR-1012)
		return "/deliveries"
	}
	return "/"
}
