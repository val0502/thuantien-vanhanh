package testkit

import (
	"context"
	"testing"
)

// Autovacuum chạy giữa lúc một test giữ danh mục mẫu chưa commit thì ghi thống kê "N trang, 0 dòng": máy lập
// kế hoạch như bảng một dòng, câu tìm hàng chạy hàng phút (làm lại được 23/12/2026: 43 ms thành hơn 9 phút).
// Test chỉ ghi trong giao dịch rồi hủy, nên các bảng của schema test tắt autovacuum.
func TestPool_TatAutovacuum(t *testing.T) {
	p := Pool(t)
	rows, err := p.Query(context.Background(), `SELECT c.relname FROM pg_class c
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind = 'r'
		  AND NOT coalesce('autovacuum_enabled=false' = ANY(c.reloptions), false)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var on []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		on = append(on, n)
	}
	if len(on) > 0 {
		t.Errorf("bảng còn bật autovacuum: %v", on)
	}
	var total int
	if err := p.QueryRow(context.Background(), `SELECT count(*) FROM pg_class WHERE relnamespace = current_schema()::regnamespace AND relkind = 'r'`).Scan(&total); err != nil || total < 10 {
		t.Fatalf("schema test có %d bảng (%v): truy vấn sai schema", total, err)
	}
}
