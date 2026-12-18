package sales

import (
	"context"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/pricing"
)

// SearchLimit là số hàng tối đa khi tìm hàng để bán (contracts/man-hinh.md GET /sales/products).
const SearchLimit = 20

// SaleProduct là một hàng tìm thấy để bán, kèm các đơn vị (cơ bản trước) và giá lẻ, giá sàn từng đơn vị.
type SaleProduct struct {
	catalog.Hit
	Units []pricing.UnitPrice
}

// SearchProducts tìm hàng để bán như tìm danh mục (FR-010: không dấu, mã, mã vạch, mã cũ, thuộc tính),
// chỉ hàng đang kinh doanh, tối đa SearchLimit hàng.
func SearchProducts(ctx context.Context, c db.Conn, q string) ([]SaleProduct, error) {
	hits, err := catalog.Search(ctx, c, catalog.SearchQuery{Text: q, Status: catalog.FilterActive, Limit: SearchLimit})
	if err != nil {
		return nil, err
	}
	out := make([]SaleProduct, len(hits))
	for i, h := range hits {
		ps, err := pricing.Get(ctx, c, h.ID)
		if err != nil {
			return nil, err
		}
		out[i] = SaleProduct{Hit: h, Units: ps.Units}
	}
	return out, nil
}
