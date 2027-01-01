package sales_test

import (
	"fmt"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 4 của specs/003-khach-hang, tiêu chí 4.3–4.5: thu nợ theo khách (TC-03; research R7) [KH-01].

// debtTo lập (bằng sales.Create, giờ f.now, muộn dần một phút) một đơn SH-3X6-12 1 cây giá price cho khách
// cust, khách trả cash: còn nợ price - cash.
func (f *fx) debtTo(cust int64, price, cash int64) *sales.Order {
	f.t.Helper()
	f.now = f.now.Add(time.Minute)
	o, err := sales.Create(f.ctx, f.tx, f.staff, f.now, sales.OrderInput{CustomerID: cust,
		Lines: []sales.LineInput{{ProductID: f.product("SH-3X6-12").ID, Qty: units.MustDecimal("1"), Price: &price}}, Cash: cash})
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func (f *fx) debtOf(orderID int64) int64 {
	f.t.Helper()
	o, err := sales.Get(f.ctx, f.tx, orderID)
	if err != nil {
		f.t.Fatal(err)
	}
	return o.Debt
}

func (f *fx) receiptCount() int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM receipts`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func allocText(as []sales.Allocation) string {
	var p []string
	for _, a := range as {
		p = append(p, a.Code+" "+strconv.FormatInt(a.Amount, 10))
	}
	return strings.Join(p, " · ")
}

func TestKH4_3_ThuCuTruoc(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	o1 := f.debtTo(a.ID, 300000, 100000) // nợ 200.000, cũ nhất
	o2 := f.debtTo(a.ID, 500000, 0)      // nợ 500.000
	paid := f.debtTo(a.ID, 100000, 100000)
	o3 := f.debtTo(a.ID, 400000, 0) // nợ 400.000
	b := f.cust("Chủ nhà B", false)
	ob := f.debtTo(b.ID, 900000, 0)

	debts, err := sales.CustomerDebtOrders(f.ctx, f.tx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(debts) != 3 || debts[0].ID != o1.ID || debts[1].ID != o2.ID || debts[2].ID != o3.ID || debts[0].Debt != 200000 {
		t.Fatalf("đơn còn nợ của A = %+v; muốn o1, o2, o3 cũ trước (không có đơn đã trả đủ %s)", debts, paid.Code)
	}

	// Không tick: 450.000 trừ o1 hết 200.000, o2 250.000; o3 không đụng.
	plan, err := sales.PlanCustomerReceipt(debts, nil, 450000)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := allocText(plan), o1.Code+" 200000 · "+o2.Code+" 250000"; got != want {
		t.Errorf("Sẽ trừ = %q, muốn %q", got, want)
	}
	rs, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 450000})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].OrderID != o1.ID || rs[0].Amount != 200000 || rs[1].OrderID != o2.ID || rs[1].Amount != 250000 {
		t.Fatalf("phiếu thu = %+v; muốn khớp dòng Sẽ trừ", rs)
	}
	if f.debtOf(o1.ID) != 0 || f.debtOf(o2.ID) != 250000 || f.debtOf(o3.ID) != 400000 || f.debtOf(ob.ID) != 900000 {
		t.Errorf("nợ sau thu: o1 %d, o2 %d, o3 %d, đơn B %d", f.debtOf(o1.ID), f.debtOf(o2.ID), f.debtOf(o3.ID), f.debtOf(ob.ID))
	}

	// Tick o3 và o2 (thứ tự tick ngược): trừ theo cũ trước, chỉ các đơn đã tick: o2 250.000 rồi o3 50.000.
	plan, err = sales.PlanCustomerReceipt(mustDebts(t, f, a.ID), []int64{o3.ID, o2.ID}, 300000)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := allocText(plan), o2.Code+" 250000 · "+o3.Code+" 50000"; got != want {
		t.Errorf("Sẽ trừ (tick) = %q, muốn %q", got, want)
	}
	// Tick chỉ o3: không đụng o2 dù o2 cũ hơn.
	rs, err = sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodTransfer, Amount: 100000, Orders: []int64{o3.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 || rs[0].OrderID != o3.ID || rs[0].Method != sales.MethodTransfer || f.debtOf(o2.ID) != 250000 || f.debtOf(o3.ID) != 300000 {
		t.Errorf("tick o3: %+v; nợ o2 %d, o3 %d", rs, f.debtOf(o2.ID), f.debtOf(o3.ID))
	}
}

func mustDebts(t *testing.T, f *fx, cust int64) []sales.DebtOrder {
	t.Helper()
	d, err := sales.CustomerDebtOrders(f.ctx, f.tx, cust)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// 4.4 và biên: thu quá nợ, số tiền 0 / âm, tick đơn của khách khác hoặc đơn không còn nợ, khách không có:
// từ chối, không phiếu nào.
func TestKH4_4_TuChoi(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	o1 := f.debtTo(a.ID, 300000, 100000) // nợ 200.000
	o2 := f.debtTo(a.ID, 500000, 400000) // nợ 100.000
	paid := f.debtTo(a.ID, 100000, 100000)
	b := f.cust("Chủ nhà B", false)
	ob := f.debtTo(b.ID, 900000, 0)
	before := f.receiptCount()

	for _, tc := range []struct {
		name   string
		cust   int64
		in     sales.CustomerReceiptInput
		want   string
		notFnd bool
	}{
		{"quá tổng nợ", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 300001}, "Thu 300.001 lớn hơn số còn nợ 300.000", false},
		{"quá nợ đơn đã tick", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 150000, Orders: []int64{o2.ID}}, "Thu 150.000 lớn hơn số còn nợ 100.000", false},
		{"0 đồng", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 0}, "Số tiền thu phải lớn hơn 0 đồng", false},
		{"âm", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: -5}, "Số tiền thu phải lớn hơn 0 đồng", false},
		{"hình thức lạ", a.ID, sales.CustomerReceiptInput{Method: "the", Amount: 1000}, "Hình thức thu phải là tiền mặt hoặc chuyển khoản", false},
		{"tick đơn của khách khác", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 1000, Orders: []int64{o1.ID, ob.ID}}, ob.Code + " không phải đơn còn nợ của " + a.Code, false},
		{"tick đơn đã trả đủ", a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 1000, Orders: []int64{paid.ID}}, paid.Code + " không phải đơn còn nợ của " + a.Code, false},
		{"khách không có", 999999, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 1000}, "", true},
	} {
		_, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, tc.cust, tc.in)
		var ie *sales.InputError
		switch {
		case tc.notFnd && !errors.Is(err, customers.ErrNotFound):
			t.Errorf("%s: lỗi %v, muốn không có khách", tc.name, err)
		case !tc.notFnd && (!errors.As(err, &ie) || !strings.Contains(ie.Msg, tc.want)):
			t.Errorf("%s: lỗi %v, muốn %q", tc.name, err, tc.want)
		}
	}
	// Khách không còn nợ.
	c := f.cust("Chủ nhà C", false)
	if _, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, c.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 1000}); err == nil ||
		!strings.Contains(err.Error(), c.Code+" không còn nợ") {
		t.Errorf("khách không nợ: %v", err)
	}
	if n := f.receiptCount(); n != before {
		t.Errorf("bị từ chối mà vẫn lưu %d phiếu", n-before)
	}
	if f.debtOf(o1.ID) != 200000 || f.debtOf(o2.ID) != 100000 {
		t.Errorf("bị từ chối mà nợ đổi: %d, %d", f.debtOf(o1.ID), f.debtOf(o2.ID))
	}
	// Không có quyền bán hàng: từ chối.
	var fe *auth.ForbiddenError
	if _, err := sales.AddCustomerReceipt(f.ctx, f.tx, &auth.User{ID: f.staff.ID, Role: "khac"}, f.now, a.ID,
		sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 1000}); !errors.As(err, &fe) {
		t.Errorf("không quyền: %v", err)
	}
}

// 4.5: trừ vào 2 đơn thì 2 phiếu TN, cùng lúc, cùng hình thức, mỗi phiếu gắn đúng một đơn; đơn hủy, đơn đã trả
// hàng giảm nợ tính đúng.
func TestKH4_5_MoiDonMotPhieu(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	o1 := f.debtTo(a.ID, 300000, 0) // sẽ hủy
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, o1.ID, sales.CancelInput{Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	o2 := f.debtTo(a.ID, 400000, 0)
	o3 := f.debtTo(a.ID, 250000, 0)
	debts := mustDebts(t, f, a.ID)
	if len(debts) != 2 || debts[0].ID != o2.ID {
		t.Fatalf("đơn hủy vẫn tính nợ: %+v", debts)
	}
	rs, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodTransfer, Amount: 650000})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Code == rs[1].Code || !strings.HasPrefix(rs[0].Code, "TN") || !strings.HasPrefix(rs[1].Code, "TN") ||
		rs[0].Method != sales.MethodTransfer || rs[1].Method != sales.MethodTransfer || !rs[0].CreatedAt.Equal(rs[1].CreatedAt) ||
		rs[0].OrderID != o2.ID || rs[1].OrderID != o3.ID {
		t.Fatalf("phiếu = %+v; muốn 2 phiếu TN khác mã, cùng giờ, cùng chuyển khoản, đơn o2 rồi o3", rs)
	}
	for _, o := range []*sales.Order{o2, o3} {
		got, _ := sales.Get(f.ctx, f.tx, o.ID)
		if got.Debt != 0 || len(got.Receipts) != 1 {
			t.Errorf("%s: nợ %d, %d phiếu; muốn 0, 1", o.Code, got.Debt, len(got.Receipts))
		}
	}
}

// Biên: đơn đã trả hàng vào nợ thì số còn nợ (và cách chia) theo số đã giảm.
func TestKH4_TraHangGiamNo(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	price := int64(200000)
	f.now = f.now.Add(time.Minute)
	o1, err := sales.Create(f.ctx, f.tx, f.staff, f.now, sales.OrderInput{CustomerID: a.ID,
		Lines: []sales.LineInput{{ProductID: f.product("SH-3X6-12").ID, Qty: units.MustDecimal("3"), Price: &price}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o1.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o1.Lines[0].ID, Qty: units.MustDecimal("1")}}}); err != nil {
		t.Fatal(err)
	}
	o2 := f.debtTo(a.ID, 100000, 0)
	plan, err := sales.PlanCustomerReceipt(mustDebts(t, f, a.ID), nil, 450000)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := allocText(plan), o1.Code+" 400000 · "+o2.Code+" 50000"; got != want {
		t.Errorf("Sẽ trừ = %q, muốn %q (đơn 1 còn nợ 400.000 sau trả hàng)", got, want)
	}
}

// Biên: hai người thu nợ một khách cùng lúc: khóa đơn trước khi đọc nợ, người sau không trừ quá nợ.
func TestKH4_HaiNguoiCungThu(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, pool, "chu_thu", "mat-khau-dai-2", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	a, err := customers.Create(ctx, pool, owner, time.Now(), customers.Input{Name: "Chủ nhà A", Phone: fmt.Sprintf("0919%06d", time.Now().UnixNano()/1000%1000000)})
	if err != nil {
		t.Fatal(err)
	}
	price := int64(200000)
	for i := 0; i < 2; i++ {
		if _, err := sales.Create(ctx, pool, staff, time.Now().Add(time.Duration(i)*time.Minute), sales.OrderInput{CustomerID: a.ID,
			Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("1"), Price: &price}}}); err != nil {
			t.Fatal(err)
		}
	}
	thu := func(c db.Conn) error {
		_, err := sales.AddCustomerReceipt(ctx, c, staff, time.Now(), a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 300000})
		return err
	}
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	if err := thu(tx1); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- thu(pool) }()
	select {
	case err := <-done:
		t.Fatalf("người thứ hai không chờ người đầu (lỗi %v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	err = <-done
	var ie *sales.InputError
	if !errors.As(err, &ie) || !strings.Contains(ie.Msg, "lớn hơn số còn nợ 100.000") {
		t.Errorf("người thứ hai: %v; muốn từ chối vì chỉ còn nợ 100.000", err)
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount), 0) FROM receipts`).Scan(&total); err != nil || total != 300000 {
		t.Errorf("tổng đã thu %d (%v), muốn 300.000", total, err)
	}
}

// 4.7 (quyết định 21): lưu kèm cách chia đã hiện; người khác vừa thu làm cách chia khác thì không lưu.
func TestKH4_7_CachChiaVuaDoi(t *testing.T) {
	f := newFx(t)
	a := f.cust("Khách hai đơn", false)
	o1 := f.debtTo(a.ID, 300000, 0)
	o2 := f.debtTo(a.ID, 200000, 0)
	debts, err := sales.CustomerDebtOrders(f.ctx, f.tx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := sales.PlanCustomerReceipt(debts, nil, 400000)
	if err != nil {
		t.Fatal(err)
	}
	shown := sales.PlanKey(plan)
	if want := strconv.FormatInt(o1.ID, 10) + ":300000," + strconv.FormatInt(o2.ID, 10) + ":100000"; shown != want {
		t.Fatalf("PlanKey %q, muốn %q", shown, want)
	}
	// Người khác thu 100.000 vào đơn cũ nhất: cùng 400.000 giờ chia 200.000 + 200.000.
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o1.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	_, err = sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 400000, Expect: shown})
	if !errors.Is(err, sales.ErrPlanChanged) || err.Error() != "Nợ của khách vừa đổi, xem lại" {
		t.Fatalf("cách chia đổi: %v", err)
	}
	if f.debtOf(o1.ID) != 200000 || f.debtOf(o2.ID) != 200000 {
		t.Errorf("bị chặn mà vẫn trừ: %d, %d", f.debtOf(o1.ID), f.debtOf(o2.ID))
	}
	// Nợ giờ ít hơn số đã gõ (đã hiện cách chia cho 500.000 khi còn nợ 500.000): cũng là nợ vừa đổi.
	_, err = sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 500000,
		Expect: strconv.FormatInt(o1.ID, 10) + ":300000," + strconv.FormatInt(o2.ID, 10) + ":200000"})
	if !errors.Is(err, sales.ErrPlanChanged) {
		t.Errorf("nợ giờ ít hơn số gõ: %v, muốn ErrPlanChanged", err)
	}
	// Cách chia khớp, hoặc không gửi cách chia (client cũ): lưu.
	debts, _ = sales.CustomerDebtOrders(f.ctx, f.tx, a.ID)
	plan, _ = sales.PlanCustomerReceipt(debts, nil, 300000)
	if _, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 300000, Expect: sales.PlanKey(plan)}); err != nil {
		t.Fatal(err)
	}
	if _, err := sales.AddCustomerReceipt(f.ctx, f.tx, f.staff, f.now, a.ID, sales.CustomerReceiptInput{Method: sales.MethodCash, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	if f.debtOf(o1.ID) != 0 || f.debtOf(o2.ID) != 0 {
		t.Errorf("còn nợ: %d, %d", f.debtOf(o1.ID), f.debtOf(o2.ID))
	}
}
