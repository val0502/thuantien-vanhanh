package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
	"thuantien/internal/testkit"
)

func user(t *testing.T, tx pgx.Tx) int64 {
	t.Helper()
	var id int64
	err := tx.QueryRow(context.Background(),
		`INSERT INTO users (username, password_hash, role_id) VALUES ('audit_test', 'x', (SELECT id FROM roles WHERE is_director)) RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, tx pgx.Tx) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_id = 424242`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Nhật ký ghi trong cùng giao dịch với thay đổi: giao dịch rollback thì không còn dòng nào
// (constitution IV).
func TestRecord_CungGiaoDich(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	actor := user(t, tx)
	boom := errors.New("lỗi giữa chừng")
	err := db.WithTx(ctx, tx, func(inner pgx.Tx) error {
		if err := audit.Record(ctx, inner, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Product, EntityID: 424242,
			Field: "name", Old: audit.Text("A"), New: audit.Text("B")}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if n := count(t, tx); n != 0 {
		t.Fatalf("rollback mà còn %d dòng nhật ký", n)
	}
}

// Giá trị cũ, mới lưu id kèm chữ hiển thị (data-model.md audit_log.old_value, audit_log.new_value),
// để sau này thêm "quay lại giá trị cũ" được.
func TestRecord_GiaTriCoIDVaText(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	actor := user(t, tx)
	err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Product, EntityID: 424242,
		Field: "category", Old: audit.Ref(12, "SẮT THÉP>>SẮT HỘP"), New: audit.Ref(13, "SẮT THÉP>>SẮT ỐNG")})
	if err != nil {
		t.Fatal(err)
	}
	var oldRaw, newRaw []byte
	if err := tx.QueryRow(ctx, `SELECT old_value, new_value FROM audit_log WHERE entity_id = 424242`).Scan(&oldRaw, &newRaw); err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	if err := json.Unmarshal(oldRaw, &old); err != nil {
		t.Fatal(err)
	}
	if old["id"] != float64(12) || old["text"] != "SẮT THÉP>>SẮT HỘP" {
		t.Fatalf("old_value = %s", oldRaw)
	}

	entries, err := audit.List(ctx, tx, audit.Product, 424242)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].OldText() != "SẮT THÉP>>SẮT HỘP" || entries[0].NewText() != "SẮT THÉP>>SẮT ỐNG" {
		t.Fatalf("List = %+v", entries)
	}
	if entries[0].ActorName != "audit_test" {
		t.Fatalf("ActorName = %q", entries[0].ActorName)
	}
}

// create, delete, restore chép toàn bộ hàng.
func TestRecord_BanChup(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	actor := user(t, tx)
	snap := map[string]any{"code": "SH-2X4-12", "name": "Sắt hộp", "units": []map[string]any{{"unit": "m", "sentence": "1 cây = 6 m"}}}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Create, EntityType: audit.Product, EntityID: 424242,
		New: audit.Snapshot("SH-2X4-12 Sắt hộp", snap)}); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT new_value FROM audit_log WHERE entity_id = 424242`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Text     string         `json:"text"`
		Snapshot map[string]any `json:"snapshot"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != "SH-2X4-12 Sắt hộp" || got.Snapshot["code"] != "SH-2X4-12" || got.Snapshot["units"] == nil {
		t.Fatalf("new_value = %s", raw)
	}
}

func TestRecord_ThieuThongTinBiTuChoi(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	if err := audit.Record(ctx, tx, audit.Entry{Action: audit.Update, EntityType: audit.Product, EntityID: 1}); err == nil {
		t.Fatal("thiếu người làm mà vẫn ghi")
	}
}
