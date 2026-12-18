-- Chặn thêm sau review đặc tả 002 Phase 2: nháp đã thanh toán, đã xóa không sửa được; không thu tiền,
-- không trả hàng trên đơn đã hủy; view còn nợ trả bigint. Thu vượt số nợ, trả vượt số đã bán kiểm ở
-- code sau khi khóa đơn (research R7).

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION sale_drafts_open_only() RETURNS trigger AS $$
BEGIN
    IF OLD.status <> 'open' THEN
        RAISE EXCEPTION 'nháp đã thanh toán hoặc đã xóa, không sửa được'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'nháp không xóa cứng được, chỉ đánh dấu đã xóa'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER sale_drafts_open_only BEFORE UPDATE OR DELETE ON sale_drafts
    FOR EACH ROW EXECUTE FUNCTION sale_drafts_open_only();

-- +goose StatementBegin
CREATE FUNCTION sale_draft_children_open_only() RETURNS trigger AS $$
DECLARE
    d BIGINT;
BEGIN
    IF TG_OP = 'DELETE' THEN d := OLD.draft_id; ELSE d := NEW.draft_id; END IF;
    IF TG_OP = 'UPDATE' AND OLD.draft_id <> NEW.draft_id THEN
        RAISE EXCEPTION 'không chuyển dòng sang nháp khác được' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM sale_drafts WHERE id = d AND status = 'open') THEN
        RAISE EXCEPTION 'nháp đã thanh toán hoặc đã xóa, không sửa được'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER sale_draft_lines_open_only BEFORE INSERT OR UPDATE OR DELETE ON sale_draft_lines
    FOR EACH ROW EXECUTE FUNCTION sale_draft_children_open_only();
CREATE TRIGGER sale_draft_charges_open_only BEFORE INSERT OR UPDATE OR DELETE ON sale_draft_charges
    FOR EACH ROW EXECUTE FUNCTION sale_draft_children_open_only();

-- +goose StatementBegin
CREATE FUNCTION sales_order_not_cancelled() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM sale_orders WHERE id = NEW.order_id AND status = 'cancelled') THEN
        RAISE EXCEPTION 'đơn đã hủy, không thu tiền, không trả hàng được'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER receipts_order_not_cancelled BEFORE INSERT ON receipts
    FOR EACH ROW EXECUTE FUNCTION sales_order_not_cancelled();
CREATE TRIGGER sale_returns_order_not_cancelled BEFORE INSERT ON sale_returns
    FOR EACH ROW EXECUTE FUNCTION sales_order_not_cancelled();

DROP VIEW sale_order_balances;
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

-- +goose Down
DROP VIEW sale_order_balances;
CREATE VIEW sale_order_balances AS
SELECT o.id AS order_id,
       o.amount_due,
       o.paid_cash + o.paid_transfer + o.paid_return_credit AS paid_at_sale,
       COALESCE(r.total, 0) AS receipts_total,
       COALESCE(sr.total, 0) AS returns_to_debt,
       CASE WHEN o.status = 'cancelled' THEN 0
            ELSE o.amount_due - o.paid_cash - o.paid_transfer - o.paid_return_credit
                 - COALESCE(r.total, 0) - COALESCE(sr.total, 0)
       END AS debt
FROM sale_orders o
LEFT JOIN (SELECT order_id, sum(amount) AS total FROM receipts GROUP BY order_id) r ON r.order_id = o.id
LEFT JOIN (SELECT order_id, sum(applied_to_debt) AS total FROM sale_returns GROUP BY order_id) sr ON sr.order_id = o.id;
DROP TRIGGER sale_returns_order_not_cancelled ON sale_returns;
DROP TRIGGER receipts_order_not_cancelled ON receipts;
DROP FUNCTION sales_order_not_cancelled();
DROP TRIGGER sale_draft_charges_open_only ON sale_draft_charges;
DROP TRIGGER sale_draft_lines_open_only ON sale_draft_lines;
DROP FUNCTION sale_draft_children_open_only();
DROP TRIGGER sale_drafts_open_only ON sale_drafts;
DROP FUNCTION sale_drafts_open_only();
