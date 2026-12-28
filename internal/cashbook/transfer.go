package cashbook

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// TransferInput là lần chuyển tiền giữa hai quỹ (nộp tiền mặt vào ngân hàng, rút về két; câu chuyện 4).
type TransferInput struct {
	From, To Fund
	Amount   int64
	Note     string
}

// FundTransfer là một phiếu chuyển quỹ (mã CQ).
type FundTransfer struct {
	ID               int64
	Code             string
	From, To         Fund
	FromName, ToName string
	Amount           int64
	Note             string
	CreatedAt        time.Time
	CreatedBy        string
	Voided           bool
	VoidReason       string
	VoidedBy         string
	VoidedAt         *time.Time
}

// fundUsable kiểm quỹ f dùng được cho phiếu mới: tiền mặt hoặc tài khoản đang dùng.
func fundUsable(ctx context.Context, c db.Conn, f Fund) error {
	if f.Cash {
		return nil
	}
	if f.AccountID == 0 {
		return inputErr("Chọn quỹ: tiền mặt hoặc một tài khoản ngân hàng")
	}
	a, err := bankacct.Get(ctx, c, f.AccountID)
	if errors.Is(err, bankacct.ErrNotFound) {
		return inputErr("Quỹ tài khoản ngân hàng này không có")
	} else if err != nil {
		return err
	}
	if !a.Active {
		return inputErr("Tài khoản %s đã thôi dùng, chọn quỹ khác", a.Display())
	}
	return nil
}

// fundSource kiểm quỹ đi của chuyển quỹ (4.4): tiền mặt, tài khoản có trong máy (kể cả đã thôi dùng, để chuyển hết
// tiền đi) hoặc quỹ "chưa rõ tài khoản".
func fundSource(ctx context.Context, c db.Conn, f Fund) error {
	if f.Cash || f == Unknown {
		return nil
	}
	if _, err := bankacct.Get(ctx, c, f.AccountID); errors.Is(err, bankacct.ErrNotFound) {
		return inputErr("Quỹ tài khoản ngân hàng này không có")
	} else if err != nil {
		return err
	}
	return nil
}

func fundAcct(f Fund) *int64 {
	if f.Cash {
		return nil
	}
	return &f.AccountID
}

// Transfer chuyển quỹ lúc now (4.1, 4.2; quyền Quản lý quỹ): mã CQ, quỹ đi chi, quỹ đến thu; không tính thu chi.
func Transfer(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, in TransferInput) (*FundTransfer, error) {
	if err := auth.Require(actor, auth.PermManageCash, "chuyển quỹ"); err != nil {
		return nil, err
	}
	if err := fundSource(ctx, c, in.From); err != nil {
		return nil, err
	}
	if err := fundUsable(ctx, c, in.To); err != nil {
		return nil, err
	}
	if in.From == in.To {
		return nil, inputErr("Quỹ đi và quỹ đến phải khác nhau")
	}
	if in.Amount <= 0 {
		return nil, inputErr("Số tiền phải lớn hơn 0")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 300 {
		return nil, inputErr("Ghi chú dài quá 300 chữ")
	}
	var code string
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var err error
		if code, err = sales.NextCode(ctx, tx, "CQ"); err != nil {
			return err
		}
		var id int64
		fromAcct := fundAcct(in.From)
		if in.From == Unknown {
			fromAcct = nil
		}
		if err := tx.QueryRow(ctx, `INSERT INTO fund_transfers (code, from_account_id, from_unknown, to_account_id, amount, note, created_at, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, code, fromAcct, in.From == Unknown, fundAcct(in.To), in.Amount, in.Note, now,
			actor.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.FundTransfer, EntityID: id,
			New: audit.Snapshot(fmt.Sprintf("Chuyển quỹ %s: %s từ %s sang %s", code, money.Format(in.Amount), in.From.Key(), in.To.Key()),
				map[string]any{"code": code, "from": in.From.Key(), "to": in.To.Key(), "amount": in.Amount, "note": in.Note})})
	})
	if err != nil {
		return nil, err
	}
	return GetTransfer(ctx, c, code)
}

// fundLabel là tên quỹ để hiện: "Tiền mặt" hoặc tên tài khoản.
func fundLabel(ctx context.Context, c db.Conn, f Fund) string {
	switch {
	case f.Cash:
		return "Tiền mặt"
	case f.AccountID == 0:
		return "Chuyển khoản chưa rõ tài khoản"
	}
	if a, err := bankacct.Get(ctx, c, f.AccountID); err == nil {
		return a.Display()
	}
	return "Tài khoản " + f.Key()
}

// GetTransfer đọc phiếu chuyển quỹ theo mã (ErrNotFound nếu không có).
func GetTransfer(ctx context.Context, c db.Conn, code string) (*FundTransfer, error) {
	t := &FundTransfer{}
	var from, to *int64
	var fromUnknown bool
	err := c.QueryRow(ctx, `SELECT t.id, t.code, t.from_account_id, t.from_unknown, t.to_account_id, t.amount, t.note, t.created_at, u.username,
			x.reason IS NOT NULL, coalesce(x.reason, ''), coalesce(xu.username, ''), x.voided_at
		FROM fund_transfers t JOIN users u ON u.id = t.created_by
		LEFT JOIN cash_voids x ON x.doc_type = 'fund_transfer' AND x.doc_id = t.id
		LEFT JOIN users xu ON xu.id = x.voided_by
		WHERE t.code = $1`, strings.ToUpper(strings.TrimSpace(code))).Scan(&t.ID, &t.Code, &from, &fromUnknown, &to, &t.Amount, &t.Note,
		&t.CreatedAt, &t.CreatedBy, &t.Voided, &t.VoidReason, &t.VoidedBy, &t.VoidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.From, t.To = Cash, Cash
	if from != nil {
		t.From = Account(*from)
	} else if fromUnknown {
		t.From = Unknown
	}
	if to != nil {
		t.To = Account(*to)
	}
	t.FromName, t.ToName = fundLabel(ctx, c, t.From), fundLabel(ctx, c, t.To)
	return t, nil
}
