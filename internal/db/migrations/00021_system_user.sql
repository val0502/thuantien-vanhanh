-- Tài khoản "he_thong": người làm của các việc máy tự làm, để nhật ký luôn có người làm (audit_log.actor_id
-- NOT NULL). Đầu tiên là xóa nháp hết hạn (specs/002-ban-hang-tai-quay FR-075, 21/12/2026). Không đăng nhập
-- được: active = false và mật khẩu băm không hợp lệ.

-- +goose Up
INSERT INTO users (username, password_hash, role, active) VALUES ('he_thong', '!', 'staff', false);

-- +goose Down
DELETE FROM users WHERE username = 'he_thong';
