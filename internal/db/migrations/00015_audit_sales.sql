-- Nhật ký cho bán hàng (specs/002-ban-hang-tai-quay/data-model.md "Nhật ký"): thêm giá trị, không bỏ
-- giá trị cũ.

-- +goose Up
ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import',
    'cancel'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch',
    'product_unit_price', 'setting', 'sale_order', 'receipt', 'sale_return', 'sale_draft'));

-- +goose Down
-- Chỉ chạy được khi nhật ký chưa có dòng nào dùng giá trị mới (máy phát triển).
ALTER TABLE audit_log DROP CONSTRAINT audit_log_entity_type_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_entity_type_check CHECK (entity_type IN (
    'product', 'product_unit', 'product_family', 'category', 'brand', 'unit', 'attribute', 'import_batch'));
ALTER TABLE audit_log DROP CONSTRAINT audit_log_action_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_action_check CHECK (action IN (
    'create', 'update', 'discontinue', 'reactivate', 'delete', 'restore', 'change_code', 'import'));
