package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// colOf là cột của bước thấy trên thẻ: Tới nơi vẫn ở cột Đang giao.
func colOf(step string) int {
	switch step {
	case "waiting":
		return 0
	case "prepared":
		return 1
	case "on_road", "arrived":
		return 2
	case "delivered":
		return 3
	}
	return -1
}

var colStep = []string{"waiting", "prepared", "on_road", "delivered"}

// Move là kéo thẻ chuyến id từ cột của bước from (bước người kéo thấy) sang cột của bước to (câu chuyện 8 tiêu
// chí 7, quyết định 33): tới trước nhiều cột thì bấm lần lượt các bước ở giữa trong một giao dịch (một bước hỏng
// thì không ghi gì, vd ErrNeedAssign); lùi chỉ một cột; chuyến hẹn lấy không vào Đang giao; đơn lùi ngày kéo
// sang Đã giao là Giao xong nhập bù. Thả lại cột cũ: không làm gì.
func Move(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, from, to string) error {
	if err := auth.Require(actor, auth.PermSell, "giao hàng"); err != nil {
		return err
	}
	a, b := colOf(from), colOf(to)
	if a < 0 || b < 0 {
		return &InputError{"Cột không đúng"}
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		t, err := lockTrip(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.Seen() != from {
			return ErrStepChanged
		}
		pickup := t.Info.Method == "pickup"
		if pickup && b == 2 {
			return &InputError{"Khách hẹn lấy: không có bước Đang giao"}
		}
		switch {
		case a == b:
			return nil
		case b < a:
			if a-b > 1 && !(pickup && a == 3 && b == 1) {
				return &InputError{"Chỉ lùi được một cột mỗi lần"}
			}
			if from == "arrived" {
				if err := Undo(ctx, tx, actor, now, id, "arrived"); err != nil {
					return err
				}
				from = "on_road"
			}
			return Undo(ctx, tx, actor, now, id, from)
		case b == 3 && t.Backdated && a < 2:
			return Step(ctx, tx, actor, now, id, from, "delivered")
		}
		cur := from
		for i := a + 1; i <= b; i++ {
			next := colStep[i]
			if pickup && next == "on_road" {
				continue
			}
			if err := Step(ctx, tx, actor, now, id, cur, next); err != nil {
				return err
			}
			cur = next
		}
		return nil
	})
}
