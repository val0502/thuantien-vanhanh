package customers

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Nhập danh sách khách KiotViet một lần vào ngày chốt (specs/003-khach-hang câu chuyện 6, quyết định 12;
// research R2, R11): kiểm hết các dòng, có lỗi thì không ghi gì; mã giữ nguyên; bộ đếm KH đặt bằng số lớn
// nhất trong các mã KH + chữ số (không lùi).

// ImportRow là một dòng của file (đã đọc bằng kiotviet.ReadCustomers). CreatedAt zero: lấy lúc nhập, trừ khi
// CreatedRaw có chữ (ngày sai dạng: lỗi).
type ImportRow struct {
	Line                       int
	Code, Name, Phone, Address string
	CreatedAt                  time.Time
	CreatedRaw                 string
}

// RowError là lỗi của một dòng file.
type RowError struct {
	Line   int
	Code   string
	Reason string
}

func (e RowError) Error() string { return fmt.Sprintf("Dòng %d: %s", e.Line, e.Reason) }

// ImportError gom lỗi các dòng; có lỗi thì không dòng nào được nhập.
type ImportError struct{ Rows []RowError }

func (e *ImportError) Error() string {
	s := make([]string, len(e.Rows))
	for i, r := range e.Rows {
		s[i] = r.Error()
	}
	return strings.Join(s, "; ")
}

var khCode = regexp.MustCompile(`^KH(\d+)$`)

// Import ghi mọi dòng thành khách trong một giao dịch, người tạo là actor (chỉ người có quyền quản lý
// khách). Trả số khách đã nhập; dòng lỗi: *ImportError, không ghi gì.
func Import(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, rows []ImportRow) (int, error) {
	if err := auth.Require(actor, auth.PermManageCustomers, "nhập danh sách khách"); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, &InputError{"File không có khách nào"}
	}
	var bad []RowError
	first := map[string]int{}
	phoneLine := map[string]int{} // số đã chuẩn → dòng đầu tiên có số đó (011: một số một khách)
	norms := make([]string, len(rows))
	for i := range rows {
		r := &rows[i]
		r.Code, r.Name = strings.TrimSpace(r.Code), strings.TrimSpace(r.Name)
		fail := func(format string, args ...any) {
			bad = append(bad, RowError{Line: r.Line, Code: r.Code, Reason: fmt.Sprintf(format, args...)})
		}
		switch {
		case r.Code == "":
			fail("thiếu mã khách")
			continue
		case strings.ContainsFunc(r.Code, unicode.IsSpace):
			fail("mã %q có khoảng trắng", r.Code)
			continue
		}
		key := strings.ToUpper(r.Code) // chỉ khác hoa thường là trùng (quyết định 21)
		if l, ok := first[key]; ok {
			fail("mã %s trùng dòng %d", r.Code, l)
			continue
		}
		first[key] = r.Line
		if r.Name == "" {
			fail("thiếu tên khách")
			continue
		}
		in := Input{Name: r.Name, Phone: r.Phone, Address: r.Address}
		if err := in.clean(); err != nil {
			fail("%s", err.Error())
			continue
		}
		r.Phone, r.Address = in.Phone, in.Address
		norm, err := NormalizePhone(r.Phone)
		if err != nil {
			fail("%s", err.Error())
			continue
		}
		if l, ok := phoneLine[norm]; ok && norm != "" {
			fail("số điện thoại trùng dòng %d", l)
			continue
		}
		if norm != "" {
			phoneLine[norm] = r.Line
		}
		norms[i], r.Phone = norm, storedPhone(r.Phone, norm)
		if r.CreatedAt.IsZero() && strings.TrimSpace(r.CreatedRaw) != "" {
			fail("ngày tạo %q không đọc được", r.CreatedRaw)
		}
	}
	// Số đã là của khách đang có (so dạng đã chuẩn, như khi tạo khách); báo cùng các lỗi trên.
	owners, err := phoneOwners(ctx, c, norms)
	if err != nil {
		return 0, err
	}
	for i, r := range rows {
		// Cùng mã: là chính khách đó (nhập lại), báo "mã đã có" ở dưới thay vì trùng số.
		if code, ok := owners[norms[i]]; ok && norms[i] != "" && !strings.EqualFold(code, r.Code) {
			bad = append(bad, RowError{Line: r.Line, Code: r.Code, Reason: "số điện thoại là của " + code})
		}
	}
	sort.SliceStable(bad, func(i, j int) bool { return bad[i].Line < bad[j].Line })
	if len(bad) > 0 {
		return 0, &ImportError{Rows: bad}
	}
	err = db.WithTx(ctx, c, func(tx pgx.Tx) error {
		codes := make([]string, len(rows))
		for i, r := range rows {
			codes[i] = strings.ToUpper(r.Code)
		}
		rs, err := tx.Query(ctx, `SELECT upper(code) FROM customers WHERE upper(code) = ANY($1)`, codes)
		if err != nil {
			return err
		}
		have, err := pgx.CollectRows(rs, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(have) > 0 {
			exists := map[string]bool{}
			for _, h := range have {
				exists[h] = true
			}
			for _, r := range rows {
				if exists[strings.ToUpper(r.Code)] {
					bad = append(bad, RowError{Line: r.Line, Code: r.Code, Reason: fmt.Sprintf("mã %s đã có trong hệ thống", r.Code)})
				}
			}
			return &ImportError{Rows: bad}
		}
		var top int64
		for _, r := range rows {
			at := r.CreatedAt
			if at.IsZero() {
				at = now
			}
			var id int64
			if err := tx.QueryRow(ctx, `INSERT INTO customers (code, name, phone, address, is_contractor, created_at, created_by)
				VALUES ($1, $2, $3, $4, false, $5, $6) RETURNING id`, r.Code, r.Name, r.Phone, r.Address, at, actor.ID).Scan(&id); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Customer,
				EntityID: id, New: snapshot(&Customer{Code: r.Code, Name: r.Name, Phone: r.Phone, Address: r.Address})}); err != nil {
				return err
			}
			if m := khCode.FindStringSubmatch(r.Code); m != nil {
				if n, err := strconv.ParseInt(m[1], 10, 64); err == nil && n > top {
					top = n
				}
			}
		}
		_, err = tx.Exec(ctx, `UPDATE doc_counters SET last = GREATEST(last, $1) WHERE prefix = 'KH'`, top)
		return err
	})
	if err != nil {
		var ie *ImportError
		if errors.As(err, &ie) {
			return 0, ie
		}
		return 0, err
	}
	return len(rows), nil
}

// phoneOwners: mã khách đang giữ từng số (dạng đã chuẩn) trong norms.
func phoneOwners(ctx context.Context, c db.Conn, norms []string) (map[string]string, error) {
	rs, err := c.Query(ctx, `SELECT `+phoneDigitsSQL+`, c.code FROM customers c WHERE `+phoneDigitsSQL+` = ANY($1)`, norms)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]string{}
	for rs.Next() {
		var k, code string
		if err := rs.Scan(&k, &code); err != nil {
			return nil, err
		}
		out[k] = code
	}
	return out, rs.Err()
}
