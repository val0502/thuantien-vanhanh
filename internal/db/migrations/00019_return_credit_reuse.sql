-- Hủy đơn đổi hàng thì phiếu trả dùng lại được (FR-044, anh Dũng chốt 19/12/2026): một phiếu trả chỉ trừ
-- vào một đơn chưa hủy, thay cho một đơn bất kỳ.

-- +goose Up
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_return_credit_id_key;
CREATE UNIQUE INDEX sale_orders_return_credit_active_idx ON sale_orders (return_credit_id)
    WHERE status = 'completed';

-- +goose Down
-- Xuống lại chỉ được khi không phiếu trả nào trừ vào hai đơn.
DROP INDEX sale_orders_return_credit_active_idx;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_return_credit_id_key UNIQUE (return_credit_id);
