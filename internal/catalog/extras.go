package catalog

import (
	"context"
	"math/big"
	"time"

	"thuantien/internal/db"
)

// RowExtra là dữ liệu cho các cột chọn thêm của bảng danh sách hàng (spec "Bảng danh sách hàng" đợt B):
// Mã vạch, Mã cũ, Trọng lượng, Ngày thêm, từng thuộc tính.
type RowExtra struct {
	Barcodes  []string         // mã vạch của hàng và các đơn vị quy đổi
	OldCodes  []string         // mã cũ của hàng và các đơn vị quy đổi (chưa nhả)
	Weight    string           // kg trên 1 đơn vị cơ bản; rỗng = chưa có
	CreatedAt time.Time        // ngày thêm hàng
	Attrs     map[int64]string // mã thuộc tính → giá trị
	Booked    *big.Rat         // số đang đặt (đơn vị cơ bản; 005 câu chuyện 7); nil = không có
	// Tồn, giá vốn bình quân, kiểm lần cuối (specs/006-nhap-hang câu chuyện 6). Hàng chế biến không có tồn riêng
	// (Stock nil). Avg nil = chưa có giá vốn; nơi gọi chỉ đưa ra khi người xem có quyền xem giá vốn.
	Stock     *big.Rat
	Avg       *big.Rat
	CountedOn *time.Time
}

// RowExtras đọc dữ liệu thêm của các hàng ids (chỉ các dòng của trang đang xem).
func RowExtras(ctx context.Context, c db.Conn, ids []int64) (map[int64]*RowExtra, error) {
	out := map[int64]*RowExtra{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := c.Query(ctx, `SELECT p.id, p.weight_kg, p.created_at,
			EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id), COALESCE(s.qty, 0), s.avg_cost, s.counted_on,
			ARRAY(SELECT b.barcode FROM barcodes b WHERE b.product_id = p.id AND b.released_at IS NULL ORDER BY b.id),
			ARRAY(SELECT pc.code FROM product_codes pc WHERE pc.product_id = p.id AND pc.kind <> 'current'
				AND pc.released_at IS NULL ORDER BY pc.id)
		FROM products p LEFT JOIN product_stock s ON s.product_id = p.id WHERE p.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var w, stock, avg db.Decimal
		var processed bool
		e := &RowExtra{Attrs: map[int64]string{}}
		if err := rows.Scan(&id, &w, &e.CreatedAt, &processed, &stock, &avg, &e.CountedOn, &e.Barcodes, &e.OldCodes); err != nil {
			rows.Close()
			return nil, err
		}
		if w.Valid {
			e.Weight = kg(w.Rat)
		}
		if !processed {
			e.Stock, e.Avg = stock.Rat, avg.Rat
		}
		out[id] = e
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = c.Query(ctx, `SELECT product_id, attribute_id, value FROM product_attributes WHERE product_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, aid int64
		var v string
		if err := rows.Scan(&pid, &aid, &v); err != nil {
			return nil, err
		}
		if e := out[pid]; e != nil {
			e.Attrs[aid] = v
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	booked, err := Booked(ctx, c, ids)
	if err != nil {
		return nil, err
	}
	for id, q := range booked {
		if e := out[id]; e != nil {
			e.Booked = q
		}
	}
	return out, nil
}
