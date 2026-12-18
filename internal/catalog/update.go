package catalog

import (
	"context"
	"errors"
	"fmt"

	"thuantien/internal/db"
)

// ErrDeleted: hàng đã xóa không sửa được (0.1.0 không khôi phục, câu chuyện 5).
var ErrDeleted = errors.New("hàng đã xóa, không sửa được")

// MaxImages là số ảnh tối đa của một hàng khi thêm qua form hoặc tải lên (FR-040). Hàng nhập từ file có
// nhiều hơn vẫn giữ, chỉ không tải thêm.
const MaxImages = 10

// ErrTooManyImages: hàng đã đủ MaxImages ảnh.
var ErrTooManyImages = fmt.Errorf("mỗi hàng tối đa %d ảnh", MaxImages)

// UpdateProduct sửa một hàng từ màn hình (câu chuyện 4): trường, đơn vị quy đổi, thuộc tính, công
// thức, cờ hàng đặt. Mã (đổi mã), trạng thái (ngừng, kinh doanh lại) và ảnh (tải lên, bỏ ảnh) có
// đường riêng nên giữ nguyên ở đây. Có ô sai thì trả FieldErrors, không ghi gì. Nhật ký ghi từng
// trường đổi. Phải chạy trong giao dịch. Khóa hàng trước khi đọc: ai ngừng, xóa hàng cùng lúc thì bản
// sửa thấy trạng thái mới, không ghi đè.
func UpdateProduct(ctx context.Context, c db.Conn, op Op, id int64, in ProductInput) error {
	p, err := lockProduct(ctx, c, id)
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
	// Mã cũ không bỏ được ở đây (FR-018): form không gửi thì giữ mã cũ đang có.
	in.OldCodes = mergeCodes(p.OldCodes, in.OldCodes)
	for i := range in.Units {
		for _, u := range p.Units {
			if u.Unit == in.Units[i].Unit {
				in.Units[i].OldCodes = mergeCodes(u.OldCodes, in.Units[i].OldCodes)
			}
		}
	}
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

func mergeCodes(have, more []string) []string {
	out := append([]string(nil), have...)
	seen := map[string]bool{}
	for _, c := range have {
		seen[c] = true
	}
	for _, c := range more {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// AddImage thêm ảnh (đã cất vào kho) vào cuối danh sách ảnh của hàng id; ảnh đã có thì thôi. Nhật ký
// ghi trường ảnh (tiêu chí 4.10).
func AddImage(ctx context.Context, c db.Conn, op Op, id int64, im ImageRef) error {
	full := false
	err := editImages(ctx, c, op, id, func(imgs []ImageRef) []ImageRef {
		for _, x := range imgs {
			if x.Key == im.Key {
				return imgs
			}
		}
		if len(imgs) >= MaxImages {
			full = true
			return imgs
		}
		return append(imgs, im)
	})
	if err == nil && full {
		err = ErrTooManyImages
	}
	return err
}

// RemoveImage bỏ ảnh key khỏi hàng id (tệp vẫn ở kho: ảnh có thể đang dùng ở hàng khác).
func RemoveImage(ctx context.Context, c db.Conn, op Op, id int64, key string) error {
	return editImages(ctx, c, op, id, func(imgs []ImageRef) []ImageRef {
		var out []ImageRef
		for _, x := range imgs {
			if x.Key != key {
				out = append(out, x)
			}
		}
		return out
	})
}

func editImages(ctx context.Context, c db.Conn, op Op, id int64, fn func([]ImageRef) []ImageRef) error {
	// Khóa dòng hàng: hai lần tải ảnh cùng lúc không ghi đè nhau, không vượt MaxImages.
	if _, err := c.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	p, err := GetProduct(ctx, c, id)
	if err != nil {
		return err
	}
	if p.DeletedAt != nil {
		return ErrDeleted
	}
	in := p.Input()
	in.Images = fn(in.Images)
	if ImagesText(in.Images) == ImagesText(p.Images) {
		return nil
	}
	_, err = SaveProduct(ctx, c, op, in, p)
	return err
}
