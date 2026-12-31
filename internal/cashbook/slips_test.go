package cashbook_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
	"thuantien/internal/customers"
	"thuantien/internal/settings"
	"thuantien/internal/staff"
)

func (f *fx) cat(kind, name string) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM cash_categories WHERE kind = $1 AND name = $2`, kind, name).Scan(&id); err != nil {
		f.t.Fatalf("loại %s %s: %v", kind, name, err)
	}
	return id
}

func (f *fx) slip(actor *auth.User, in cashbook.SlipInput) (*cashbook.Slip, error) {
	return cashbook.CreateSlip(f.ctx, f.tx, actor, day(20, 10, 0), in)
}

func (f *fx) mustSlip(actor *auth.User, in cashbook.SlipInput) *cashbook.Slip {
	f.t.Helper()
	s, err := f.slip(actor, in)
	if err != nil {
		f.t.Fatalf("lập phiếu %+v: %v", in, err)
	}
	return s
}

func wantInput(t *testing.T, err error, what, msg string) {
	t.Helper()
	var ie *cashbook.InputError
	if !errors.As(err, &ie) || !strings.Contains(ie.Msg, msg) {
		t.Errorf("%s: %v, muốn lỗi %q", what, err, msg)
	}
}

// specs/009-so-quy câu chuyện 3.1–3.3, 3.6 [TC-01]: thu ngân lập phiếu chi (mã PC chung bộ đếm), phiếu thu khác (PT),
// vào sổ ngay, nhật ký ghi; loại cần xe, nhân viên, thầu thì bắt chọn; thiếu loại, số tiền ≤ 0, quỹ thôi dùng: báo.
func TestTC9_3_LapPhieu(t *testing.T) {
	f := newFx(t)
	f.accounts()
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 5000000, day(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	var vehicle int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO vehicles (plate, name) VALUES ('67C-000.01', 'xe tải nhỏ') RETURNING id`).Scan(&vehicle); err != nil {
		t.Fatal(err)
	}
	jobs, err := staff.Jobs(f.ctx, f.tx)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("chức vụ: %v", err)
	}
	emp, err := staff.Create(f.ctx, f.tx, f.owner, staff.Input{Name: "Nhân viên A", JobID: jobs[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	thau, err := customers.Create(f.ctx, f.tx, f.owner, day(1, 0, 0), customers.Input{Name: "Thầu B", Phone: "0900 000 201", IsContractor: true})
	if err != nil {
		t.Fatal(err)
	}
	khach, err := customers.Create(f.ctx, f.tx, f.owner, day(1, 0, 0), customers.Input{Name: "Khách C", Phone: "0900 000 202"})
	if err != nil {
		t.Fatal(err)
	}

	gas := f.cat("out", "Xăng")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: gas, Amount: 500000, Fund: cashbook.Cash})
	wantInput(t, err, "Xăng không chọn xe", "chọn xe")
	pc := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: gas, Amount: 500000, Fund: cashbook.Cash, VehicleID: vehicle,
		Party: "cây xăng Bình Mỹ", Note: "đổ dầu"})
	if !strings.HasPrefix(pc.Code, "PC") || pc.Category != "Xăng" || pc.Vehicle != "67C-000.01 · xe tải nhỏ" || pc.CreatedBy != "thungan_quy" {
		t.Errorf("phiếu chi: %+v", pc)
	}
	b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	if len(b.Entries) != 1 || b.Entries[0].Code != pc.Code || b.Entries[0].Out() != 500000 || !strings.Contains(b.Entries[0].Detail, "cây xăng Bình Mỹ") {
		t.Errorf("sổ sau phiếu chi: %+v", b.Entries)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'payout' AND entity_id = $1`, pc.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("nhật ký phiếu chi: %d %v", n, err)
	}

	salary := f.cat("out", "Lương")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: salary, Amount: 1000, Fund: cashbook.Cash})
	wantInput(t, err, "Lương không chọn nhân viên", "chọn nhân viên")
	if s := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: salary, Amount: 1000, Fund: cashbook.Cash, EmployeeID: emp.ID}); !strings.Contains(s.Employee, "Nhân viên A") {
		t.Errorf("phiếu lương: %+v", s)
	}
	comm := f.cat("out", "Hoa hồng")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: comm, Amount: 1000, Fund: cashbook.Cash, ContractorID: khach.ID})
	wantInput(t, err, "Hoa hồng cho khách không phải thầu", "chọn thầu")
	f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: comm, Amount: 1000, Fund: cashbook.Account(f.acctA.ID), ContractorID: thau.ID})
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: f.cat("out", "Điện nước"), Amount: 1000, Fund: cashbook.Cash, VehicleID: vehicle})
	wantInput(t, err, "loại không cần xe mà gửi xe", "không cần")

	elec := f.cat("out", "Điện nước")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", Amount: 1000, Fund: cashbook.Cash})
	wantInput(t, err, "thiếu loại", "Chưa chọn loại")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 0, Fund: cashbook.Cash})
	wantInput(t, err, "số tiền 0", "Số tiền")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: f.cat("in", "Bán phế liệu"), Amount: 1000, Fund: cashbook.Cash})
	wantInput(t, err, "loại thu trên phiếu chi", "Chưa chọn loại")
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 1000, Fund: cashbook.Unknown})
	wantInput(t, err, "quỹ chưa rõ", "quỹ")
	if err := bankacct.Deactivate(f.ctx, f.tx, f.owner, f.acctB.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 1000, Fund: cashbook.Account(f.acctB.ID)})
	wantInput(t, err, "quỹ thôi dùng", "thôi dùng")

	pt := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "in", CategoryID: f.cat("in", "Bán phế liệu"), Amount: 350000, Fund: cashbook.Cash, Party: "vựa ve chai"})
	if !strings.HasPrefix(pt.Code, "PT") || pt.Kind != "in" {
		t.Errorf("phiếu thu khác: %+v", pt)
	}
	got, err := cashbook.GetSlip(f.ctx, f.tx, pt.Code)
	if err != nil || got.Amount != 350000 || got.Party != "vựa ve chai" || got.FundName != "Tiền mặt" {
		t.Errorf("đọc phiếu thu khác: %+v %v", got, err)
	}
	if _, err := cashbook.GetSlip(f.ctx, f.tx, "PC999999"); !errors.Is(err, cashbook.ErrNotFound) {
		t.Errorf("phiếu không có: %v", err)
	}
	kho, err := auth.CreateUser(f.ctx, f.tx, "thukho_phieu", "mat-khau-dai-5", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	var fe *auth.ForbiddenError
	if _, err := f.slip(kho, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 1000, Fund: cashbook.Cash}); !errors.As(err, &fe) {
		t.Errorf("thủ kho lập phiếu chi: %v", err)
	}
	onlyManage := &auth.User{ID: f.mgr.ID, Username: "quanly_quy", Active: true, Perms: map[auth.Perm]bool{auth.PermManageCash: true}}
	if _, err := f.slip(onlyManage, cashbook.SlipInput{Kind: "in", CategoryID: f.cat("in", "Khác"), Amount: 1000, Fund: cashbook.Cash}); !errors.As(err, &fe) {
		t.Errorf("chỉ Quản lý quỹ lập phiếu (đặc tả T6: lập phiếu là quyền Lập phiếu thu chi): %v", err)
	}
}

// 3.4, 3.5: hạn mức phiếu chi (thiết lập, mặc định tắt) chặn người không có Quản lý quỹ; phiếu thu khác không hạn mức.
// Phiếu chi tiền mặt làm két trên sổ âm: báo, xác nhận mới lưu; chi từ tài khoản không hỏi.
func TestTC9_3_HanMucVaAm(t *testing.T) {
	f := newFx(t)
	f.accounts()
	elec := f.cat("out", "Điện nước")
	_, err := f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 100000, Fund: cashbook.Cash})
	var ne *cashbook.NegativeError
	if !errors.As(err, &ne) || ne.After != -100000 || !strings.Contains(err.Error(), "Quỹ tiền mặt trên sổ sẽ âm") {
		t.Errorf("két âm: %v", err)
	}
	f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 100000, Fund: cashbook.Cash, AllowNegative: true})
	f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 100000, Fund: cashbook.Account(f.acctA.ID)})

	big := cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 2500000, Fund: cashbook.Cash, AllowNegative: true}
	f.mustSlip(f.cashier, big) // hạn mức mặc định tắt
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyCashSlipLimit, "2.000.000"); err != nil {
		t.Fatal(err)
	}
	_, err = f.slip(f.cashier, big)
	wantInput(t, err, "thu ngân vượt hạn mức", "Phiếu chi trên 2.000.000 cần chủ hoặc quản lý lập")
	f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 2000000, Fund: cashbook.Cash, AllowNegative: true})
	f.mustSlip(f.mgr, big)
	f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "in", CategoryID: f.cat("in", "Khác"), Amount: 9000000, Fund: cashbook.Cash})
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyCashSlipLimit, ""); err != nil {
		t.Fatal(err)
	}
	f.mustSlip(f.cashier, big)
}

// 3.7, 3.8, 2.4: chủ, quản lý hủy phiếu chi, phiếu thu khác kèm lý do; sổ gạch, không tính; thu ngân không hủy; hủy lại
// báo; phiếu chi trả NCC, tiền xe không hủy ở sổ quỹ.
func TestTC9_3_HuyPhieu(t *testing.T) {
	f := newFx(t)
	elec := f.cat("out", "Điện nước")
	pc := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 70000, Fund: cashbook.Cash, AllowNegative: true})
	var fe *auth.ForbiddenError
	if err := cashbook.Void(f.ctx, f.tx, f.cashier, day(20, 11, 0), pc.Code, "nhầm"); !errors.As(err, &fe) {
		t.Errorf("thu ngân hủy: %v", err)
	}
	wantInput(t, cashbook.Void(f.ctx, f.tx, f.mgr, day(20, 11, 0), pc.Code, "  "), "hủy không lý do", "lý do")
	if err := cashbook.Void(f.ctx, f.tx, f.mgr, day(20, 11, 0), pc.Code, "ghi nhầm số"); err != nil {
		t.Fatal(err)
	}
	wantInput(t, cashbook.Void(f.ctx, f.tx, f.owner, day(20, 11, 0), pc.Code, "lần hai"), "hủy lại", "đã hủy")
	got, err := cashbook.GetSlip(f.ctx, f.tx, pc.Code)
	if err != nil || !got.Voided || got.VoidReason != "ghi nhầm số" || got.VoidedBy != "quanly_quy" {
		t.Errorf("phiếu đã hủy: %+v %v", got, err)
	}
	b := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	if b.Closing != 0 || len(b.Entries) != 1 || !b.Entries[0].Voided {
		t.Errorf("sổ sau hủy: %+v", b)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'payout' AND entity_id = $1 AND action = 'cancel'`, pc.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("nhật ký hủy: %d %v", n, err)
	}
	pt := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "in", CategoryID: f.cat("in", "Khác"), Amount: 1000, Fund: cashbook.Cash})
	if err := cashbook.Void(f.ctx, f.tx, f.owner, day(20, 11, 0), pt.Code, "thu nhầm"); err != nil {
		t.Errorf("hủy phiếu thu khác: %v", err)
	}
	var sup int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO suppliers (code, name, created_at, created_by) VALUES ('NCC999999', 'NCC thử', now(), $1) RETURNING id`, f.owner.ID).Scan(&sup); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO payouts (code, kind, supplier_id, amount, method, created_at, created_by) VALUES ('PC900001', 'supplier', $1, 5000, 'cash', now(), $2)`, sup, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	wantInput(t, cashbook.Void(f.ctx, f.tx, f.owner, day(20, 11, 0), "PC900001", "nhầm"), "hủy phiếu trả NCC", "trang Nhập hàng")
}

// 3.9: Thiết lập loại thu chi: thêm (tên, thu hay chi, cần chọn gì), đổi tên, thôi dùng; trùng tên trong cùng thu
// hoặc chi báo trùng; loại thôi dùng không chọn được, phiếu cũ giữ tên.
func TestTC9_3_LoaiThuChi(t *testing.T) {
	f := newFx(t)
	c, err := cashbook.AddCategory(f.ctx, f.tx, f.owner, cashbook.CategoryInput{Kind: "out", Name: "Bốc vác", Needs: "none"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cashbook.AddCategory(f.ctx, f.tx, f.owner, cashbook.CategoryInput{Kind: "out", Name: "bốc VÁC", Needs: "none"})
	wantInput(t, err, "trùng tên", "đã có")
	if _, err := cashbook.AddCategory(f.ctx, f.tx, f.owner, cashbook.CategoryInput{Kind: "in", Name: "Bốc vác", Needs: "none"}); err != nil {
		t.Errorf("cùng tên bên thu: %v", err)
	}
	_, err = cashbook.AddCategory(f.ctx, f.tx, f.owner, cashbook.CategoryInput{Kind: "out", Name: " ", Needs: "none"})
	wantInput(t, err, "tên trống", "tên")
	_, err = cashbook.AddCategory(f.ctx, f.tx, f.owner, cashbook.CategoryInput{Kind: "out", Name: "Lạ", Needs: "pet"})
	wantInput(t, err, "cần chọn lạ", "cần chọn")
	var fe *auth.ForbiddenError
	if _, err := cashbook.AddCategory(f.ctx, f.tx, f.mgr, cashbook.CategoryInput{Kind: "out", Name: "X", Needs: "none"}); !errors.As(err, &fe) {
		t.Errorf("quản lý thêm loại: %v", err)
	}
	s := f.mustSlip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: c.ID, Amount: 1000, Fund: cashbook.Cash, AllowNegative: true})
	if err := cashbook.RenameCategory(f.ctx, f.tx, f.owner, c.ID, "Bốc xếp"); err != nil {
		t.Fatal(err)
	}
	wantInput(t, cashbook.RenameCategory(f.ctx, f.tx, f.owner, c.ID, "xăng"), "đổi trùng", "đã có")
	if err := cashbook.SetCategoryActive(f.ctx, f.tx, f.owner, c.ID, false); err != nil {
		t.Fatal(err)
	}
	list, err := cashbook.Categories(f.ctx, f.tx, "out", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.ID == c.ID {
			t.Error("loại thôi dùng còn trong danh sách chọn")
		}
	}
	all, _ := cashbook.Categories(f.ctx, f.tx, "out", true)
	if len(all) != len(list)+1 || all[0].Name != "Xăng" {
		t.Errorf("danh sách đủ: %d, đang dùng %d, đầu %q", len(all), len(list), all[0].Name)
	}
	_, err = f.slip(f.cashier, cashbook.SlipInput{Kind: "out", CategoryID: c.ID, Amount: 1000, Fund: cashbook.Cash, AllowNegative: true})
	wantInput(t, err, "loại thôi dùng", "Chưa chọn loại")
	if got, _ := cashbook.GetSlip(f.ctx, f.tx, s.Code); got == nil || got.Category != "Bốc xếp" {
		t.Errorf("phiếu cũ: %+v", got)
	}
}
