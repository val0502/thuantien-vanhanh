// Package prefs lưu cách bày bảng danh sách của từng tài khoản (spec "Bảng danh sách hàng" đợt B;
// data-model user_list_prefs): cột hiện, thứ tự, độ rộng, số dòng một trang. Gói này chỉ cất và đọc;
// khóa cột nào hợp lệ do nơi dựng bảng (web) kiểm.
package prefs

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// Column là một cột đang hiện. Width 0 là tự co.
type Column struct {
	Key   string `json:"key"`
	Width int    `json:"width,omitempty"`
}

// List là cách bày đã lưu của một danh sách. nil là chưa lưu (dùng mặc định); Columns rỗng (khác nil)
// là chỉ còn cột luôn hiện. PageSize 0 là Tất cả.
type List struct {
	Columns  []Column
	PageSize *int
}

// Load đọc cách bày của tài khoản userID cho danh sách listKey.
func Load(ctx context.Context, c db.Conn, userID int64, listKey string) (List, error) {
	var raw []byte
	var l List
	err := c.QueryRow(ctx, `SELECT columns, page_size FROM user_list_prefs WHERE user_id = $1 AND list_key = $2`,
		userID, listKey).Scan(&raw, &l.PageSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return List{}, nil
	}
	if err != nil {
		return List{}, err
	}
	if raw != nil {
		l.Columns = []Column{}
		if err := json.Unmarshal(raw, &l.Columns); err != nil {
			return List{}, err
		}
	}
	return l, nil
}

// SaveColumns thay cả danh sách cột hiện (theo thứ tự).
func SaveColumns(ctx context.Context, c db.Conn, userID int64, listKey string, cols []Column) error {
	if cols == nil {
		cols = []Column{}
	}
	raw, err := json.Marshal(cols)
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, `INSERT INTO user_list_prefs (user_id, list_key, columns) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, list_key) DO UPDATE SET columns = EXCLUDED.columns, updated_at = now()`,
		userID, listKey, raw)
	return err
}

// ResetColumns về cột mặc định, giữ số dòng một trang.
func ResetColumns(ctx context.Context, c db.Conn, userID int64, listKey string) error {
	_, err := c.Exec(ctx, `UPDATE user_list_prefs SET columns = NULL, updated_at = now()
		WHERE user_id = $1 AND list_key = $2`, userID, listKey)
	return err
}

// SavePageSize lưu số dòng một trang (20, 50, 100; 0 là Tất cả).
func SavePageSize(ctx context.Context, c db.Conn, userID int64, listKey string, size int) error {
	_, err := c.Exec(ctx, `INSERT INTO user_list_prefs (user_id, list_key, page_size) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, list_key) DO UPDATE SET page_size = EXCLUDED.page_size, updated_at = now()`,
		userID, listKey, size)
	return err
}
