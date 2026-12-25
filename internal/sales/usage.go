package sales

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

// Hàng đã có trên đơn bán không xóa được, chỉ ngừng kinh doanh (FR-063; đặc tả 001 FR-017). Dòng trả và
// hàng mới của phiếu đổi trả đều là dòng gắn một đơn bán nên cũng được chặn qua đây.
func init() { catalog.RegisterUsageChecker(saleUsage) }

func saleUsage(ctx context.Context, c db.Conn, productID int64) (bool, string, error) {
	var code string
	err := c.QueryRow(ctx, `SELECT o.code FROM sale_lines l JOIN sale_orders o ON o.id = l.order_id
		WHERE l.product_id = $1 ORDER BY o.id LIMIT 1`, productID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, "đã có trên đơn bán " + code, nil
}
