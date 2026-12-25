package sales_test

import (
	"testing"
	"time"

	"thuantien/internal/sales"
)

// SC-002 và tiêu chí 2.11: lưu đơn 28 dòng (hóa đơn dài nhất trong file mẫu) dưới 1 giây.
func TestSC002_Don28Dong(t *testing.T) { don28Dong(t) }

func TestUS2_AC11_Don28Dong(t *testing.T) { don28Dong(t) }

func don28Dong(t *testing.T) {
	f := newFx(t)
	rows, err := f.tx.Query(f.ctx, `SELECT id FROM products WHERE deleted_at IS NULL AND status = 'active' ORDER BY code LIMIT 28`)
	if err != nil {
		t.Fatal(err)
	}
	var in sales.OrderInput
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		in.Lines = append(in.Lines, sales.LineInput{ProductID: id, Qty: rat("2.5"), Price: i64(123456), Note: "ghi chú dòng"})
	}
	rows.Close()
	if len(in.Lines) != 28 {
		t.Fatalf("%d hàng, cần 28", len(in.Lines))
	}
	in.Charges = []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}
	in.OrderDiscPct = rat("2")
	start := time.Now()
	o, err := f.create(f.staff, in)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if took >= time.Second {
		t.Errorf("lưu đơn 28 dòng mất %v, muốn dưới 1 giây", took)
	}
	if got := f.get(o.ID); len(got.Lines) != 28 {
		t.Errorf("đơn có %d dòng, muốn 28", len(got.Lines))
	}
	t.Logf("lưu đơn 28 dòng: %v", took)
}
