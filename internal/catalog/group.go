package catalog

import (
	"context"
	"strings"

	"thuantien/internal/db"
)

// FamilyGroup là dòng nhóm cùng loại trong danh sách (quyết định giao diện 14/12/2026, FR-004).
type FamilyGroup struct {
	ID      int64
	Code    string
	Name    string
	Size    int  // số hàng của nhóm theo bộ lọc trạng thái
	Matched int  // số hàng của nhóm có trong kết quả (đang hiện dưới dòng nhóm)
	Open    bool // có tìm thì mở (hàng khớp nằm dưới); không tìm thì gập
}

// ListRow là một dòng của danh sách: dòng nhóm (Group khác nil) hoặc dòng hàng (Hit).
type ListRow struct {
	Group    *FamilyGroup
	Hit      *Hit
	MemberOf int64 // dòng hàng nằm dưới dòng nhóm này (FamilyID); 0 = hàng lẻ
}

// ListResult là danh sách đã gom nhóm.
type ListResult struct {
	Rows []ListRow
	Hits int  // số hàng ra (không tính dòng nhóm), trước khi cắt
	More bool // còn dòng chưa hiện vì quá giới hạn
}

// List tìm (Search) rồi gom theo nhóm cùng loại (GroupRows). limit: số dòng tối đa (0 = không giới
// hạn); có tìm thì đếm hàng, không tìm thì dòng nhóm gập đếm là 1.
func List(ctx context.Context, c db.Conn, q SearchQuery, limit int) (*ListResult, error) {
	q.Limit = 0
	hits, err := Search(ctx, c, q)
	if err != nil {
		return nil, err
	}
	sizes, err := FamilySizes(ctx, c, q.Status)
	if err != nil {
		return nil, err
	}
	rows, more := GroupRows(hits, sizes, strings.TrimSpace(q.Text) != "", limit)
	return &ListResult{Rows: rows, Hits: len(hits), More: more}, nil
}

// FamilySizes đếm số hàng chưa xóa của từng nhóm cùng loại theo bộ lọc trạng thái. Nhóm và thương
// hiệu là chung cả nhóm nên không cần lọc theo hai thứ đó.
func FamilySizes(ctx context.Context, c db.Conn, status StatusFilter) (map[int64]int, error) {
	where, err := statusWhere(status)
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT p.family_id, count(*) FROM products p
		WHERE p.family_id IS NOT NULL AND `+strings.Join(where, " AND ")+` GROUP BY p.family_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// GroupRows gom hits (đã xếp) theo nhóm cùng loại. Nhóm có 1 hàng thì hiện như hàng lẻ.
//   - Không tìm (searching false): mỗi nhóm một dòng gập, ở chỗ hàng đầu tiên của nhóm; không có dòng
//     hàng con (xổ ra thì nạp riêng). Giới hạn đếm dòng.
//   - Có tìm: cắt còn limit hàng trước, rồi mỗi nhóm một dòng mở ở chỗ hàng khớp tốt nhất, các hàng
//     khớp của nhóm nằm ngay dưới theo thứ tự xếp.
func GroupRows(hits []Hit, sizes map[int64]int, searching bool, limit int) ([]ListRow, bool) {
	more := false
	if searching && limit > 0 && len(hits) > limit {
		hits, more = hits[:limit], true
	}
	grouped := func(h *Hit) bool { return h.FamilyID != 0 && sizes[h.FamilyID] > 1 }
	members := map[int64][]*Hit{}
	for i := range hits {
		if h := &hits[i]; grouped(h) {
			members[h.FamilyID] = append(members[h.FamilyID], h)
		}
	}
	var rows []ListRow
	done := map[int64]bool{}
	for i := range hits {
		h := &hits[i]
		if !grouped(h) {
			rows = append(rows, ListRow{Hit: h})
		} else if !done[h.FamilyID] {
			done[h.FamilyID] = true
			ms := members[h.FamilyID]
			g := &FamilyGroup{ID: h.FamilyID, Code: h.FamilyCode, Name: h.Name, Size: sizes[h.FamilyID],
				Matched: len(ms), Open: searching}
			rows = append(rows, ListRow{Group: g})
			if searching {
				for _, m := range ms {
					rows = append(rows, ListRow{Hit: m, MemberOf: g.ID})
				}
			}
		}
		if !searching && limit > 0 && len(rows) > limit {
			return rows[:limit], true
		}
	}
	return rows, more
}
