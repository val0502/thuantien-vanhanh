package sales_test

import (
	"testing"

	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// 8.2 (phần đơn cũ) và trường hợp biên "đổi thiết lập làm tròn giữa lúc lập": đơn dùng thiết lập lúc
// lưu; đơn đã lưu giữ số cũ (FR-031, constitution XIII).
func TestUS8_AC2_DonCu(t *testing.T) {
	f := newFx(t)
	f.round100()
	ln := f.line("TON-DASV-SLP-3D", "mét", "1")
	ln.Price = i64(1234567)
	in := sales.OrderInput{Lines: []sales.LineInput{ln}}
	old := f.mustCreate(f.staff, in)
	for k, v := range map[string]string{settings.KeyRoundingStep: "1000", settings.KeyRoundingMode: "up"} {
		if err := settings.Set(f.ctx, f.tx, f.owner, k, v); err != nil {
			t.Fatal(err)
		}
	}
	fresh := f.mustCreate(f.staff, in)
	if o := f.get(old.ID); o.AmountDue != 1234500 || o.RoundingAdj != -67 || o.RoundingStep != 100 || o.RoundingMode != money.Down {
		t.Errorf("đơn cũ = %d (%d, %d %s), muốn giữ 1.234.500 (−67, 100 down)", o.AmountDue, o.RoundingAdj, o.RoundingStep, o.RoundingMode)
	}
	if o := f.get(fresh.ID); o.AmountDue != 1235000 || o.RoundingAdj != 433 || o.RoundingStep != 1000 || o.RoundingMode != money.Up {
		t.Errorf("đơn mới = %d (%d, %d %s), muốn 1.235.000 (+433, 1000 up)", o.AmountDue, o.RoundingAdj, o.RoundingStep, o.RoundingMode)
	}
}
