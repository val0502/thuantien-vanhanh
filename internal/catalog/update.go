package catalog

import (
	"context"
	"errors"

	"thuantien/internal/db"
)

// ErrDeleted: hàng đã xóa không sửa được (khôi phục trước, câu chuyện 5).
var ErrDeleted = errors.New("hàng đã xóa: khôi phục trước khi sửa")

// UpdateProduct sửa một hàng từ màn hình (câu chuyện 4): trường, đơn vị quy đổi, thuộc tính, công
// thức, cờ hàng đặt. Mã (đổi mã), trạng thái (ngừng, kinh doanh lại) và ảnh (tải lên, bỏ ảnh) có
// đường riêng nên giữ nguyên ở đây. Có ô sai thì trả FieldErrors, không ghi gì. Nhật ký ghi từng
// trường đổi. Phải chạy trong giao dịch.
func UpdateProduct(ctx context.Context, c db.Conn, op Op, id int64, in ProductInput) error {
	p, err := GetProduct(ctx, c, id)
	if err != nil {
		return err
	}
	if p.DeletedAt != nil {
		return ErrDeleted
	}
	in.Normalize()
	if in.Code == "" {
		in.Code = p.Code
	}
	if in.Code != p.Code {
		return FieldErrors{"code": "đổi mã dùng nút \"Đổi mã\""}
	}
	in.Active = p.Status == StatusActive
	in.Images = append([]ImageRef(nil), p.Images...)
	fe, err := validate(ctx, c, &in, p)
	if err != nil {
		return err
	}
	if len(fe) > 0 {
		return fe
	}
	_, err = SaveProduct(ctx, c, op, in, p)
	return err
}
