package booking

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/delivery"
)

// Bảng Chờ giao bốn cột (specs/005-don-dat câu chuyện 6, research R5, R7) [GH-02]: phần giao của đơn đặt, chuyến
// mới (khung màu), và chuyến một đơn của bản 0.5.0 (FR-317: Chờ soạn, Đã soạn về Soạn hàng).

// Card là một thẻ trên bảng: một phần giao, hoặc một chuyến cũ 004 (Legacy khác nil).
type Card struct {
	PartID, BookingID int64
	Code              string // mã đơn đặt
	PartLabel         string // "phần n" khi đơn có từ hai phần
	Col               string
	Method            string
	Address           string
	ShipDate          time.Time
	ShowDate          bool // ngày giao khác hôm nay
	Late              bool // qua ngày giao mà chưa giao
	Customer          string
	Goods             []string
	More              int
	Ready             bool
	Signed            bool
	RunID             *int64
	RunColor          int // màu chuyến (0 = không trên chuyến)
	ReadOnly          bool // người xem chỉ xem (web đặt; specs/010-bao-cao FR-1012): không nút, không kéo
	SaleOrderID       *int64
	Debt              int64 // còn nợ của hóa đơn phần
	HasChange         bool  // đơn có trả hàng hoặc bớt hàng
	Version           int
	Legacy            *delivery.Card
}

// RunBox là khung một chuyến trong cột.
type RunBox struct {
	ReadOnly bool // như Card.ReadOnly
	Run      *Run
	Helpers  string
	Cards    []Card
	NotReady int // thẻ chưa soạn xong (Xe đi mờ)
}

// Column là một cột của bảng.
type Column struct {
	Key, Label string
	Cards      []Card   // thẻ ngoài khung chuyến
	Runs       []RunBox // khung chuyến (Soạn hàng, Đang giao)
	Count      int      // mọi thẻ của cột
}

// Board là bảng Chờ giao.
type Board struct{ Cols []Column }

// GetBoard dựng bảng lúc now (giờ Việt Nam): phần chưa gone; Xong hôm nay chỉ thẻ giao hôm nay.
func GetBoard(ctx context.Context, c db.Conn, now time.Time) (*Board, error) {
	today := localDate(now.In(vnZone))
	b := &Board{}
	idx := map[string]int{}
	for i, k := range [][2]string{{ColOrder, "Đơn đặt"}, {ColPrep, "Soạn hàng"}, {ColRoad, "Đang giao"}, {ColDone, "Xong hôm nay"}} {
		b.Cols = append(b.Cols, Column{Key: k[0], Label: k[1]})
		idx[k[0]] = i
	}
	rows, err := c.Query(ctx, `SELECT p.id, p.booking_id, b.code, n.no, n.total, p.col, b.ship_method, b.ship_address, b.ship_date,
			COALESCE(b.customer_code || ' ' || b.customer_name, ''), p.ready_at IS NOT NULL, p.signed_at IS NOT NULL, p.run_id,
			COALESCE(r.color, 0), p.sale_order_id,
			GREATEST(LEAST(m.delivered + CASE WHEN p.sale_order_id IS NULL AND p.col <> 'done' THEN
					COALESCE((SELECT sum(round(l.amount * pl.qty / l.qty)) FROM part_lines pl
						JOIN booking_lines l ON l.id = pl.booking_line_id WHERE pl.part_id = p.id), 0) ELSE 0 END,
				b.amount_due) - m.paid, 0)::bigint,
			EXISTS (SELECT 1 FROM booking_reductions d WHERE d.booking_id = b.id)
				OR EXISTS (SELECT 1 FROM sale_returns t JOIN sale_orders o ON o.id = t.order_id WHERE o.booking_id = b.id),
			p.version
		FROM parts p JOIN bookings b ON b.id = p.booking_id
			JOIN (SELECT id, row_number() OVER w AS no, count(*) OVER (PARTITION BY booking_id) AS total
				FROM parts WHERE col <> 'gone' AND booking_id IN (SELECT booking_id FROM parts WHERE `+boardVisible+`)
				WINDOW w AS (PARTITION BY booking_id ORDER BY created_at, id)) n ON n.id = p.id
			LEFT JOIN runs r ON r.id = p.run_id
			CROSS JOIN LATERAL (SELECT `+oweBase+`) m
		WHERE `+strings.ReplaceAll(boardVisible, "col", "p.col")+`
		ORDER BY b.ship_date, b.created_at, b.id, p.created_at, p.id`, today, today.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	cards, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Card, error) {
		var cd Card
		var no, total int
		err := r.Scan(&cd.PartID, &cd.BookingID, &cd.Code, &no, &total, &cd.Col, &cd.Method, &cd.Address, &cd.ShipDate,
			&cd.Customer, &cd.Ready, &cd.Signed, &cd.RunID, &cd.RunColor, &cd.SaleOrderID, &cd.Debt, &cd.HasChange, &cd.Version)
		if total > 1 {
			cd.PartLabel = "phần " + strconv.Itoa(no)
		}
		return cd, err
	})
	if err != nil {
		return nil, err
	}
	goods, err := partGoods(ctx, c, today)
	if err != nil {
		return nil, err
	}
	boxes := map[int64]*RunBox{}
	var runOrder []int64
	for i := range cards {
		cd := &cards[i]
		cd.ShipDate = time.Date(cd.ShipDate.Year(), cd.ShipDate.Month(), cd.ShipDate.Day(), 0, 0, 0, 0, vnZone)
		cd.ShowDate = !cd.ShipDate.Equal(today)
		cd.Late = cd.ShipDate.Before(today) && cd.Col != ColDone
		if cd.Customer == "" {
			cd.Customer = "Khách lẻ"
		}
		if g := goods[cd.PartID]; len(g) > delivery.BoardGoods {
			cd.Goods, cd.More = g[:delivery.BoardGoods], len(g)-delivery.BoardGoods
		} else {
			cd.Goods = g
		}
		col := &b.Cols[idx[cd.Col]]
		col.Count++
		if cd.RunID == nil || cd.Col == ColDone {
			col.Cards = append(col.Cards, *cd)
			continue
		}
		box, ok := boxes[*cd.RunID]
		if !ok {
			r, err := GetRun(ctx, c, *cd.RunID)
			if err != nil {
				return nil, err
			}
			hs, err := names(ctx, c, `SELECT c.id, c.name FROM run_helpers h JOIN employees c ON c.id = h.courier_id WHERE h.run_id = $1`, r.ID)
			if err != nil {
				return nil, err
			}
			box = &RunBox{Run: r, Helpers: joinNames(hs)}
			boxes[r.ID] = box
			runOrder = append(runOrder, r.ID)
		}
		box.Cards = append(box.Cards, *cd)
		if cd.Col == ColPrep && !cd.Ready {
			box.NotReady++
		}
	}
	sort.Slice(runOrder, func(i, j int) bool { return boxes[runOrder[i]].Run.No < boxes[runOrder[j]].Run.No })
	for _, id := range runOrder {
		box := boxes[id]
		key := ColPrep
		if box.Run.Step == "road" {
			key = ColRoad
		}
		col := &b.Cols[idx[key]]
		col.Runs = append(col.Runs, *box)
	}
	old, err := delivery.GetBoard(ctx, c, now)
	if err != nil {
		return nil, err
	}
	for _, oc := range old.Cols {
		key := map[string]string{"waiting": ColPrep, "prepared": ColPrep, "on_road": ColRoad, "delivered": ColDone}[oc.Step]
		col := &b.Cols[idx[key]]
		for i := range oc.Cards {
			lc := oc.Cards[i]
			col.Cards = append(col.Cards, Card{Code: lc.OrderCode, Col: key, Method: lc.Method, Address: lc.Address,
				ShipDate: lc.Date, ShowDate: lc.ShowDate, Late: lc.Late, Customer: lc.Customer, Goods: lc.Goods, More: lc.More,
				Debt: lc.Debt, HasChange: lc.HasReturn, Legacy: &lc})
			col.Count++
		}
	}
	return b, nil
}

// oweBase (với b là bookings): delivered = tổng các hóa đơn phần chưa hủy; paid = tiền đơn đặt (thu − hoàn) cộng tiền
// khách trả hóa đơn phần cách khác (lúc lập, phiếu thu thường, đổi trả trừ nợ). Còn nợ của thẻ, khung thẻ ("tính tới
// hết phần này") = max(min(delivered + tiền phần này nếu chưa có hóa đơn, tổng đơn) − paid, 0) (câu chuyện 5, 6).
const oweBase = `COALESCE((SELECT sum(o.amount_due) FROM sale_orders o WHERE o.booking_id = b.id AND o.status = 'completed'), 0) AS delivered,
	COALESCE((SELECT sum(CASE kind WHEN 'in' THEN amount ELSE -amount END) FROM booking_payments WHERE booking_id = b.id), 0)
	+ COALESCE((SELECT sum(x.amount_due - x.debt - x.booking_applied) FROM sale_orders o JOIN sale_order_balances x ON x.order_id = o.id
		WHERE o.booking_id = b.id AND o.status = 'completed'), 0) AS paid`

// boardVisible: phần hiện trên bảng (review T022: không đọc thẻ đã xong các ngày trước, chúng tăng mãi): chưa
// giao, hoặc giao xong trong ngày [$1, $2).
const boardVisible = `(col IN ('order', 'prep', 'road') OR col = 'done' AND delivered_at >= $1 AND delivered_at < $2)`

// partGoods là tóm tắt hàng của các phần trên bảng ngày today ("Tôn 4 dem 5 · 12 m"), theo thứ tự dòng đơn đặt.
func partGoods(ctx context.Context, c db.Conn, today time.Time) (map[int64][]string, error) {
	rows, err := c.Query(ctx, `SELECT pl.part_id, l.product_name || ' · ' || replace(trim_scale(pl.qty)::text, '.', ',') || ' ' || l.unit_name
		FROM part_lines pl JOIN parts p ON p.id = pl.part_id JOIN booking_lines l ON l.id = pl.booking_line_id
		WHERE `+strings.ReplaceAll(boardVisible, "col", "p.col")+` ORDER BY pl.part_id, l.position`, today, today.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var s string
		if err := rows.Scan(&id, &s); err != nil {
			return nil, err
		}
		out[id] = append(out[id], s)
	}
	return out, rows.Err()
}

func joinNames(m map[int64]string) string {
	ns := make([]string, 0, len(m))
	for _, n := range m {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return strings.Join(ns, ", ")
}
