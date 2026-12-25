package sales_test

import (
	"testing"

	"thuantien/internal/sales"
)

// Câu chuyện 10 của specs/003-khach-hang (quyết định 19, 20; FR-104): đổi trả hiện tiền hai bên còn thiếu
// nhau; khách lẻ trả xong mới lưu được phiếu [KH-01].

// Trả 2 cây (400.000), lấy 3 cây 250.000 (750.000): khách trả thêm 350.000.
func exchange(o *sales.Order, f *fx, cash, transfer int64) sales.ReturnInput {
	ln := f.line("SH-3X6-12", "cây", "3")
	ln.Price = i64(250000)
	return sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("2")}},
		NewLines: []sales.LineInput{ln}, Cash: cash, Transfer: transfer}
}

func TestKH10_2_KhachLeTraThieuKhongLuu(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	const msg = "Khách lẻ phải trả đủ 350.000 mới lưu được phiếu đổi trả"
	for _, c := range []struct{ cash, transfer int64 }{{0, 0}, {100000, 0}, {0, 349999}, {200000, 149999}} {
		_, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, c.cash, c.transfer))
		wantInputError(t, "khách lẻ trả thiếu", err, msg)
		p, _, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, c.cash, c.transfer))
		if err != nil || p.Blocked != msg || p.CustomerOwes() != 350000-c.cash-c.transfer || p.ShopOwes() != 0 {
			t.Errorf("xem trước trả %d+%d: %+v, %v", c.cash, c.transfer, p, err)
		}
	}
	if got := f.get(o.ID); len(got.Returns) != 0 || got.Debt != 0 {
		t.Fatalf("bị chặn mà vẫn ghi: %d phiếu, nợ %d", len(got.Returns), got.Debt)
	}
	// Trả đủ (chia hai hình thức, hoặc đưa dư được thối): lưu được, không nợ.
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, 200000, 150000)); err != nil {
		t.Fatalf("trả đủ: %v", err)
	}
	p, _, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, 500000, 0))
	if err != nil || p.Blocked != "" || p.CustomerOwes() != 0 || p.ChangeGiven != 150000 {
		t.Errorf("đưa dư: %+v, %v", p, err)
	}
	if got := f.get(o.ID); len(got.Returns) != 1 || got.Debt != 0 {
		t.Errorf("trả đủ: %d phiếu, nợ %d", len(got.Returns), got.Debt)
	}
}

func TestKH10_3_CoKhachTraThieuVanLuu(t *testing.T) {
	f := newFx(t)
	o := sh22Cust(f, 4400000)
	p, debt, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, 100000, 0))
	if err != nil || p.Blocked != "" || p.CustomerOwes() != 250000 || debt != 250000 {
		t.Errorf("xem trước có khách: %+v, nợ sau %d, %v", p, debt, err)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, exchange(o, f, 100000, 0)); err != nil {
		t.Fatal(err)
	}
	if got := f.get(o.ID); got.Debt != 250000 {
		t.Errorf("nợ đơn gốc %d, muốn 250.000", got.Debt)
	}
}

// 10.1, 10.4: chỉ trả hàng thì cửa hàng còn thiếu khách số hoàn; khách lẻ vẫn lưu được (cửa hàng hoàn đủ).
func TestKH10_1_CuaHangThieuKhach(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	in := sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: rat("2")}}}
	p, _, err := sales.PreviewReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in)
	if err != nil || p.Blocked != "" || p.ShopOwes() != 400000 || p.CustomerOwes() != 0 {
		t.Errorf("chỉ trả: %+v, %v", p, err)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, in); err != nil {
		t.Fatal(err)
	}
}
