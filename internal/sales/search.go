package sales

import (
	"context"
	"errors"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/pricing"
)

// SearchLimit là số hàng tối đa khi tìm hàng để bán (contracts/man-hinh.md GET /sales/products).
const SearchLimit = 30 // đặc tả 11.13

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

// BrowseQuery: khung lọc màn hình bán hàng (tiêu chí 11.15): nhóm (gồm nhóm con), thuộc tính, chữ, trang.
type BrowseQuery struct {
	CategoryIDs []int64
	Attrs       map[int64][]string
	Text        string
	Page, Size  int // Page từ 1; quá số trang thì lấy trang cuối
}

// BrowseResult: một trang hàng đang bán, kèm giá lẻ các đơn vị.
type BrowseResult struct {
	Rows        []SaleProduct
	Hits        int
	Page, Pages int
}

// Browse lọc hàng đang bán theo q, lấy một trang (mỗi hàng một ô, không gom nhóm cùng loại).
func Browse(ctx context.Context, c db.Conn, q BrowseQuery) (*BrowseResult, error) {
	hits, err := catalog.Search(ctx, c, catalog.SearchQuery{Text: q.Text, CategoryIDs: q.CategoryIDs, Attrs: q.Attrs, Status: catalog.FilterActive})
	if err != nil {
		return nil, err
	}
	size := max(q.Size, 1)
	res := &BrowseResult{Hits: len(hits), Pages: max((len(hits)+size-1)/size, 1)}
	res.Page = min(max(q.Page, 1), res.Pages)
	from := (res.Page - 1) * size
	for _, h := range hits[min(from, len(hits)):min(from+size, len(hits))] {
		ps, err := pricing.Get(ctx, c, h.ID)
		if errors.Is(err, pricing.ErrNoProduct) {
			continue // vừa bị xóa giữa lúc tìm và lúc đọc giá
		}
		if err != nil {
			return nil, err
		}
		res.Rows = append(res.Rows, SaleProduct{Hit: h, Units: ps.Units})
	}
	return res, nil
}
