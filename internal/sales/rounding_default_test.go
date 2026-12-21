package sales_test

import (
	"testing"

	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Mặc định không làm tròn (FR-014, FR-030; anh Dũng đổi 21/12/2026). Mỗi trường hợp ghi lỗi nó bắt.

// Đơn mới cài: khách cần trả đúng từng đồng, không có phần làm tròn, đơn ghi thiết lập 1 đ.
// Bắt: mặc định vẫn 100; làm tròn bị viết cứng ở đâu đó; đơn ghi sai thiết lập lúc lưu.
func TestLamTronMacDinh_DungTungDong(t *testing.T) {
	f := newFx(t)
	ln := f.line("TON-DASV-SLP-3D", "mét", "1")
	ln.Price = i64(1234567)
	o := f.get(f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln},
		Charges: []sales.ChargeInput{{Name: "Phụ xe", Amount: 50000}}}).ID)
	if o.AmountDue != 1284567 || o.RoundingAdj != 0 {
		t.Errorf("cần trả %d, làm tròn %d; muốn 1.284.567, 0", o.AmountDue, o.RoundingAdj)
	}
	if o.RoundingStep != 1 || o.RoundingMode != money.Down {
		t.Errorf("thiết lập lúc lưu %d %s; muốn 1 down", o.RoundingStep, o.RoundingMode)
	}
	// Trả đủ đúng số lẻ: hết nợ (bắt: nợ còn 67 đ vì cần trả bị làm tròn ở chỗ khác).
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1284567}); err != nil {
		t.Fatalf("thu đủ 1.284.567: %v", err)
	}
	if got := f.get(o.ID); got.Debt != 0 {
		t.Errorf("thu đủ còn nợ %d", got.Debt)
	}
	// Thu thêm 1 đ: từ chối (bắt: so sánh nợ lệch 1 đ ở biên).
	_, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 1})
	wantInputErr(t, err, "thu 1 đ khi đã hết nợ")
}

// Bước 1 đ với mọi kiểu làm tròn (lên, gần nhất) cũng không đổi số. Bắt: làm tròn lên cộng thêm 1 bước
// khi số đã chia hết (ceil sai), gần nhất làm tròn 0,5 đ của giảm %.
func TestLamTronMacDinh_MoiKieuKhongDoiSo(t *testing.T) {
	for _, mode := range []string{"down", "up", "nearest"} {
		t.Run(mode, func(t *testing.T) {
			f := newFx(t)
			if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyRoundingMode, mode); err != nil {
				t.Fatal(err)
			}
			ln := f.line("TON-DASV-SLP-3D", "mét", "1")
			ln.Price = i64(1234567)
			o := f.get(f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}}).ID)
			if o.AmountDue != 1234567 || o.RoundingAdj != 0 {
				t.Errorf("%s: cần trả %d, làm tròn %d; muốn 1.234.567, 0", mode, o.AmountDue, o.RoundingAdj)
			}
		})
	}
}

// Giảm đơn % ra số lẻ đồng: giảm làm tròn tới đồng theo luật giảm (FR-013), khách cần trả = tiền hàng −
// giảm, không có thêm phần làm tròn. Bắt: dòng "Làm tròn" ±1 đ giả do làm tròn hai lần.
func TestLamTronMacDinh_GiamPhanTram(t *testing.T) {
	f := newFx(t)
	ln := f.line("TON-DASV-SLP-3D", "mét", "1")
	ln.Price = i64(397100)
	o := f.get(f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, OrderDiscPct: rat("5")}).ID)
	if o.DiscountAmount != 19855 || o.AmountDue != 397100-19855 || o.RoundingAdj != 0 {
		t.Errorf("giảm %d, cần trả %d, làm tròn %d; muốn 19.855, 377.245, 0", o.DiscountAmount, o.AmountDue, o.RoundingAdj)
	}
}

// Phiếu đổi trả khách trả thêm: mặc định không làm tròn phần trả thêm. Bắt: phiếu đổi trả đọc thiết lập
// làm tròn riêng, cứng 100.
func TestLamTronMacDinh_DoiTraTraThem(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	r := f.mustRet(f.owner, o, "5", sales.ReturnInput{NewLines: []sales.LineInput{f.newLine("1", 1284567)}})
	if r.ExtraDue != 284567 || r.ExtraRoundingAdj != 0 {
		t.Errorf("khách trả thêm %d, làm tròn %d; muốn 284.567, 0", r.ExtraDue, r.ExtraRoundingAdj)
	}
	if got := f.get(o.ID); got.Debt != 284567 {
		t.Errorf("nợ đơn gốc %d, muốn 284.567", got.Debt)
	}
}
