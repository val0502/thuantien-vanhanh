package sales

import (
	"fmt"
	"math/big"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/money"
	"thuantien/internal/settings"
)

// BelowFloorLine là một dòng bán dưới giá sàn: giá bán thực (FR-020, phần nguyên đồng để báo) và giá sàn.
type BelowFloorLine struct {
	Position    int
	ProductCode string
	UnitName    string
	Effective   int64
	Floor       int64
}

// BelowFloorError: đơn có dòng dưới giá sàn mà người lập không được phép (FR-021). Lời báo nêu từng dòng.
type BelowFloorError struct{ Lines []BelowFloorLine }

func (e *BelowFloorError) Error() string {
	parts := make([]string, len(e.Lines))
	for i, l := range e.Lines {
		parts[i] = fmt.Sprintf("Dòng %d: %s (%s) giá bán thực %s dưới giá sàn %s",
			l.Position, l.ProductCode, l.UnitName, money.Format(l.Effective), money.Format(l.Floor))
	}
	return "Không lưu được, bán dưới giá sàn. " + strings.Join(parts, "; ")
}

// checkFloor đánh dấu các dòng bán dưới giá sàn: thành tiền − phần giảm đơn < giá sàn × số lượng, so
// bằng big.Rat, không làm tròn (research R5). Dòng dưới giá sàn chỉ lưu được khi người lập có quyền
// sell_below_floor, hoặc thiết lập cho thu ngân bán dưới giá sàn, hoặc hàng có dấu cho bán dưới giá sàn.
// Gọi sau khi đã chia giảm đơn.
func checkFloor(o *Order, actor *auth.User, cfg *settings.SalesConfig) error {
	var bad []BelowFloorLine
	for i := range o.Lines {
		l := &o.Lines[i]
		if l.FloorPrice == nil {
			continue
		}
		net := new(big.Rat).SetInt64(l.Amount - l.OrderDiscountShare)
		min := new(big.Rat).Mul(new(big.Rat).SetInt64(*l.FloorPrice), l.Qty)
		if net.Cmp(min) >= 0 {
			continue
		}
		l.BelowFloor = true
		if l.allowBelowFloor || cfg.StaffBelowFloor || auth.Can(actor, auth.PermSellBelowFloor) {
			continue
		}
		bad = append(bad, BelowFloorLine{Position: l.Position, ProductCode: l.ProductCode, UnitName: l.UnitName,
			Effective: money.Floor(net.Quo(net, l.Qty)), Floor: *l.FloorPrice})
	}
	if len(bad) > 0 {
		return &BelowFloorError{Lines: bad}
	}
	return nil
}
