package web

import (
	"net/http"

	"thuantien/internal/auth"
)

// Trang Báo cáo (specs/010-bao-cao, bản vẽ 17) [QT-03]: Lợi nhuận, Bán hàng theo…, Chi phí, Sổ quỹ, Công nợ.
// Quyền "Xem báo cáo" (T1).

func (s *Server) reportRoutes() {
	s.route("GET /reports/{$}", auth.PermViewReports, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/reports/profit", http.StatusSeeOther)
	})
	s.route("GET /reports/profit", auth.PermViewReports, s.reportProfit)
}

func (s *Server) reportProfit(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "report_profit", "Lợi nhuận", nil)
}
