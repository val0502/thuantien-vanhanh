// Package settings: thiết lập bán hàng do chủ chỉnh (constitution XIII; specs/002-ban-hang-tai-quay
// FR-030, FR-031, data-model.md settings, research R8). Giá trị mặc định viết ở đây; chưa có dòng trong
// bảng thì dùng mặc định. Đổi thiết lập ghi nhật ký cùng giao dịch.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// Khóa thiết lập (data-model.md settings).
const (
	KeyRoundingStep  = "sales.rounding_step"
	KeyRoundingMode  = "sales.rounding_mode"
	KeyStaffBelowFlr = "sales.staff_below_floor"
	KeyReturnDays    = "sales.return_days"
	KeyReturnFeePct  = "sales.return_fee_pct"
	KeyReturnWho     = "sales.return_who"
	KeyPaper         = "print.paper"
	KeyPrintCopies   = "print.copies"
	KeyDraftKeepDays = "sales.draft_keep_days"
	KeyBackdateDays  = "sales.backdate_days"
	KeyStoreName     = "store.name"
	KeyStoreAddress  = "store.address"
	KeyStorePhone    = "store.phone"
	KeyBankName      = "bank.name"
	KeyBankAccount   = "bank.account"
	KeyBankHolder    = "bank.holder"
	// KeyCashSlipLimit: hạn mức phiếu chi của người không có quyền Quản lý quỹ (specs/009-so-quy 3.4); 0 = tắt.
	KeyCashSlipLimit = "cash.slip_limit"
)

// AuditEntityID là entity_id cố định của mọi dòng nhật ký thiết lập (field = khóa).
const AuditEntityID int64 = 1

// Ai được trả hàng (sales.return_who).
const (
	ReturnOwner   = "owner"   // chỉ chủ (quyền return_any)
	ReturnSellers = "sellers" // mọi tài khoản bán hàng
)

// Khổ giấy in (print.paper).
const (
	PaperA4 = "A4"
	PaperA5 = "A5"
)

// SalesConfig là mọi thiết lập bán hàng đã đọc, có kiểu.
type SalesConfig struct {
	RoundingStep    int64
	RoundingMode    money.Mode
	StaffBelowFloor bool
	ReturnDays      int
	ReturnFeePct    *big.Rat
	ReturnWho       string
	Paper           string
	PrintCopies     int // số liên khi in hóa đơn, phiếu đổi trả (FR-053)
	DraftKeepDays   int // nháp không sửa quá số ngày này thì bị xóa (FR-075)
	BackdateDays    int // ngày bán lùi tối đa số ngày này; 0 = không cho lùi (003 FR-108)
	StoreName       string
	StoreAddress    string
	StorePhone      string
	BankName        string
	BankAccount     string
	BankHolder      string
	CashSlipLimit   int64 // 0 = không giới hạn
}

// def là một thiết lập: mặc định (dạng chuẩn), cách đọc chữ người nhập ra dạng chuẩn, cách viết để
// hiển thị (nhật ký, trang thiết lập), cách gán vào Sales.
type def struct {
	key   string
	label string
	value string // mặc định, dạng chuẩn
	parse func(string) (string, error)
	text  func(string) string
	apply func(*SalesConfig, string)
}

var defs = []def{
	{KeyRoundingStep, "Làm tròn khách cần trả tới (đồng)", "1", parseStep, intText,
		func(s *SalesConfig, v string) { s.RoundingStep, _ = strconv.ParseInt(v, 10, 64) }},
	{KeyRoundingMode, "Kiểu làm tròn", string(money.Down), oneOf(string(money.Down), string(money.Up), string(money.Nearest)), modeText,
		func(s *SalesConfig, v string) { s.RoundingMode = money.Mode(v) }},
	{KeyStaffBelowFlr, "Thu ngân được bán dưới giá sàn", "false", parseBool, boolText,
		func(s *SalesConfig, v string) { s.StaffBelowFloor = v == "true" }},
	{KeyReturnDays, "Số ngày được trả hàng", "7", parseDays, plainText,
		func(s *SalesConfig, v string) { s.ReturnDays, _ = strconv.Atoi(v) }},
	{KeyReturnFeePct, "Phí trả hàng (%)", "0", parsePct, pctText,
		func(s *SalesConfig, v string) { s.ReturnFeePct, _ = new(big.Rat).SetString(v) }},
	{KeyReturnWho, "Ai được trả hàng", ReturnOwner, oneOf(ReturnOwner, ReturnSellers), whoText,
		func(s *SalesConfig, v string) { s.ReturnWho = v }},
	{KeyPaper, "Khổ giấy in", PaperA4, oneOf(PaperA4, PaperA5), plainText,
		func(s *SalesConfig, v string) { s.Paper = v }},
	{KeyPrintCopies, "Số liên khi in hóa đơn, phiếu đổi trả", "2", oneOf("1", "2", "3"), plainText,
		func(s *SalesConfig, v string) { s.PrintCopies, _ = strconv.Atoi(v) }},
	{KeyDraftKeepDays, "Số ngày giữ nháp không ai sửa", "7", parseKeepDays, plainText,
		func(s *SalesConfig, v string) { s.DraftKeepDays, _ = strconv.Atoi(v) }},
	{KeyBackdateDays, "Số ngày được lùi ngày bán", "30", parseDays, plainText,
		func(s *SalesConfig, v string) { s.BackdateDays, _ = strconv.Atoi(v) }},
	{KeyStoreName, "Tên cửa hàng", "", parseText(false), plainText, // trống, cài khi lắp hệ thống (đặc tả 007 7.2)
		func(s *SalesConfig, v string) { s.StoreName = v }},
	{KeyStoreAddress, "Địa chỉ cửa hàng", "", parseText(false), plainText,
		func(s *SalesConfig, v string) { s.StoreAddress = v }},
	{KeyStorePhone, "Điện thoại cửa hàng", "", parseText(false), plainText,
		func(s *SalesConfig, v string) { s.StorePhone = v }},
	{KeyBankName, "Ngân hàng nhận chuyển khoản", "", parseText(false), plainText,
		func(s *SalesConfig, v string) { s.BankName = v }},
	{KeyBankAccount, "Số tài khoản", "", parseText(false), plainText,
		func(s *SalesConfig, v string) { s.BankAccount = v }},
	{KeyBankHolder, "Tên tài khoản", "", parseText(false), plainText,
		func(s *SalesConfig, v string) { s.BankHolder = v }},
	{KeyCashSlipLimit, "Hạn mức phiếu chi của thu ngân (đồng)", "0", parseLimit, limitText,
		func(s *SalesConfig, v string) { s.CashSlipLimit, _ = strconv.ParseInt(v, 10, 64) }},
}

// parseLimit đọc hạn mức: trống hoặc 0 là tắt.
func parseLimit(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "0", nil
	}
	n, err := parseUint(s)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

func limitText(v string) string {
	if v == "0" {
		return "Không giới hạn"
	}
	return intText(v)
}

// Label là tên hiện của thiết lập key ("" nếu không có), dùng ở trang Nhật ký.
func Label(key string) string {
	d, _ := find(key)
	return d.label
}

func find(key string) (def, bool) {
	for _, d := range defs {
		if d.key == key {
			return d, true
		}
	}
	return def{}, false
}

// Item là một thiết lập để hiện trên trang thiết lập.
type Item struct {
	Key, Label string
	Value      string // dạng chuẩn, để điền vào ô
	Text       string // dạng hiển thị
	Default    string
	Options    []Option // thiết lập chọn một trong vài giá trị; rỗng = ô chữ
}

// Option là một lựa chọn của thiết lập (giá trị chuẩn, chữ hiển thị).
type Option struct{ Value, Text string }

// options là các lựa chọn của thiết lập có danh sách giá trị cố định.
var options = map[string][]string{
	KeyRoundingStep:  {"1", "100", "500", "1000"},
	KeyRoundingMode:  {string(money.Down), string(money.Up), string(money.Nearest)},
	KeyStaffBelowFlr: {"false", "true"},
	KeyReturnWho:     {ReturnOwner, ReturnSellers},
	KeyPaper:         {PaperA4, PaperA5},
	KeyPrintCopies:   {"1", "2", "3"},
}

// Keys trả mọi khóa theo thứ tự hiển thị.
func Keys() []string {
	out := make([]string, len(defs))
	for i, d := range defs {
		out[i] = d.key
	}
	return out
}

// Items đọc mọi thiết lập kèm nhãn, theo thứ tự hiển thị.
func Items(ctx context.Context, c db.Conn) ([]Item, error) {
	stored, err := load(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(defs))
	for i, d := range defs {
		v := d.value
		if s, ok := stored[d.key]; ok {
			v = s
		}
		out[i] = Item{Key: d.key, Label: d.label, Value: v, Text: d.text(v), Default: d.value}
		known := false
		for _, o := range options[d.key] {
			out[i].Options = append(out[i].Options, Option{Value: o, Text: d.text(o)})
			known = known || o == v
		}
		if len(out[i].Options) > 0 && !known { // giá trị lạ (sửa tay trong bảng): vẫn hiện, không tự đổi khi lưu
			out[i].Options = append([]Option{{Value: v, Text: d.text(v)}}, out[i].Options...)
		}
	}
	return out, nil
}

// Sales đọc mọi thiết lập bán hàng (một câu SQL).
func Sales(ctx context.Context, c db.Conn) (*SalesConfig, error) {
	stored, err := load(ctx, c)
	if err != nil {
		return nil, err
	}
	s := &SalesConfig{}
	for _, d := range defs {
		v := d.value
		if sv, ok := stored[d.key]; ok {
			v = sv
		}
		d.apply(s, v)
	}
	return s, nil
}

func load(ctx context.Context, c db.Conn) (map[string]string, error) {
	rows, err := c.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, fmt.Errorf("đọc thiết lập: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, err
		}
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("thiết lập %s hỏng: %w", k, err)
		}
		if _, ok := find(k); ok {
			out[k] = v
		}
	}
	return out, rows.Err()
}

// Set đổi thiết lập key thành value (chữ người nhập, vd "1.000", "2,5"). Cần quyền "Sửa thiết lập";
// giá trị sai trả lỗi tiếng Việt, không đổi gì; giá trị như cũ thì không ghi gì.
func Set(ctx context.Context, c db.Conn, actor *auth.User, key, value string) error {
	if err := auth.Require(actor, auth.PermAdmin, "đổi thiết lập"); err != nil {
		return err
	}
	d, ok := find(key)
	if !ok {
		return fmt.Errorf("không có thiết lập %q", key)
	}
	v, err := d.parse(value)
	if err != nil {
		return &ValidationError{Key: key, Msg: d.label + ": " + err.Error()}
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		// Khóa theo khóa thiết lập: dòng chưa có thì FOR UPDATE không khóa được gì, hai người đổi lần đầu
		// cùng lúc sẽ ghi sai giá trị cũ vào nhật ký.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('settings:' || $1))`, key); err != nil {
			return err
		}
		old := d.value
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1 FOR UPDATE`, key).Scan(&raw)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			if err := json.Unmarshal(raw, &old); err != nil {
				return err
			}
		}
		if old == v {
			return nil
		}
		js, _ := json.Marshal(v)
		if _, err := tx.Exec(ctx, `INSERT INTO settings (key, value, updated_by) VALUES ($1, $2, $3)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			key, js, actor.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Setting,
			EntityID: AuditEntityID, Field: key,
			Old: &audit.Value{Value: old, Text: d.text(old)}, New: &audit.Value{Value: v, Text: d.text(v)}})
	})
}

// ValidationError: giá trị người nhập sai (trang thiết lập báo ở ô đó). Lỗi khác là lỗi máy chủ.
type ValidationError struct {
	Key, Msg string
}

func (e *ValidationError) Error() string { return e.Msg }

// --- đọc giá trị người nhập ---

var uintRe = regexp.MustCompile(`^([0-9]+|[0-9]{1,3}(\.[0-9]{3})+)$`)

// parseUint đọc số nguyên không âm, cho phép dấu chấm ngăn nghìn đúng chỗ ("1.000"; "1.5" sai).
func parseUint(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !uintRe.MatchString(s) {
		return 0, errors.New("phải là số nguyên không âm")
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(s, ".", ""), 10, 64)
	if err != nil {
		return 0, errors.New("số quá lớn")
	}
	return n, nil
}

func parseStep(s string) (string, error) {
	n, err := parseUint(s)
	if err != nil {
		return "", err
	}
	switch n {
	case 1, 100, 500, 1000:
		return strconv.FormatInt(n, 10), nil
	}
	return "", errors.New("chỉ được 1, 100, 500 hoặc 1.000 đồng")
}

func parseDays(s string) (string, error) {
	n, err := parseUint(s)
	if err != nil {
		return "", err
	}
	if n > 3650 {
		return "", errors.New("tối đa 3.650 ngày")
	}
	return strconv.FormatInt(n, 10), nil
}

var pctRe = regexp.MustCompile(`^[0-9]+([.,][0-9]{1,2})?$`)

// parseKeepDays: số ngày giữ nháp, ít nhất 1 (0 ngày thì nháp vừa lập đã hết hạn).
func parseKeepDays(s string) (string, error) {
	v, err := parseDays(s)
	if err != nil {
		return "", err
	}
	if v == "0" {
		return "", errors.New("ít nhất 1 ngày")
	}
	return v, nil
}

func parsePct(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !pctRe.MatchString(s) {
		return "", errors.New("phải là số từ 0 tới 100, tối đa 2 chữ số lẻ")
	}
	r, _ := new(big.Rat).SetString(strings.Replace(s, ",", ".", 1))
	if r.Cmp(big.NewRat(100, 1)) > 0 {
		return "", errors.New("phải là số từ 0 tới 100, tối đa 2 chữ số lẻ")
	}
	return strings.TrimRight(strings.TrimRight(r.FloatString(2), "0"), "."), nil
}

func parseBool(s string) (string, error) {
	switch strings.TrimSpace(s) {
	case "true", "1", "on":
		return "true", nil
	case "false", "0", "":
		return "false", nil
	}
	return "", errors.New("chỉ được có hoặc không")
}

func oneOf(allowed ...string) func(string) (string, error) {
	return func(s string) (string, error) {
		s = strings.TrimSpace(s)
		for _, a := range allowed {
			if s == a {
				return s, nil
			}
		}
		return "", fmt.Errorf("chỉ được %s", strings.Join(allowed, ", "))
	}
}

func parseText(required bool) func(string) (string, error) {
	return func(s string) (string, error) {
		s = strings.TrimSpace(s)
		if required && s == "" {
			return "", errors.New("không được để trống")
		}
		if len([]rune(s)) > 200 {
			return "", errors.New("tối đa 200 ký tự")
		}
		return s, nil
	}
}

// --- viết để hiển thị ---

func plainText(v string) string { return v }

func intText(v string) string {
	n, _ := strconv.ParseInt(v, 10, 64)
	return money.Format(n)
}

func pctText(v string) string { return strings.Replace(v, ".", ",", 1) }

func boolText(v string) string {
	if v == "true" {
		return "Có"
	}
	return "Không"
}

func modeText(v string) string {
	switch money.Mode(v) {
	case money.Down:
		return "Xuống"
	case money.Up:
		return "Lên"
	case money.Nearest:
		return "Gần nhất"
	}
	return v
}

func whoText(v string) string {
	if v == ReturnSellers {
		return "Mọi tài khoản bán hàng"
	}
	return "Chỉ chủ"
}
