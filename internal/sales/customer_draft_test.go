package sales_test

import (
	"fmt"
	"errors"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Tiêu chí nghiệm thu câu chuyện 2 phía máy chủ: khách, thầu trên nháp và hóa đơn (specs/003-khach-hang;
// FR-103; quyết định 2–4). Ô Thầu tự điền theo hóa đơn chưa hủy gần nhất của khách (research R8).

// nextPhone: số giả khác nhau cho mỗi khách tạo trong test (011: một số một khách).
var phoneSeq int

func nextPhone() string {
	phoneSeq++
	return fmt.Sprintf("0916%06d", phoneSeq)
}

func (f *fx) cust(name string, contractor bool) *customers.Customer {
	f.t.Helper()
	c, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: name, Phone: nextPhone(), IsContractor: contractor})
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fx) setCust(draftID, custID int64) error {
	return sales.SetDraftCustomer(f.ctx, f.tx, f.staff, f.now, draftID, custID)
}

func (f *fx) setThau(draftID, thauID int64) error {
	return sales.SetDraftContractor(f.ctx, f.tx, f.staff, f.now, draftID, thauID)
}

// sellTo bán 1 cây SH-3X6-12 trả đủ cho khách cust, thầu thau (0 = không); lần bán sau muộn hơn một phút.
func (f *fx) sellTo(cust, thau int64) *sales.Order {
	f.t.Helper()
	f.now = f.now.Add(time.Minute)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := f.setCust(d.ID, cust); err != nil {
		f.t.Fatal(err)
	}
	if err := f.setThau(d.ID, thau); err != nil {
		f.t.Fatal(err)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func refID(c *customers.Customer) int64 {
	if c == nil {
		return 0
	}
	return c.ID
}

func TestKH2_5_ThauTuDienTheoDonGanNhat(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	b := f.cust("Chủ nhà B", false)
	t1 := f.cust("Thầu Một", true)
	t2 := f.cust("Thầu Hai", true)
	f.sellTo(a.ID, t1.ID)
	last := f.sellTo(a.ID, t2.ID)
	f.sellTo(b.ID, t1.ID)
	f.sellTo(b.ID, 0) // đơn gần nhất của B không có thầu

	d := f.newDraft(f.staff)
	if err := f.setCust(d.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	got := f.draft(d.ID)
	if refID(got.Customer) != a.ID || refID(got.Contractor) != t2.ID || got.ContractorFrom != last.Code {
		t.Errorf("chọn A: khách %v, thầu %v, từ %q; muốn thầu Hai từ %s", refID(got.Customer), refID(got.Contractor),
			got.ContractorFrom, last.Code)
	}
	if got.Customer.Code != a.Code || got.Contractor.Name != "Thầu Hai" {
		t.Errorf("nháp đọc khách, thầu: %+v / %+v", got.Customer, got.Contractor)
	}
	// Đổi sang B: thầu điền lại theo B (trống vì đơn gần nhất không có thầu, dù đơn cũ hơn có).
	if err := f.setCust(d.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); got.Contractor != nil || got.ContractorFrom != "" {
		t.Errorf("đổi sang B: thầu %v từ %q, muốn trống", refID(got.Contractor), got.ContractorFrom)
	}
	// Khách chưa có đơn: trống.
	c := f.cust("Khách mới", false)
	if err := f.setCust(d.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); got.Contractor != nil {
		t.Errorf("khách chưa mua: thầu %v", refID(got.Contractor))
	}
	// Hủy đơn gần nhất của A: lấy đơn chưa hủy trước đó (thầu Một).
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, last.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if err := f.setCust(d.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); refID(got.Contractor) != t1.ID {
		t.Errorf("đơn gần nhất đã hủy: thầu %v, muốn thầu Một", refID(got.Contractor))
	}
}

func TestKH2_6_ThauPhaiLaThau(t *testing.T) {
	f := newFx(t)
	k := f.cust("Không phải thầu", false)
	d := f.newDraft(f.staff)
	err := f.setThau(d.ID, k.ID)
	wantInputErr(t, err, "đặt thầu là khách thường")
	if err == nil || err.Error() != k.Code+" không phải thầu" {
		t.Errorf("lời báo %v", err)
	}
	if err := f.setCust(d.ID, 999999); err == nil || err.Error() != "Không có khách này" {
		t.Errorf("khách không có: %v", err)
	}
	if err := f.setThau(d.ID, 999999); err == nil || err.Error() != "Không có khách này" {
		t.Errorf("thầu không có: %v", err)
	}
}

func TestKH2_7_BoChon(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	t1 := f.cust("Thầu Một", true)
	t2 := f.cust("Thầu Hai", true)
	f.sellTo(a.ID, t1.ID)
	d := f.newDraft(f.staff)
	f.setCust(d.ID, a.ID)
	// Bỏ khách khi thầu là tự điền: thầu đi theo khách, cũng bỏ.
	if err := f.setCust(d.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); got.Customer != nil || got.Contractor != nil {
		t.Errorf("bỏ khách: khách %v, thầu %v; muốn khách lẻ, thầu trống", refID(got.Customer), refID(got.Contractor))
	}
	// Thầu chọn tay thì bỏ khách vẫn giữ thầu (khách lẻ do thầu dẫn tới).
	f.setCust(d.ID, a.ID)
	if err := f.setThau(d.ID, t2.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); got.ContractorFrom != "" {
		t.Errorf("chọn tay mà vẫn ghi tự điền từ %q", got.ContractorFrom)
	}
	f.setCust(d.ID, 0)
	if got := f.draft(d.ID); refID(got.Contractor) != t2.ID {
		t.Errorf("bỏ khách mất thầu chọn tay: %v", refID(got.Contractor))
	}
	if err := f.setThau(d.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID); got.Contractor != nil {
		t.Errorf("bỏ thầu: %v", refID(got.Contractor))
	}
}

// 2.8 và các trường hợp biên: giữ khi đọc lại; thầu trùng khách; mọi lần sửa tăng revision.
func TestKH2_8_GiuTrenNhapVaTruongHopBien(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", true) // A vừa là khách vừa là thầu
	t1 := f.cust("Thầu Một", true)
	f.sellTo(a.ID, t1.ID)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	r0 := f.draft(d.ID).Revision
	f.setCust(d.ID, a.ID)
	r1 := f.draft(d.ID).Revision
	if r1 <= r0 {
		t.Errorf("đặt khách không tăng revision: %d → %d", r0, r1)
	}
	err := f.setThau(d.ID, a.ID)
	wantInputErr(t, err, "thầu trùng khách")
	if err == nil || err.Error() != "Thầu trùng khách của đơn" {
		t.Errorf("lời báo %v", err)
	}
	// Chọn khách là chính thầu đang ghi: thầu điền lại theo khách (không lỗi, không trùng).
	if err := f.setCust(d.ID, t1.ID); err != nil {
		t.Errorf("chọn khách là thầu đang ghi: %v", err)
	}
	got := f.draft(d.ID)
	if refID(got.Customer) != t1.ID || refID(got.Contractor) == t1.ID {
		t.Errorf("khách %v, thầu %v", refID(got.Customer), refID(got.Contractor))
	}
	// Thầu chọn tay không bị điền đè khi sửa dòng hàng; sửa dòng cũng tăng revision.
	f.setCust(d.ID, a.ID) // tự điền t1
	r2 := f.draft(d.ID).Revision
	if err := f.editLine(f.staff, d.ID, ln, sales.DraftLineEdit{Qty: rat("3")}); err != nil {
		t.Fatal(err)
	}
	got = f.draft(d.ID)
	if refID(got.Contractor) != t1.ID || got.Revision <= r2 {
		t.Errorf("sau sửa dòng: thầu %v, revision %d → %d", refID(got.Contractor), r2, got.Revision)
	}
	// Chọn lại đúng khách đang chọn: không điền lại thầu (thầu đã sửa tay giữ nguyên).
	f.setThau(d.ID, 0)
	f.setCust(d.ID, a.ID)
	if got := f.draft(d.ID); got.Contractor != nil {
		t.Errorf("chọn lại cùng khách đã điền lại thầu %v", refID(got.Contractor))
	}
	// Người khác (nhân viên khác, không phải chủ) không đặt khách cho nháp của mình được: luật nháp của 002.
	if err := sales.SetDraftCustomer(f.ctx, f.tx, f.owner, f.now, d.ID, t1.ID); err != nil {
		t.Errorf("chủ đặt khách cho nháp nhân viên: %v", err)
	}
}

func TestKH2_9_HoaDonGiuThongTinLucBan(t *testing.T) {
	f := newFx(t)
	a, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"})
	if err != nil {
		t.Fatal(err)
	}
	t1 := f.cust("Thầu Một", true)
	o := f.sellTo(a.ID, t1.ID)
	if o.Customer == nil || *o.Customer != (customers.Ref{ID: a.ID, Code: a.Code, Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp 1"}) {
		t.Errorf("hóa đơn chép khách: %+v", o.Customer)
	}
	if o.Contractor == nil || o.Contractor.ID != t1.ID || o.Contractor.Code != t1.Code {
		t.Errorf("hóa đơn ghi thầu: %+v", o.Contractor)
	}
	if _, err := customers.Update(f.ctx, f.tx, f.owner, f.now, a.ID, customers.Input{Name: "Chủ nhà A (đổi)", Phone: "0911111111",
		Address: "Ấp 9"}); err != nil {
		t.Fatal(err)
	}
	again := f.get(o.ID)
	if again.Customer.Name != "Chủ nhà A" || again.Customer.Phone != "0900 000 019" || again.Customer.Address != "Ấp 1" {
		t.Errorf("sửa khách đổi cả hóa đơn cũ: %+v", again.Customer)
	}
	// Khách lẻ: không có khách trên hóa đơn.
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	le, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil || le.Customer != nil || le.Contractor != nil {
		t.Errorf("khách lẻ: %+v, %+v, %v", le.Customer, le.Contractor, err)
	}
	// Khách bị xóa không được (đã có đơn): khóa ngoại giữ.
	if err := customers.Delete(f.ctx, f.tx, f.owner, f.now, a.ID); err == nil {
		t.Error("xóa được khách đã có hóa đơn")
	}
	var ie *customers.InputError
	if err := customers.Delete(f.ctx, f.tx, f.owner, f.now, t1.ID); !errors.As(err, &ie) {
		t.Errorf("xóa thầu đã có trên hóa đơn: %v", err)
	}
}
