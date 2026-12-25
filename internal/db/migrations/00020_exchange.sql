-- Đổi hàng theo hướng phiếu đổi trả gắn đơn cũ (anh Dũng chọn 20/12/2026; specs/002-ban-hang-tai-quay
-- data-model.md sale_returns, sale_lines.return_id; FR-026, FR-040–FR-042). Đơn cũ giữ nguyên; phiếu ghi
-- hàng trả, hàng mới, chênh: dương thì khách trả thêm (làm tròn, thiếu thì nợ đơn gốc), âm thì hoàn (trừ
-- nợ trước). Bỏ cách "phiếu trả giữ tiền để trừ vào đơn mới". Chưa phát hành: không có dữ liệu thật.

-- +goose Up
DROP VIEW sale_order_balances;

ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_return_credit_fk;
DROP INDEX sale_orders_return_credit_active_idx;
ALTER TABLE sale_orders DROP COLUMN return_credit_id, DROP COLUMN paid_return_credit;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_paid_check CHECK (paid_cash + paid_transfer <= amount_due);

ALTER TABLE sale_returns DROP CONSTRAINT sale_returns_check1;
ALTER TABLE sale_returns DROP COLUMN credit_amount;
ALTER TABLE sale_returns
    ADD COLUMN new_goods_total     BIGINT NOT NULL DEFAULT 0 CHECK (new_goods_total >= 0),
    ADD COLUMN extra_due           BIGINT NOT NULL DEFAULT 0 CHECK (extra_due >= 0),
    ADD COLUMN extra_rounding_step INT NOT NULL DEFAULT 1 CHECK (extra_rounding_step > 0),
    ADD COLUMN extra_rounding_mode TEXT NOT NULL DEFAULT 'down' CHECK (extra_rounding_mode IN ('down', 'up', 'nearest')),
    ADD COLUMN extra_rounding_adj  BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN paid_cash           BIGINT NOT NULL DEFAULT 0 CHECK (paid_cash >= 0),
    ADD COLUMN paid_transfer       BIGINT NOT NULL DEFAULT 0 CHECK (paid_transfer >= 0),
    ADD COLUMN cash_given          BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN change_given        BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT sale_returns_extra_check CHECK (extra_due = CASE WHEN new_goods_total > refund_total
        THEN new_goods_total - refund_total + extra_rounding_adj ELSE 0 END),
    ADD CONSTRAINT sale_returns_extra_adj_check CHECK (new_goods_total > refund_total OR extra_rounding_adj = 0),
    ADD CONSTRAINT sale_returns_refund_check CHECK (applied_to_debt + refund_cash + refund_transfer
        = GREATEST(refund_total - new_goods_total, 0)),
    ADD CONSTRAINT sale_returns_paid_check CHECK (paid_cash + paid_transfer <= extra_due),
    ADD CONSTRAINT sale_returns_cash_check CHECK (cash_given >= paid_cash AND change_given = cash_given - paid_cash);

ALTER TABLE sale_lines ADD COLUMN return_id BIGINT REFERENCES sale_returns (id);
ALTER TABLE sale_lines DROP CONSTRAINT sale_lines_order_id_position_key;
CREATE UNIQUE INDEX sale_lines_order_position_idx ON sale_lines (order_id, position) WHERE return_id IS NULL;
CREATE UNIQUE INDEX sale_lines_return_position_idx ON sale_lines (return_id, position) WHERE return_id IS NOT NULL;

CREATE VIEW sale_order_balances AS
SELECT o.id AS order_id,
       o.amount_due,
       o.paid_cash + o.paid_transfer AS paid_at_sale,
       COALESCE(r.total, 0)::bigint AS receipts_total,
       COALESCE(sr.unpaid, 0)::bigint AS exchange_unpaid,
       COALESCE(sr.to_debt, 0)::bigint AS returns_to_debt,
       (CASE WHEN o.status = 'cancelled' THEN 0
             ELSE o.amount_due - o.paid_cash - o.paid_transfer - COALESCE(r.total, 0)
                  + COALESCE(sr.unpaid, 0) - COALESCE(sr.to_debt, 0)
        END)::bigint AS debt
FROM sale_orders o
LEFT JOIN (SELECT order_id, sum(amount) AS total FROM receipts GROUP BY order_id) r ON r.order_id = o.id
LEFT JOIN (SELECT order_id, sum(extra_due - paid_cash - paid_transfer) AS unpaid, sum(applied_to_debt) AS to_debt
           FROM sale_returns GROUP BY order_id) sr ON sr.order_id = o.id;

-- +goose Down
-- Xuống lại chỉ được khi chưa có phiếu đổi trả nào có hàng mới.
DROP VIEW sale_order_balances;
DROP INDEX sale_lines_return_position_idx;
DROP INDEX sale_lines_order_position_idx;
ALTER TABLE sale_lines ADD CONSTRAINT sale_lines_order_id_position_key UNIQUE (order_id, position);
ALTER TABLE sale_lines DROP COLUMN return_id;
ALTER TABLE sale_returns DROP CONSTRAINT sale_returns_cash_check, DROP CONSTRAINT sale_returns_paid_check,
    DROP CONSTRAINT sale_returns_refund_check, DROP CONSTRAINT sale_returns_extra_adj_check,
    DROP CONSTRAINT sale_returns_extra_check;
ALTER TABLE sale_returns DROP COLUMN change_given, DROP COLUMN cash_given, DROP COLUMN paid_transfer,
    DROP COLUMN paid_cash, DROP COLUMN extra_rounding_adj, DROP COLUMN extra_rounding_mode,
    DROP COLUMN extra_rounding_step, DROP COLUMN extra_due, DROP COLUMN new_goods_total;
ALTER TABLE sale_returns ADD COLUMN credit_amount BIGINT NOT NULL DEFAULT 0 CHECK (credit_amount >= 0);
ALTER TABLE sale_returns ADD CONSTRAINT sale_returns_check1
    CHECK (applied_to_debt + refund_cash + refund_transfer + credit_amount = refund_total);
ALTER TABLE sale_orders DROP CONSTRAINT sale_orders_paid_check;
ALTER TABLE sale_orders ADD COLUMN paid_return_credit BIGINT NOT NULL DEFAULT 0 CHECK (paid_return_credit >= 0),
    ADD COLUMN return_credit_id BIGINT;
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_return_credit_fk FOREIGN KEY (return_credit_id) REFERENCES sale_returns (id);
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_paid_credit_check CHECK (paid_cash + paid_transfer + paid_return_credit <= amount_due);
ALTER TABLE sale_orders ADD CONSTRAINT sale_orders_credit_pair_check CHECK ((paid_return_credit > 0) = (return_credit_id IS NOT NULL));
CREATE UNIQUE INDEX sale_orders_return_credit_active_idx ON sale_orders (return_credit_id) WHERE status = 'completed';
CREATE VIEW sale_order_balances AS
SELECT o.id AS order_id,
       o.amount_due,
       o.paid_cash + o.paid_transfer + o.paid_return_credit AS paid_at_sale,
       COALESCE(r.total, 0)::bigint AS receipts_total,
       COALESCE(sr.total, 0)::bigint AS returns_to_debt,
       (CASE WHEN o.status = 'cancelled' THEN 0
             ELSE o.amount_due - o.paid_cash - o.paid_transfer - o.paid_return_credit
                  - COALESCE(r.total, 0) - COALESCE(sr.total, 0)
        END)::bigint AS debt
FROM sale_orders o
LEFT JOIN (SELECT order_id, sum(amount) AS total FROM receipts GROUP BY order_id) r ON r.order_id = o.id
LEFT JOIN (SELECT order_id, sum(applied_to_debt) AS total FROM sale_returns GROUP BY order_id) sr ON sr.order_id = o.id;
