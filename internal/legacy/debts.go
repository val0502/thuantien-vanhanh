package legacy

import (
	"context"
	"sort"

	"thuantien/internal/db"
)

// DebtDiff: nợ một khách lệch giữa file KiotViet (Want) và hệ thống (Got).
type DebtDiff struct {
	Code      string
	Want, Got int64
}

// DebtCheck là kết quả so nợ (câu chuyện 2.2).
type DebtCheck struct {
	Match int
	Diffs []DebtDiff // theo mã
}

// CompareDebts so nợ từng khách trên hệ thống với want (mã khách → nợ theo file khách KiotViet). Khách trên hệ thống
// còn nợ mà không có trong file cũng là lệch (file 0).
func CompareDebts(ctx context.Context, c db.Conn, want map[string]int64) (*DebtCheck, error) {
	rows, err := c.Query(ctx, `SELECT cu.code, sum(b.debt)::bigint FROM sale_order_balances b JOIN sale_orders o ON o.id = b.order_id
		JOIN customers cu ON cu.id = o.customer_id GROUP BY cu.code`)
	if err != nil {
		return nil, err
	}
	got := map[string]int64{}
	for rows.Next() {
		var code string
		var d int64
		if err := rows.Scan(&code, &d); err != nil {
			rows.Close()
			return nil, err
		}
		got[code] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	r := &DebtCheck{}
	for code, w := range want {
		if got[code] == w {
			r.Match++
		} else {
			r.Diffs = append(r.Diffs, DebtDiff{Code: code, Want: w, Got: got[code]})
		}
	}
	for code, g := range got {
		if _, ok := want[code]; !ok && g != 0 {
			r.Diffs = append(r.Diffs, DebtDiff{Code: code, Got: g})
		}
	}
	sort.Slice(r.Diffs, func(i, j int) bool { return r.Diffs[i].Code < r.Diffs[j].Code })
	return r, nil
}
