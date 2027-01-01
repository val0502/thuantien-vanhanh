package reports_test

import (
	"net/url"
	"testing"
	"time"

	"thuantien/internal/reports"
)

// specs/010-bao-cao SC-1002, T016 [QT-03]: 150.000 dòng số liệu bán hàng giả (3 năm), mở báo cáo hoặc đổi một ô lọc
// thì số mới tính xong dưới 2 giây. Chỉ chạy khi không có -short (chèn dữ liệu mất vài giây).
func TestSC1002_BaoCaoNhanh(t *testing.T) {
	if testing.Short() {
		t.Skip("đo tốc độ: chạy không -short")
	}
	f := newFx(t)
	// Bỏ khóa ngoài, khóa duy nhất trong giao dịch test (rollback sau) để chèn dòng giả không cần chứng từ.
	if _, err := f.tx.Exec(f.ctx, `DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT conname FROM pg_constraint WHERE conrelid = 'report_sales'::regclass AND contype IN ('f', 'u') LOOP
			EXECUTE 'ALTER TABLE report_sales DROP CONSTRAINT ' || quote_ident(r.conname);
		END LOOP; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO report_sales (day, order_id, sale_line_id, product_id, category_id, customer_id,
			contractor_id, seller_id, base_qty, revenue, cost)
		SELECT DATE '2024-01-01' + (g % 1095), g / 3, g, CASE WHEN g % 2 = 0 THEN $1::bigint ELSE $2::bigint END, NULL,
			CASE WHEN g % 4 = 0 THEN NULL ELSE $3::bigint END, CASE WHEN g % 5 = 0 THEN $4::bigint END, $5::bigint,
			1 + g % 7, 10000 + g % 90000, CASE WHEN g % 10 = 0 THEN NULL ELSE 8000 + g % 70000 END
		FROM generate_series(1, 150000) g`, f.pa, f.pb, f.cust, f.thau, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `ANALYZE report_sales`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, vn)
	for _, c := range []struct {
		name string
		q    url.Values
	}{
		{"lợi nhuận 3 năm theo tháng", url.Values{"from": {"2024-01-01"}, "to": {"2026-12-28"}, "by": {"month"}}},
		{"lợi nhuận 1 năm theo ngày", url.Values{"from": {"2026-01-01"}, "to": {"2026-12-28"}, "by": {"day"}}},
		{"lọc khách", url.Values{"from": {"2024-01-01"}, "to": {"2026-12-28"}, "by": {"month"}, "kh": {itoa(f.cust)}}},
		{"theo món", url.Values{"from": {"2024-01-01"}, "to": {"2026-12-28"}, "by": {"month"}, "theo": {"product"}}},
		{"theo khách, so lãi gộp", url.Values{"from": {"2024-01-01"}, "to": {"2026-12-28"}, "by": {"week"}, "theo": {"customer"}, "so": {"gross"}}},
	} {
		start := time.Now()
		flt, err := reports.ParseFilter(c.q, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reports.Profit(f.ctx, f.tx, flt); err != nil {
			t.Fatal(err)
		}
		bq, _ := reports.ParseBy(c.q)
		if _, err := reports.By(f.ctx, f.tx, flt, bq); err != nil {
			t.Fatal(err)
		}
		if _, err := reports.FilterOptions(f.ctx, f.tx, flt); err != nil {
			t.Fatal(err)
		}
		el := time.Since(start)
		t.Logf("%s: %v", c.name, el)
		if el > 2*time.Second {
			t.Errorf("%s: %v, quá 2 giây", c.name, el)
		}
	}
}
