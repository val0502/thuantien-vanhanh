package sales_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
)

// FR-063 (đặc tả 001 FR-017): hàng đã có trên đơn bán không xóa được, lý do nêu mã đơn.
func TestFR063_HangDaBanKhongXoaDuoc(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1")}})
	err := catalog.DeleteProduct(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, sh.ID)
	var iu *catalog.InUseError
	if !errors.As(err, &iu) {
		t.Fatalf("xóa hàng đã bán: muốn *catalog.InUseError, có %v", err)
	}
	if want := "đã có trên đơn bán " + o.Code; !strings.Contains(iu.Error(), want) {
		t.Errorf("lý do = %q, muốn có %q", iu.Error(), want)
	}
	// Hàng chưa bán vẫn xóa được.
	if err := catalog.DeleteProduct(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, f.product("SH-3X6-14").ID); err != nil {
		t.Errorf("xóa hàng chưa bán: %v", err)
	}
}
