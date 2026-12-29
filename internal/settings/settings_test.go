package settings_test

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/money"
	"thuantien/internal/settings"
	"thuantien/internal/testkit"
)

func users(t *testing.T, tx pgx.Tx) (owner, staff *auth.User) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, tx, "chu_tl", "mat-khau-dai-1", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	staff, err = auth.CreateUser(ctx, tx, "thungan_tl", "mat-khau-dai-2", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	return owner, staff
}

// Hệ thống mới cài: đủ thiết lập với giá trị mặc định FR-030 (tiêu chí 8.1).
func TestUS8_AC1_MacDinh(t *testing.T) {
	tx := testkit.Tx(t)
	s, err := settings.Sales(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	// Mặc định 1 đồng (không làm tròn) từ 21/12/2026; trước là 100.
	if s.RoundingStep != 1 || s.RoundingMode != money.Down {
		t.Errorf("làm tròn mặc định = %d %s, muốn 1 down", s.RoundingStep, s.RoundingMode)
	}
	if s.StaffBelowFloor {
		t.Error("thu ngân được bán dưới giá sàn: mặc định phải là không")
	}
	if s.ReturnDays != 7 || s.ReturnFeePct.Sign() != 0 || s.ReturnWho != settings.ReturnOwner {
		t.Errorf("trả hàng mặc định = %d ngày, phí %s%%, %s; muốn 7, 0, owner", s.ReturnDays, s.ReturnFeePct.FloatString(2), s.ReturnWho)
	}
	if s.Paper != settings.PaperA4 {
		t.Errorf("khổ giấy mặc định = %s, muốn A4", s.Paper)
	}
	// Tên cửa hàng mặc định trống, cài khi lắp hệ thống (đặc tả 007 câu chuyện 7.2, anh Dũng chốt 27/12/2026).
	if s.StoreName != "" || s.StoreAddress != "" || s.StorePhone != "" {
		t.Errorf("thông tin cửa hàng mặc định = %q %q %q", s.StoreName, s.StoreAddress, s.StorePhone)
	}
	// Sửa 23/12/2026: tài khoản mặc định trống, chủ nhập ở Thiết lập (số tài khoản không nằm trong code).
	if s.BankName != "" || s.BankAccount != "" || s.BankHolder != "" {
		t.Errorf("tài khoản mặc định = %q %q %q, muốn trống", s.BankName, s.BankAccount, s.BankHolder)
	}
	// 16 từ 24/12/2026: thêm số ngày được lùi ngày bán (003 FR-108, mặc định 30; anh Dũng duyệt sửa test).
	if s.BackdateDays != 30 {
		t.Errorf("số ngày được lùi ngày bán mặc định = %d, muốn 30", s.BackdateDays)
	}
	// 17 từ 28/12/2026: hạn mức phiếu chi (009 câu chuyện 3.4, mặc định tắt; anh Dũng chốt 27/12).
	if s.CashSlipLimit != 0 {
		t.Errorf("hạn mức phiếu chi mặc định = %d, muốn 0 (tắt)", s.CashSlipLimit)
	}
	if len(settings.Keys()) != 17 {
		t.Errorf("có %d thiết lập, muốn 17 (FR-030, FR-108, 009 3.4)", len(settings.Keys()))
	}
}

// specs/009-so-quy câu chuyện 3.4 [TC-01]: hạn mức phiếu chi: gõ "2.000.000" lưu 2000000; trống hoặc 0 là tắt
// ("Không giới hạn"); chữ sai báo, không đổi.
func TestTC9_3_HanMucPhieuChi(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	owner, _ := users(t, tx)
	if err := settings.Set(ctx, tx, owner, settings.KeyCashSlipLimit, "2.000.000"); err != nil {
		t.Fatal(err)
	}
	if s, _ := settings.Sales(ctx, tx); s.CashSlipLimit != 2000000 {
		t.Errorf("hạn mức = %d, muốn 2000000", s.CashSlipLimit)
	}
	var ve *settings.ValidationError
	if err := settings.Set(ctx, tx, owner, settings.KeyCashSlipLimit, "abc"); !errors.As(err, &ve) {
		t.Errorf("hạn mức sai: %v", err)
	}
	if err := settings.Set(ctx, tx, owner, settings.KeyCashSlipLimit, " "); err != nil {
		t.Fatal(err)
	}
	items, _ := settings.Items(ctx, tx)
	for _, it := range items {
		if it.Key == settings.KeyCashSlipLimit && (it.Value != "0" || it.Text != "Không giới hạn") {
			t.Errorf("hạn mức trống: %+v", it)
		}
	}
}

// Chủ đổi thiết lập: đọc ra giá trị mới, nhật ký ghi cũ, mới (tiêu chí 8.2).
func TestUS8_AC2_DoiCoNhatKy(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	owner, _ := users(t, tx)
	changes := map[string]string{
		settings.KeyRoundingStep:  "1000",
		settings.KeyRoundingMode:  "nearest",
		settings.KeyStaffBelowFlr: "true",
		settings.KeyReturnDays:    "14",
		settings.KeyReturnFeePct:  "10",
		settings.KeyReturnWho:     "sellers",
		settings.KeyPaper:         "A5",
		settings.KeyStoreName:     "VLXD Thuận Tiến",
		settings.KeyStoreAddress:  "Châu Phú, An Giang",
		settings.KeyStorePhone:    "0900000000",
		settings.KeyBankName:      "Vietcombank",
		settings.KeyBankAccount:   "0123456789",
		settings.KeyBankHolder:    "NGUYEN VAN A",
	}
	for k, v := range changes {
		if err := settings.Set(ctx, tx, owner, k, v); err != nil {
			t.Fatalf("Set(%s, %s): %v", k, v, err)
		}
	}
	s, err := settings.Sales(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if s.RoundingStep != 1000 || s.RoundingMode != money.Nearest || !s.StaffBelowFloor || s.ReturnDays != 14 ||
		s.ReturnFeePct.Cmp(big.NewRat(10, 1)) != 0 || s.ReturnWho != settings.ReturnSellers || s.Paper != settings.PaperA5 ||
		s.StoreName != "VLXD Thuận Tiến" || s.StoreAddress != "Châu Phú, An Giang" || s.StorePhone != "0900000000" ||
		s.BankName != "Vietcombank" || s.BankAccount != "0123456789" || s.BankHolder != "NGUYEN VAN A" {
		t.Errorf("đọc lại sau khi đổi: %+v", s)
	}
	rows, err := audit.List(ctx, tx, audit.Setting, settings.AuditEntityID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(changes) {
		t.Fatalf("nhật ký có %d dòng, muốn %d", len(rows), len(changes))
	}
	found := false
	for _, r := range rows {
		if r.Field == settings.KeyRoundingStep {
			found = true
			if r.Action != audit.Update || r.OldText() != "1" || r.NewText() != "1.000" || r.ActorName != "chu_tl" {
				t.Errorf("nhật ký bước làm tròn: %s %q → %q bởi %s", r.Action, r.OldText(), r.NewText(), r.ActorName)
			}
		}
	}
	if !found {
		t.Error("không có nhật ký đổi bước làm tròn")
	}
	// Đổi lần hai: giá trị cũ là giá trị lần một.
	if err := settings.Set(ctx, tx, owner, settings.KeyRoundingStep, "500"); err != nil {
		t.Fatal(err)
	}
	rows, _ = audit.List(ctx, tx, audit.Setting, settings.AuditEntityID)
	last := rows[len(rows)-1]
	if last.OldText() != "1.000" || last.NewText() != "500" {
		t.Errorf("đổi lần hai: %q → %q, muốn 1.000 → 500", last.OldText(), last.NewText())
	}
	// Gửi lại đúng giá trị đang có: không ghi nhật ký.
	if err := settings.Set(ctx, tx, owner, settings.KeyRoundingStep, "500"); err != nil {
		t.Fatal(err)
	}
	rows, _ = audit.List(ctx, tx, audit.Setting, settings.AuditEntityID)
	if len(rows) != len(changes)+1 {
		t.Errorf("giá trị không đổi vẫn ghi nhật ký: %d dòng", len(rows))
	}
}

// Nhân viên đổi thiết lập bị từ chối, không đổi gì (tiêu chí 8.3).
func TestUS8_AC3_NhanVienKhongDoiDuoc(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	_, staff := users(t, tx)
	err := settings.Set(ctx, tx, staff, settings.KeyStaffBelowFlr, "true")
	if err == nil {
		t.Fatal("nhân viên đổi được thiết lập")
	}
	if !strings.Contains(err.Error(), "không có quyền") {
		t.Errorf("lời báo = %q, muốn có \"không có quyền\"", err)
	}
	s, _ := settings.Sales(ctx, tx)
	if s.StaffBelowFloor {
		t.Error("thiết lập đã bị đổi")
	}
	if err := settings.Set(ctx, tx, nil, settings.KeyPaper, "A5"); err == nil {
		t.Error("chưa đăng nhập đổi được thiết lập")
	}
}

// Giá trị sai bị từ chối với lời báo tiếng Việt, không đổi gì.
func TestSettings_GiaTriSai(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	owner, _ := users(t, tx)
	bad := []struct{ key, value string }{
		{settings.KeyRoundingStep, "7"},
		{settings.KeyRoundingStep, "abc"},
		{settings.KeyRoundingMode, "abc"},
		{settings.KeyStaffBelowFlr, "co"},
		{settings.KeyReturnDays, "-1"},
		{settings.KeyReturnDays, "1,5"},
		{settings.KeyReturnDays, "1.5"},
		{settings.KeyRoundingStep, "10.0"},
		{settings.KeyReturnFeePct, "101"},
		{settings.KeyReturnFeePct, "-1"},
		{settings.KeyReturnFeePct, "1.234"},
		{settings.KeyReturnWho, "all"},
		{settings.KeyPaper, "A3"},
		{settings.KeyStoreName, strings.Repeat("a", 201)},
		{"sales.khong_co", "1"},
	}
	for _, b := range bad {
		if err := settings.Set(ctx, tx, owner, b.key, b.value); err == nil {
			t.Errorf("Set(%s, %q) phải lỗi", b.key, b.value)
		}
	}
	s, _ := settings.Sales(ctx, tx)
	if s.RoundingStep != 1 || s.Paper != settings.PaperA4 || s.ReturnDays != 7 {
		t.Errorf("giá trị sai làm đổi thiết lập: %+v", s)
	}
	rows, _ := audit.List(ctx, tx, audit.Setting, settings.AuditEntityID)
	if len(rows) != 0 {
		t.Errorf("giá trị sai vẫn ghi %d dòng nhật ký", len(rows))
	}
	// Phí trả hàng có phần lẻ (tối đa 2 chữ số), dấu phẩy kiểu Việt Nam.
	if err := settings.Set(ctx, tx, owner, settings.KeyReturnFeePct, "2,5"); err != nil {
		t.Errorf("phí 2,5%%: %v", err)
	}
	// Dấu chấm ngăn nghìn đúng chỗ đọc được.
	if err := settings.Set(ctx, tx, owner, settings.KeyRoundingStep, "1.000"); err != nil {
		t.Errorf("bước 1.000: %v", err)
	}
	// Ô chữ được để trống trừ tên cửa hàng.
	if err := settings.Set(ctx, tx, owner, settings.KeyStorePhone, ""); err != nil {
		t.Errorf("điện thoại trống: %v", err)
	}
}
