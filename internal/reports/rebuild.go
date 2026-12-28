package reports

import (
	"context"
	"fmt"
	"sort"

	"thuantien/internal/db"
)

// Tính lại số liệu báo cáo (specs/010-bao-cao T13, T015) [QT-03]: report_sales, report_charges do trigger giữ trong cùng
// giao dịch với chứng từ; lệnh thuantien reports rebuild tính lại toàn bộ từ chứng từ gốc, --check chỉ báo chỗ lệch.

// snapshotSQL: mỗi dòng của hai bảng thành khóa (bảng, đơn, dòng) và giá trị, để so trước và sau khi tính lại.
const snapshotSQL = `SELECT 'report_sales', order_id, sale_line_id::text || '/' || coalesce(return_line_id::text, '-'),
		concat_ws('|', day, product_id, category_id, customer_id, contractor_id, seller_id, base_qty::text, revenue, cost)
	FROM report_sales
	UNION ALL
	SELECT 'report_charges', order_id, coalesce(return_id::text, '-'), concat_ws('|', day, customer_id, contractor_id, seller_id, amount)
	FROM report_charges`

type snapRow struct {
	table string
	order int64
	key   string
}

func snapshot(ctx context.Context, c db.Conn) (map[snapRow]string, error) {
	rows, err := c.Query(ctx, snapshotSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[snapRow]string{}
	for rows.Next() {
		var k snapRow
		var v string
		if err := rows.Scan(&k.table, &k.order, &k.key, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// Check tính lại trong một giao dịch con rồi bỏ đi, trả các chỗ số đang giữ khác số tính từ chứng từ ("report_sales
// đơn 12 dòng 34/-: đang giữ …, tính lại …"). Không sửa gì.
func Check(ctx context.Context, c db.Conn) ([]string, error) {
	before, err := snapshot(ctx, c)
	if err != nil {
		return nil, err
	}
	tx, err := c.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT report_rebuild()`); err != nil {
		return nil, err
	}
	after, err := snapshot(ctx, tx)
	if err != nil {
		return nil, err
	}
	var diff []string
	show := func(v string, ok bool) string {
		if !ok {
			return "(không có)"
		}
		return v
	}
	for k, v := range before {
		if w, ok := after[k]; !ok || w != v {
			diff = append(diff, fmt.Sprintf("%s đơn %d dòng %s: đang giữ %s, tính lại %s", k.table, k.order, k.key, v, show(w, ok)))
		}
	}
	for k, w := range after {
		if _, ok := before[k]; !ok {
			diff = append(diff, fmt.Sprintf("%s đơn %d dòng %s: đang giữ (không có), tính lại %s", k.table, k.order, k.key, w))
		}
	}
	sort.Strings(diff)
	return diff, nil
}

// Rebuild xóa và tính lại toàn bộ số liệu báo cáo từ chứng từ gốc.
func Rebuild(ctx context.Context, c db.Conn) error {
	_, err := c.Exec(ctx, `SELECT report_rebuild()`)
	return err
}
