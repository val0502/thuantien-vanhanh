package web

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// legacyPayWeb lập hóa đơn có giao kiểu bản 0.5.0 từ nháp đã điền ô giao (đường dẫn path), như dữ liệu thật còn
// lại sau khi lên 0.6.0 (specs/005-don-dat FR-317): từ 0.6.0 nháp có giao Lưu đơn đặt, không Hoàn thành được, nên
// test trang Chờ giao kiểu cũ dựng đơn bằng Hoàn thành như Khách lấy rồi ghi giao, chuyến trong cùng giao dịch.
// Trả id hóa đơn.
func legacyPayWeb(t *testing.T, s *Server, path, cash string) int64 {
	t.Helper()
	amount, err := parseMoney(cash)
	if err != nil || amount == nil {
		t.Fatalf("tiền %q: %v", cash, err)
	}
	return legacyPayID(t, s, draftOf(t, s, path).ID, *amount, s.Now())
}

// legacyPayID như legacyPayWeb cho nháp id, khách đưa cash tiền mặt, lúc now.
func legacyPayID(t *testing.T, s *Server, draftID, cash int64, now time.Time) int64 {
	t.Helper()
	ctx := context.Background()
	d, err := sales.GetDraft(ctx, s.DB, draftID)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var by int64
		if err := tx.QueryRow(ctx, `SELECT created_by FROM sale_drafts WHERE id = $1`, d.ID).Scan(&by); err != nil {
			return err
		}
		u, err := auth.UserByID(ctx, tx, by)
		if err != nil {
			return err
		}
		sh := d.Shipping
		if err := sales.SetDraftShipping(ctx, tx, u, now, d.ID, sales.ShippingInput{Method: "pickup"}); err != nil {
			return err
		}
		o, err := sales.Pay(ctx, tx, u, now, d.ID, sales.Payment{Cash: cash})
		if err != nil {
			return err
		}
		method, day := sh.Method, sh.Date
		if method == "later" {
			method = "pickup"
		}
		if day.IsZero() {
			day = o.CreatedAt
		}
		var crew delivery.AssignInput
		switch method {
		case "own":
			crew = delivery.AssignInput{VehicleID: sh.VehicleID, DriverID: sh.DriverID, Helpers: sh.Helpers}
		case "outside":
			crew = delivery.AssignInput{Helpers: sh.Helpers, Carrier: sh.Carrier, CarrierFee: sh.CarrierFee}
		}
		id = o.ID
		return delivery.CreateForOrder(ctx, tx, u.ID, now, o.ID, delivery.Info{Method: method, Address: sh.Address,
			Phone: sh.Phone, Date: day, Note: sh.Note}, crew)
	})
	if err != nil {
		t.Fatalf("lập đơn giao kiểu cũ: %v", err)
	}
	return id
}
