// Package auth: tài khoản, phiên đăng nhập và kiểm quyền ở máy chủ (constitution X).
//
// Quyền theo vai trò + quyền riêng từng tài khoản (specs/007-tai-khoan-phan-quyen research R1, R2): câu đọc phiên
// tính sẵn bộ quyền vào User.Perms; Can chỉ đọc. Vai trò Giám đốc luôn đủ mọi quyền.
package auth

// Role là tên một vai trò (roles.name).
type Role string

// Vai trò mặc định (migration 00030, FR-504). Vai trò khác do người dùng tạo.
const (
	RoleDirector    Role = "Giám đốc"
	RoleManager     Role = "Quản lý"
	RoleCashier     Role = "Thu ngân"
	RoleStorekeeper Role = "Thủ kho"
	RoleSysAdmin    Role = "Quản trị hệ thống"
)

// Perm là một quyền (contracts/man-hinh.md).
type Perm string

const (
	// PermView: xem, tìm, xuất danh mục (FR-028).
	PermView Perm = "view"
	// PermEditCatalog: "Sửa danh mục hàng hóa" (FR-027).
	PermEditCatalog Perm = "edit_catalog"
	// PermAdmin: "Sửa thiết lập": xem hàng đã xóa (FR-016; 0.1.0 không khôi phục), đổi thiết lập bán hàng
	// (đặc tả 002 FR-031).
	PermAdmin Perm = "admin"

	// Bán hàng (specs/002-ban-hang-tai-quay/research.md R11).

	// PermSell: lập đơn, đơn nháp, thu tiền, phiếu thu, xem, in đơn, danh sách nợ (FR-029).
	PermSell Perm = "sell"
	// PermEditPrice: sửa giá lẻ, giá sàn, dấu bán dưới giá sàn, kể cả qua nhập file (FR-004).
	PermEditPrice Perm = "edit_price"
	// PermSellBelowFloor: lưu đơn dưới giá sàn khi thiết lập và hàng không cho phép (FR-021).
	PermSellBelowFloor Perm = "sell_below_floor"
	// PermReturnAny: trả hàng khi thiết lập "chỉ chủ", và trả hàng quá hạn (FR-043).
	PermReturnAny Perm = "return_any"
	// PermCancelSale: hủy đơn (FR-044).
	PermCancelSale Perm = "cancel_sale"
	// PermManageCustomers: xóa khách chưa có đơn, nhập file danh sách khách (specs/003-khach-hang research R9).
	// Tạo, sửa khách chỉ cần PermSell.
	PermManageCustomers Perm = "manage_customers"
	// PermManageDeliverySetup: thêm, sửa, ngưng, xóa xe và người đi giao (specs/004-giao-hang FR-209). Bấm bước,
	// gán người chỉ cần PermSell.
	PermManageDeliverySetup Perm = "manage_delivery_setup"

	// Nhập hàng, kiểm kho (specs/006-nhap-hang research R7). Lập phiếu nhập, NCC, phiếu chi, phiếu kiểm chỉ cần
	// PermSell.

	// PermViewCost: "Xem giá vốn" (constitution X): giá vốn, tồn × vốn, lãi; dữ liệu trả về không có số này khi
	// không có quyền (FR-413).
	PermViewCost Perm = "view_cost"
	// PermApproveCount: duyệt phiếu kiểm kho (đổi tồn theo số đếm, FR-411).
	PermApproveCount Perm = "approve_count"
)

// User là tài khoản đang đăng nhập (hoặc đọc theo mã). Perms là quyền đã tính: quyền vai trò, bật riêng thêm vào,
// tắt riêng bỏ ra. Director: vai trò Giám đốc (mọi quyền). MustChange: đang dùng mật khẩu tạm, phải đổi.
type User struct {
	ID         int64
	Username   string
	RoleID     int64
	Role       Role
	Director   bool
	Perms      map[Perm]bool
	MustChange bool
	Active     bool
}

// Can cho biết u có quyền p không. nil (chưa đăng nhập) hoặc tài khoản đã khóa: không có quyền nào.
func Can(u *User, p Perm) bool {
	if u == nil || !u.Active {
		return false
	}
	return u.Director || u.Perms[p]
}

// ForbiddenError: tài khoản không có quyền Perm để làm việc Action. Các gói ghi dữ liệu trả lỗi này;
// web đổi thành 403.
type ForbiddenError struct {
	Perm   Perm
	Action string // vd "hủy đơn"
}

func (e *ForbiddenError) Error() string { return "Anh/chị không có quyền " + e.Action }

// Require trả nil nếu u có quyền p, không thì *ForbiddenError với lời báo "Anh/chị không có quyền
// <action>".
func Require(u *User, p Perm, action string) error {
	if Can(u, p) {
		return nil
	}
	return &ForbiddenError{Perm: p, Action: action}
}
