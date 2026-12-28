package auth

// Quyền mới của specs/007-tai-khoan-phan-quyen FR-503.
const (
	// PermPurchase: "Lập phiếu nhập": phiếu nhập, nhà cung cấp, phiếu chi trả NCC, tiền xe.
	PermPurchase Perm = "purchase"
	// PermCancelPurchase: "Hủy phiếu nhập".
	PermCancelPurchase Perm = "cancel_purchase"
	// PermCount: "Lập phiếu kiểm": lập phiếu kiểm, nhập số đếm, gửi duyệt.
	PermCount Perm = "count"
	// PermManageStaff: "Quản lý nhân viên": hồ sơ nhân viên (hai khối đầu), chức vụ, xe, ngưng làm việc.
	PermManageStaff Perm = "manage_staff"
	// PermViewStaffPrivate: "Xem hồ sơ riêng": xem, sửa khối giấy tờ, ngân hàng của nhân viên.
	PermViewStaffPrivate Perm = "view_staff_private"
	// PermManageAccess: "Sửa phân quyền": tài khoản, vai trò, quyền riêng.
	PermManageAccess Perm = "manage_access"
	// PermViewAudit: "Xem nhật ký".
	PermViewAudit Perm = "view_audit"
	// PermCashSlip: "Lập phiếu thu chi": phiếu chi, phiếu thu khác, chốt quỹ, xem quỹ tiền mặt hôm nay (009 T6).
	PermCashSlip Perm = "cash_slip"
	// PermManageCash: "Quản lý quỹ": xem đủ quỹ, mọi ngày; hủy phiếu; chuyển quỹ; chốt lại; lịch sử chốt.
	PermManageCash Perm = "manage_cash"
	// PermViewDebts: "Xem công nợ": trang Công nợ.
	PermViewDebts Perm = "view_debts"
	// PermViewReports: "Xem báo cáo": mục Báo cáo, trang chính đầy đủ (specs/010-bao-cao T1).
	PermViewReports Perm = "view_reports"
)

// PermInfo là một quyền của danh sách: mã, tên hiện trên màn hình, nhóm (bản vẽ 14).
type PermInfo struct {
	Code  Perm
	Name  string
	Group string
}

// Nhóm quyền, theo thứ tự hiện.
const (
	GroupGoods   = "Hàng hóa"
	GroupSales   = "Bán hàng, khách"
	GroupStock   = "Kho"
	GroupSystem  = "Nhân sự, hệ thống"
	GroupCash    = "Quỹ, công nợ"
	GroupReports = "Báo cáo"
)

// Perms là danh sách quyền duy nhất (FR-503), theo thứ tự hiện. Thêm quyền: thêm ở đây (test đường dẫn, giao diện
// đỏ tới khi có dòng của quyền mới).
var Perms = []PermInfo{
	{PermView, "Xem danh mục", GroupGoods},
	{PermEditCatalog, "Sửa danh mục", GroupGoods},
	{PermEditPrice, "Sửa giá bán", GroupGoods},
	{PermViewCost, "Xem giá vốn", GroupGoods},
	{PermSell, "Bán hàng", GroupSales},
	{PermSellBelowFloor, "Bán dưới giá sàn", GroupSales},
	{PermReturnAny, "Trả hàng quá hạn", GroupSales},
	{PermCancelSale, "Hủy đơn", GroupSales},
	{PermManageCustomers, "Quản lý khách", GroupSales},
	{PermPurchase, "Lập phiếu nhập", GroupStock},
	{PermCancelPurchase, "Hủy phiếu nhập", GroupStock},
	{PermCount, "Lập phiếu kiểm", GroupStock},
	{PermApproveCount, "Duyệt phiếu kiểm", GroupStock},
	{PermManageStaff, "Quản lý nhân viên", GroupSystem},
	{PermViewStaffPrivate, "Xem hồ sơ riêng", GroupSystem},
	{PermManageAccess, "Sửa phân quyền", GroupSystem},
	{PermAdmin, "Sửa thiết lập", GroupSystem},
	{PermViewAudit, "Xem nhật ký", GroupSystem},
	{PermCashSlip, "Lập phiếu thu chi", GroupCash},
	{PermManageCash, "Quản lý quỹ", GroupCash},
	{PermViewDebts, "Xem công nợ", GroupCash},
	{PermViewReports, "Xem báo cáo", GroupReports},
}

var permIndex = func() map[Perm]PermInfo {
	m := make(map[Perm]PermInfo, len(Perms))
	for _, p := range Perms {
		m[p.Code] = p
	}
	return m
}()

// KnownPerm cho biết p có trong danh sách quyền không.
func KnownPerm(p Perm) bool {
	_, ok := permIndex[p]
	return ok
}

// PermName là tên hiện của quyền p (mã nếu không có trong danh sách).
func PermName(p Perm) string {
	if i, ok := permIndex[p]; ok {
		return i.Name
	}
	return string(p)
}
