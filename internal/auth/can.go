// Package auth: tài khoản, phiên đăng nhập và kiểm quyền ở máy chủ (constitution X).
//
// 0.1.0 xét quyền theo users.role (chủ có mọi quyền, nhân viên chỉ xem). Đặc tả #2 thay phần bên
// trong Can bằng chức vụ và bộ quyền; nơi gọi Can không phải đổi.
package auth

// Role là vai trò tối thiểu ở 0.1.0 (data-model.md users.role).
type Role string

const (
	RoleOwner Role = "owner"
	RoleStaff Role = "staff"
)

// Perm là một quyền (contracts/man-hinh.md).
type Perm string

const (
	// PermView: xem, tìm, xuất danh mục (FR-028).
	PermView Perm = "view"
	// PermEditCatalog: "Sửa danh mục hàng hóa" (FR-027).
	PermEditCatalog Perm = "edit_catalog"
	// PermAdmin: "Sửa thiết lập": xem hàng đã xóa (FR-016; 0.1.0 không khôi phục).
	PermAdmin Perm = "admin"
)

// User là tài khoản đang đăng nhập.
type User struct {
	ID       int64
	Username string
	Role     Role
	Active   bool
}

// Can cho biết u có quyền p không. nil (chưa đăng nhập) hoặc tài khoản đã khóa: không có quyền nào.
func Can(u *User, p Perm) bool {
	if u == nil || !u.Active {
		return false
	}
	switch u.Role {
	case RoleOwner:
		return true
	case RoleStaff:
		return p == PermView
	}
	return false
}
