package web

import (
	"net/http"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/purchasing"
)

// Trang Công nợ (specs/009-so-quy câu chuyện 6, bản vẽ 16 tab 6) [TC-01]: tab Khách (khách nợ mình), tab Nhà cung
// cấp (mình nợ NCC).

func (s *Server) debtRoutes() {
	s.route("GET /debts", auth.PermViewDebts, s.debtsPage)
}

type debtorRow struct {
	customers.Debtor
	Days int
}

type supDebtRow struct {
	purchasing.SupplierDebt
	Days int
}

type debtBookData struct {
	Tab       string // "customers" hoặc "suppliers"
	XLSX      string // nút "Xuất Excel" (010 câu chuyện 6)
	Q, Sort   string
	Customers []debtorRow
	Suppliers []supDebtRow
	Total     int64
}

// daysSince là số ngày từ ngày của t tới hôm nay (giờ Việt Nam).
func daysSince(t, now time.Time) int {
	d := func(x time.Time) time.Time {
		x = x.In(vnZone)
		return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(d(now).Sub(d(t)).Hours() / 24)
}

func (s *Server) debtsPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := debtBookData{Tab: "customers", Q: q.Get("q"), Sort: q.Get("sort")}
	now := s.Now()
	if q.Get("tab") == "suppliers" {
		d.Tab = "suppliers"
		list, err := purchasing.SupplierDebts(r.Context(), s.DB)
		if err != nil {
			s.serverError(w, "đọc công nợ nhà cung cấp", err)
			return
		}
		for _, x := range list {
			d.Suppliers = append(d.Suppliers, supDebtRow{SupplierDebt: x, Days: daysSince(x.OldestOn, now)})
			d.Total += x.Debt
		}
	} else {
		if d.Sort != "total" {
			d.Sort = ""
		}
		list, err := customers.Debtors(r.Context(), s.DB, d.Q, d.Sort == "total")
		if err != nil {
			s.serverError(w, "đọc công nợ khách", err)
			return
		}
		for _, x := range list {
			d.Customers = append(d.Customers, debtorRow{Debtor: x, Days: daysSince(x.OldestAt, now)})
			d.Total += x.Debt
		}
	}
	if wantXLSX(r) {
		s.exportDebtBook(w, r, d)
		return
	}
	d.XLSX = xlsxHref(r)
	s.render(w, r, http.StatusOK, "debts", "Công nợ", d)
}
