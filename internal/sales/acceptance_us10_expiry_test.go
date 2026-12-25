package sales_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Nháp hết hạn (spec.md câu chuyện 10, tiêu chí 10.10–10.13; FR-075; tasks.md T073).

// at đặt giờ của fixture: ngày d tháng 12/2026, h:m giờ Việt Nam.
func (f *fx) at(d, h, m int) { f.now = time.Date(2026, 12, d, h, m, 0, 0, time.Local) }

func TestUS10_AC10_NhapHetHan(t *testing.T) {
	f := newFx(t)
	f.at(1, 10, 0)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	// Thanh toán bên dưới là bán nợ: từ 003 khách lẻ không được nợ, nên nháp có khách (anh Dũng duyệt 24/12/2026).
	if err := f.setCust(d.ID, f.cust("Chủ nhà A", false).ID); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local); !f.draft(d.ID).ExpiresAt.Equal(want) {
		t.Errorf("hạn = %v, muốn %v", f.draft(d.ID).ExpiresAt, want)
	}
	other := f.newDraft(f.staff) // nháp thứ hai để thanh toán lúc 09:59 ngày 8/12

	f.at(8, 9, 59)
	if !inDrafts(t, f, d.ID) {
		t.Error("09:59 ngày 8/12 nháp phải còn trong danh sách")
	}
	if n, err := sales.PurgeExpiredDrafts(f.ctx, f.tx, f.now); err != nil || n != 0 {
		t.Errorf("09:59 dọn nháp: %d, %v; muốn 0", n, err)
	}
	f.addLine(f.staff, other.ID, "SH-3X6-12", "cây", "1")
	if _, err := f.pay(f.staff, d.ID, sales.Payment{}); err != nil {
		t.Errorf("09:59 thanh toán được: %v", err)
	}

	// Nháp thứ ba sửa lần cuối 10:00 ngày 1/12: tới 10:00 ngày 8/12 là hết hạn.
	f.at(1, 10, 0)
	e := f.newDraft(f.staff)
	l := f.addLine(f.staff, e.ID, "SH-3X6-12", "cây", "3")
	f.at(8, 10, 0)
	if inDrafts(t, f, e.ID) {
		t.Error("10:00 ngày 8/12 nháp hết hạn vẫn trong danh sách")
	}
	if !f.draft(e.ID).Expired(f.now) {
		t.Error("10:00 ngày 8/12: Expired phải là true")
	}
	if _, err := f.pay(f.staff, e.ID, sales.Payment{}); !errors.Is(err, sales.ErrDraftNotFound) {
		t.Errorf("thanh toán nháp hết hạn: %v, muốn ErrDraftNotFound", err)
	}
	if err := f.editLine(f.staff, e.ID, l, sales.DraftLineEdit{Qty: rat("4")}); !errors.Is(err, sales.ErrDraftNotFound) {
		t.Errorf("sửa nháp hết hạn: %v, muốn ErrDraftNotFound", err)
	}

	n, err := sales.PurgeExpiredDrafts(f.ctx, f.tx, f.now)
	if err != nil || n != 1 {
		t.Fatalf("dọn nháp: %d, %v; muốn 1", n, err)
	}
	if _, err := sales.GetDraft(f.ctx, f.tx, e.ID); !errors.Is(err, sales.ErrDraftNotFound) {
		t.Errorf("nháp đã dọn: %v, muốn ErrDraftNotFound", err)
	}
	entries, err := audit.List(f.ctx, f.tx, audit.SaleDraft, e.ID)
	if err != nil || len(entries) != 1 {
		t.Fatalf("nhật ký: %+v, %v", entries, err)
	}
	text := entries[0].OldText()
	for _, want := range []string{"Hệ thống xóa nháp hết hạn", "nv_ban", "01/12/2026 10:00", "627.000"} {
		if !strings.Contains(text, want) {
			t.Errorf("nhật ký %q thiếu %q", text, want)
		}
	}
	if entries[0].Action != audit.Delete || entries[0].ActorName != "he_thong" {
		t.Errorf("nhật ký: %s bởi %s, muốn delete bởi he_thong", entries[0].Action, entries[0].ActorName)
	}
	// Dọn lần nữa: không còn gì.
	if n, _ := sales.PurgeExpiredDrafts(f.ctx, f.tx, f.now); n != 0 {
		t.Errorf("dọn lần hai xóa %d nháp", n)
	}
}

func TestUS10_AC11_SuaThiGiaHan(t *testing.T) {
	f := newFx(t)
	f.at(1, 10, 0)
	d := f.newDraft(f.staff)
	l := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	f.at(5, 15, 0)
	_ = f.draft(d.ID) // chỉ mở xem: không gia hạn
	if want := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local); !f.draft(d.ID).ExpiresAt.Equal(want) {
		t.Errorf("mở xem làm đổi hạn: %v", f.draft(d.ID).ExpiresAt)
	}
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("5")}); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 12, 15, 0, 0, 0, time.Local); !f.draft(d.ID).ExpiresAt.Equal(want) {
		t.Errorf("sửa ngày 5/12: hạn = %v, muốn %v", f.draft(d.ID).ExpiresAt, want)
	}
	f.at(10, 9, 0)
	if !inDrafts(t, f, d.ID) {
		t.Error("ngày 10/12 nháp đã gia hạn phải còn")
	}
}

func TestUS10_AC13_DoiSoNgayGiuNhap(t *testing.T) {
	f := newFx(t)
	f.at(1, 10, 0)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyDraftKeepDays, "10"); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local); !f.draft(d.ID).ExpiresAt.Equal(want) {
		t.Errorf("giữ 10 ngày: hạn = %v, muốn %v", f.draft(d.ID).ExpiresAt, want)
	}
	f.at(9, 10, 0)
	if !inDrafts(t, f, d.ID) {
		t.Error("ngày 9/12 với 10 ngày giữ: nháp phải còn")
	}
}
