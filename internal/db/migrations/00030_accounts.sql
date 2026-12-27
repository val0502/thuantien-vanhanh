-- Tài khoản, vai trò, quyền riêng, nhân viên (specs/007-tai-khoan-phan-quyen/data-model.md, research R1, R6, R10).
-- Vai trò thay users.role (owner/staff); quyền hợp lệ là danh sách trong code (internal/auth), không có bảng.
-- Người đi giao (couriers, 004) đổi tên thành employees: khóa ngoại của chuyến, xe đi, nháp giữ nguyên.

-- +goose Up
CREATE TABLE roles (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL CHECK (btrim(name) <> '' AND name = btrim(name) AND char_length(name) <= 60),
    is_director BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX roles_name_key ON roles (lower(name));
CREATE UNIQUE INDEX roles_one_director ON roles (is_director) WHERE is_director;

-- +goose StatementBegin
CREATE FUNCTION roles_keep_director() RETURNS trigger AS $$
BEGIN
    IF OLD.is_director THEN
        RAISE EXCEPTION 'không xóa được vai trò Giám đốc' USING ERRCODE = 'check_violation';
    END IF;
    RETURN OLD;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER roles_keep_director BEFORE DELETE ON roles FOR EACH ROW EXECUTE FUNCTION roles_keep_director();

CREATE TABLE role_perms (
    role_id BIGINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    perm    TEXT NOT NULL CHECK (btrim(perm) <> ''),
    PRIMARY KEY (role_id, perm)
);

INSERT INTO roles (name, is_director) VALUES ('Giám đốc', true);
INSERT INTO roles (name) VALUES ('Quản lý'), ('Thu ngân'), ('Thủ kho'), ('Quản trị hệ thống');
INSERT INTO role_perms (role_id, perm)
SELECT r.id, p.perm FROM roles r JOIN (VALUES
    ('Quản lý', 'view'), ('Quản lý', 'edit_catalog'), ('Quản lý', 'edit_price'), ('Quản lý', 'view_cost'),
    ('Quản lý', 'sell'), ('Quản lý', 'sell_below_floor'), ('Quản lý', 'return_any'), ('Quản lý', 'cancel_sale'),
    ('Quản lý', 'manage_customers'), ('Quản lý', 'purchase'), ('Quản lý', 'cancel_purchase'), ('Quản lý', 'count'),
    ('Quản lý', 'approve_count'), ('Quản lý', 'manage_staff'),
    ('Thu ngân', 'view'), ('Thu ngân', 'sell'),
    ('Thủ kho', 'view'), ('Thủ kho', 'edit_catalog'), ('Thủ kho', 'purchase'), ('Thủ kho', 'count'),
    ('Quản trị hệ thống', 'view'), ('Quản trị hệ thống', 'manage_access'), ('Quản trị hệ thống', 'admin'),
    ('Quản trị hệ thống', 'view_audit')
) AS p (role, perm) ON p.role = r.name;

CREATE TABLE jobs (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT NOT NULL CHECK (btrim(name) <> '' AND name = btrim(name) AND char_length(name) <= 60),
    suggest_role_id BIGINT REFERENCES roles (id) ON DELETE SET NULL
);
CREATE UNIQUE INDEX jobs_name_key ON jobs (lower(name));
INSERT INTO jobs (name, suggest_role_id)
SELECT j.name, r.id FROM (VALUES (1, 'Giám đốc'), (2, 'Quản lý'), (3, 'Thu ngân'), (4, 'Thủ kho'), (5, 'Tài xế'),
    (6, 'Phụ xe'), (7, 'Công nhân')) AS j (pos, name)
LEFT JOIN roles r ON r.name = j.name ORDER BY j.pos;

-- Người đi giao → nhân viên (đề xuất 22): mã NV theo thứ tự id; Tài xế nếu từng là tài xế của chuyến (004) hay xe
-- đi (005), còn lại Phụ xe; đã ngưng = đã nghỉ (ngày nghỉ trống).
ALTER TABLE couriers RENAME TO employees;
ALTER TABLE employees
    ADD COLUMN code             TEXT,
    ADD COLUMN job_id           BIGINT REFERENCES jobs (id),
    ADD COLUMN gender           TEXT NOT NULL DEFAULT '' CHECK (gender IN ('', 'female', 'male')),
    ADD COLUMN birth_date       DATE,
    ADD COLUMN zalo             TEXT NOT NULL DEFAULT '' CHECK (char_length(zalo) <= 30),
    ADD COLUMN address_now      TEXT NOT NULL DEFAULT '' CHECK (char_length(address_now) <= 200),
    ADD COLUMN contact_name     TEXT NOT NULL DEFAULT '' CHECK (char_length(contact_name) <= 80),
    ADD COLUMN contact_relation TEXT NOT NULL DEFAULT '' CHECK (char_length(contact_relation) <= 40),
    ADD COLUMN contact_phone    TEXT NOT NULL DEFAULT '' CHECK (char_length(contact_phone) <= 30),
    ADD COLUMN joined_on        DATE,
    ADD COLUMN contract_kind    TEXT NOT NULL DEFAULT ''
        CHECK (contract_kind IN ('', 'probation', 'official', 'seasonal', 'none')),
    ADD COLUMN contract_from    DATE,
    ADD COLUMN contract_to      DATE,
    ADD COLUMN license_class    TEXT NOT NULL DEFAULT '' CHECK (char_length(license_class) <= 10),
    ADD COLUMN license_no       TEXT NOT NULL DEFAULT '' CHECK (char_length(license_no) <= 30),
    ADD COLUMN license_until    DATE,
    ADD COLUMN note             TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    ADD COLUMN left_on          DATE,
    ADD COLUMN created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT employees_contract_check CHECK (contract_to IS NULL OR contract_from IS NULL OR contract_to >= contract_from);

UPDATE employees e SET code = 'NV' || lpad(n.rn::text, greatest(3, length(n.rn::text)), '0'),
    job_id = (SELECT id FROM jobs WHERE name = CASE WHEN EXISTS (SELECT 1 FROM delivery_trips t WHERE t.driver_id = e.id)
        OR EXISTS (SELECT 1 FROM runs r WHERE r.driver_id = e.id) THEN 'Tài xế' ELSE 'Phụ xe' END)
FROM (SELECT id, row_number() OVER (ORDER BY id) AS rn FROM employees) n WHERE n.id = e.id;

ALTER TABLE employees
    ALTER COLUMN code SET NOT NULL,
    ALTER COLUMN job_id SET NOT NULL,
    ADD CONSTRAINT employees_code_check CHECK (code ~ '^NV[0-9]{3,}$'),
    ADD CONSTRAINT employees_code_key UNIQUE (code);
CREATE INDEX employees_job_idx ON employees (job_id);

INSERT INTO doc_counters (prefix, last) VALUES ('NV', (SELECT count(*) FROM employees));

-- Mã NV máy tự đặt khi thêm (đề xuất 21: NV001, NV002…, quá 999 thì thêm chữ số): số kế tiếp của bộ đếm trong
-- cùng giao dịch.
-- +goose StatementBegin
CREATE FUNCTION employees_code() RETURNS trigger AS $$
BEGIN
    IF NEW.code IS NULL THEN
        UPDATE doc_counters SET last = last + 1 WHERE prefix = 'NV' RETURNING 'NV' || lpad(last::text, greatest(3, length(last::text)), '0') INTO NEW.code;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER employees_code BEFORE INSERT ON employees FOR EACH ROW EXECUTE FUNCTION employees_code();

CREATE TABLE employee_private (
    employee_id  BIGINT PRIMARY KEY REFERENCES employees (id) ON DELETE CASCADE,
    id_no        TEXT NOT NULL DEFAULT '' CHECK (char_length(id_no) <= 20),
    id_issued_on DATE,
    id_issued_by TEXT NOT NULL DEFAULT '' CHECK (char_length(id_issued_by) <= 120),
    address_home TEXT NOT NULL DEFAULT '' CHECK (char_length(address_home) <= 200),
    tax_no       TEXT NOT NULL DEFAULT '' CHECK (char_length(tax_no) <= 20),
    insurance_no TEXT NOT NULL DEFAULT '' CHECK (char_length(insurance_no) <= 20),
    bank_name    TEXT NOT NULL DEFAULT '' CHECK (char_length(bank_name) <= 80),
    bank_account TEXT NOT NULL DEFAULT '' CHECK (char_length(bank_account) <= 30),
    bank_holder  TEXT NOT NULL DEFAULT '' CHECK (char_length(bank_holder) <= 80),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT REFERENCES users (id)
);

-- Tài khoản: chủ → Giám đốc, nhân viên (kể cả he_thong) → Thu ngân.
ALTER TABLE users
    ADD COLUMN role_id              BIGINT REFERENCES roles (id),
    ADD COLUMN employee_id          BIGINT UNIQUE REFERENCES employees (id),
    ADD COLUMN note                 TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN last_login_at        TIMESTAMPTZ;
UPDATE users SET role_id = (SELECT id FROM roles WHERE name = CASE role WHEN 'owner' THEN 'Giám đốc' ELSE 'Thu ngân' END);
ALTER TABLE users ALTER COLUMN role_id SET NOT NULL, DROP COLUMN role;
CREATE INDEX users_role_idx ON users (role_id);

CREATE TABLE user_perms (
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    perm    TEXT NOT NULL CHECK (btrim(perm) <> ''),
    allow   BOOLEAN NOT NULL,
    PRIMARY KEY (user_id, perm)
);

ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import',
    'cancel', 'approve', 'lock', 'unlock', 'reset_password', 'stop_work', 'view'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment',
    'supplier', 'purchase', 'payout', 'stock_count', 'user', 'role', 'employee', 'job'));

-- +goose Down
-- Chỉ chạy được khi nhật ký chưa có dòng nào dùng giá trị mới (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft', 'customer',
    'delivery', 'trip', 'vehicle', 'courier', 'booking', 'part', 'run', 'booking_payment',
    'supplier', 'purchase', 'payout', 'stock_count'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import',
    'cancel', 'approve'));

DROP TABLE user_perms;
ALTER TABLE users ADD COLUMN role TEXT;
UPDATE users u SET role = CASE WHEN r.is_director THEN 'owner' ELSE 'staff' END FROM roles r WHERE r.id = u.role_id;
ALTER TABLE users ALTER COLUMN role SET NOT NULL, ADD CONSTRAINT users_role_check CHECK (role IN ('owner', 'staff'));
ALTER TABLE users DROP COLUMN role_id, DROP COLUMN employee_id, DROP COLUMN note, DROP COLUMN must_change_password,
    DROP COLUMN last_login_at;

DROP TABLE employee_private;
DROP TRIGGER employees_code ON employees;
DROP FUNCTION employees_code();
DELETE FROM doc_counters WHERE prefix = 'NV';
ALTER TABLE employees DROP CONSTRAINT employees_contract_check, DROP COLUMN code, DROP COLUMN job_id,
    DROP COLUMN gender, DROP COLUMN birth_date, DROP COLUMN zalo, DROP COLUMN address_now, DROP COLUMN contact_name,
    DROP COLUMN contact_relation, DROP COLUMN contact_phone, DROP COLUMN joined_on, DROP COLUMN contract_kind,
    DROP COLUMN contract_from, DROP COLUMN contract_to, DROP COLUMN license_class, DROP COLUMN license_no,
    DROP COLUMN license_until, DROP COLUMN note, DROP COLUMN left_on, DROP COLUMN created_at, DROP COLUMN updated_at;
ALTER TABLE employees RENAME TO couriers;

DROP TABLE jobs;
DROP TABLE role_perms;
DROP TRIGGER roles_keep_director ON roles;
DROP FUNCTION roles_keep_director();
DROP TABLE roles;
