package settings_test

import (
	"context"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/settings"
	"thuantien/internal/testkit"
)

// Số liên khi in (FR-053) và số ngày giữ nháp (FR-075): mặc định, đổi có nhật ký, giá trị sai bị từ chối
// (FR-030, sửa 21/12/2026; tasks.md T072).
func TestSettings_SoLien_SoNgayGiuNhap(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	s, err := settings.Sales(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if s.PrintCopies != 2 {
		t.Errorf("số liên mặc định = %d, muốn 2", s.PrintCopies)
	}
	if s.DraftKeepDays != 7 {
		t.Errorf("số ngày giữ nháp mặc định = %d, muốn 7", s.DraftKeepDays)
	}
	owner, _ := users(t, tx)
	for _, b := range []struct{ key, value string }{
		{settings.KeyPrintCopies, "0"}, {settings.KeyPrintCopies, "4"}, {settings.KeyPrintCopies, "abc"},
		{settings.KeyDraftKeepDays, "0"}, {settings.KeyDraftKeepDays, "-1"}, {settings.KeyDraftKeepDays, "1,5"},
	} {
		if err := settings.Set(ctx, tx, owner, b.key, b.value); err == nil {
			t.Errorf("Set(%s, %q) phải lỗi", b.key, b.value)
		}
	}
	if err := settings.Set(ctx, tx, owner, settings.KeyPrintCopies, "3"); err != nil {
		t.Fatal(err)
	}
	if err := settings.Set(ctx, tx, owner, settings.KeyDraftKeepDays, "14"); err != nil {
		t.Fatal(err)
	}
	s, _ = settings.Sales(ctx, tx)
	if s.PrintCopies != 3 || s.DraftKeepDays != 14 {
		t.Errorf("đọc lại = %d liên, %d ngày; muốn 3, 14", s.PrintCopies, s.DraftKeepDays)
	}
	rows, _ := audit.List(ctx, tx, audit.Setting, settings.AuditEntityID)
	if len(rows) != 2 {
		t.Errorf("nhật ký có %d dòng, muốn 2", len(rows))
	}
	// Trang thiết lập: số liên là ô chọn 1, 2, 3.
	var copies *settings.Item
	items, err := settings.Items(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	for i := range items {
		if items[i].Key == settings.KeyPrintCopies {
			copies = &items[i]
		}
	}
	if copies == nil || len(copies.Options) != 3 {
		t.Errorf("số liên trên trang thiết lập: %+v, muốn ô chọn 1, 2, 3", copies)
	}
}
