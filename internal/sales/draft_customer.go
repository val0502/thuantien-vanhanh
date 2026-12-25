package sales

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/db"
)

// Khách, thầu trên nháp và hóa đơn (specs/003-khach-hang câu chuyện 2; research R4, R8).

// findCustomer đọc khách id; không có thì lỗi nhập "Không có khách này".
func findCustomer(ctx context.Context, c db.Conn, id int64) (*customers.Customer, error) {
	cu, err := customers.Get(ctx, c, id)
	if errors.Is(err, customers.ErrNotFound) {
		return nil, inputErr("Không có khách này")
	}
	return cu, err
}

// lastContractor là thầu của hóa đơn chưa hủy gần nhất mà custID là khách (0 nếu đơn đó không có thầu hoặc
// khách chưa mua), kèm mã đơn đó.
func lastContractor(ctx context.Context, tx pgx.Tx, custID int64) (thau *int64, code string, err error) {
	err = tx.QueryRow(ctx, `SELECT contractor_id, code FROM sale_orders WHERE customer_id = $1 AND status = 'completed'
		ORDER BY created_at DESC, id DESC LIMIT 1`, custID).Scan(&thau, &code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	return thau, code, err
}

// SetDraftCustomer đặt khách của nháp (tiêu chí 2.5, 2.7); custID 0 = khách lẻ. Đổi sang khách khác thì ô Thầu
// điền lại theo hóa đơn chưa hủy gần nhất của khách đó (trống nếu đơn đó không có thầu); chọn lại đúng khách
// đang chọn thì không đổi gì. Bỏ khách: thầu tự điền bỏ theo, thầu chọn tay giữ.
func SetDraftCustomer(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, custID int64) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		var cur, thau *int64
		var from *string
		if err := tx.QueryRow(ctx, `SELECT customer_id, contractor_id, contractor_from FROM sale_drafts WHERE id = $1`, draftID).
			Scan(&cur, &thau, &from); err != nil {
			return err
		}
		if custID == 0 {
			if from != nil {
				thau, from = nil, nil
			}
			_, err := tx.Exec(ctx, `UPDATE sale_drafts SET customer_id = NULL, contractor_id = $2, contractor_from = $3 WHERE id = $1`,
				draftID, thau, from)
			return err
		}
		if cur != nil && *cur == custID {
			return nil
		}
		if _, err := findCustomer(ctx, tx, custID); err != nil {
			return err
		}
		newThau, code, err := lastContractor(ctx, tx, custID)
		if err != nil {
			return err
		}
		var newFrom *string
		if newThau != nil {
			newFrom = &code
		}
		if cur != nil {
			if err := unfillShipping(ctx, tx, draftID, *cur); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE sale_drafts SET customer_id = $2, contractor_id = $3, contractor_from = $4 WHERE id = $1`,
			draftID, custID, newThau, newFrom); err != nil {
			return err
		}
		return prefillShipping(ctx, tx, draftID)
	})
}

// SetDraftContractor đặt thầu của nháp (tiêu chí 2.6, 2.7); thauID 0 = không thầu. Chỉ người "là thầu"; trùng
// khách của đơn thì lỗi nhập. Thầu chọn tay: bỏ dấu tự điền.
func SetDraftContractor(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID, thauID int64) error {
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		var thau *int64
		if thauID != 0 {
			cu, err := findCustomer(ctx, tx, thauID)
			if err != nil {
				return err
			}
			if !cu.IsContractor {
				return inputErr("%s không phải thầu", cu.Code)
			}
			var cust *int64
			if err := tx.QueryRow(ctx, `SELECT customer_id FROM sale_drafts WHERE id = $1`, draftID).Scan(&cust); err != nil {
				return err
			}
			if cust != nil && *cust == thauID {
				return inputErr("Thầu trùng khách của đơn")
			}
			thau = &thauID
		}
		_, err := tx.Exec(ctx, `UPDATE sale_drafts SET contractor_id = $2, contractor_from = NULL WHERE id = $1`, draftID, thau)
		return err
	})
}

// attachCustomer gắn khách, thầu của in vào hóa đơn o (chép tên, số, địa chỉ lúc lưu, FR-103).
func attachCustomer(ctx context.Context, tx pgx.Tx, o *Order, in OrderInput) error {
	if in.CustomerID != 0 {
		cu, err := findCustomer(ctx, tx, in.CustomerID)
		if err != nil {
			return err
		}
		r := cu.Ref()
		o.CustomerID, o.Customer = &r.ID, &r
	}
	if in.ContractorID != 0 {
		if in.ContractorID == in.CustomerID {
			return inputErr("Thầu trùng khách của đơn")
		}
		cu, err := findCustomer(ctx, tx, in.ContractorID)
		if err != nil {
			return err
		}
		o.Contractor = &customers.Ref{ID: cu.ID, Code: cu.Code, Name: cu.Name}
	}
	return nil
}

// snap là trường field của bản chép khách r (nil khi khách lẻ) để ghi vào sale_orders.
func snap(r *customers.Ref, field string) *string {
	if r == nil {
		return nil
	}
	v := map[string]string{"code": r.Code, "name": r.Name, "phone": r.Phone, "address": r.Address}[field]
	return &v
}

func refPtr(r *customers.Ref) *int64 {
	if r == nil {
		return nil
	}
	return &r.ID
}
