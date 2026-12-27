package staff

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Job là một chức vụ (câu chuyện 4.6): Used là số nhân viên đang mang chức vụ đó.
type Job struct {
	ID            int64
	Name          string
	SuggestRoleID int64
	Used          int
}

// Jobs là các chức vụ theo thứ tự tạo (mặc định trước).
func Jobs(ctx context.Context, c db.Conn) ([]Job, error) {
	rows, err := c.Query(ctx, `SELECT j.id, j.name, COALESCE(j.suggest_role_id, 0), (SELECT count(*) FROM employees e WHERE e.job_id = j.id)
		FROM jobs j ORDER BY j.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Job])
}

// CreateJob thêm chức vụ name (không trùng, không phân biệt hoa thường).
func CreateJob(ctx context.Context, c db.Conn, actor *auth.User, name string) (int64, error) {
	if err := auth.Require(actor, auth.PermManageStaff, "thêm chức vụ"); err != nil {
		return 0, err
	}
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return 0, FieldErrors{"name": "Ghi tên chức vụ"}
	case utf8.RuneCountInString(name) > 60:
		return 0, FieldErrors{"name": "Tên chức vụ tối đa 60 ký tự"}
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE lower(name) = lower($1)`, name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return FieldErrors{"name": "Chức vụ đã có"}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO jobs (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Job, EntityID: id,
			New: audit.Snapshot(name, map[string]any{"name": name})})
	})
	return id, err
}

// DeleteJob xóa chức vụ id khi không nhân viên nào mang.
func DeleteJob(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermManageStaff, "xóa chức vụ"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var name string
		var used int
		err := tx.QueryRow(ctx, `SELECT name, (SELECT count(*) FROM employees WHERE job_id = j.id) FROM jobs j WHERE id = $1 FOR UPDATE`, id).Scan(&name, &used)
		if err == pgx.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if used > 0 {
			return &InputError{"Chức vụ " + name + " còn " + itoa(used) + " nhân viên; đổi chức vụ những người đó trước"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM jobs WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Job, EntityID: id,
			Old: audit.Snapshot(name, map[string]any{"name": name})})
	})
}
