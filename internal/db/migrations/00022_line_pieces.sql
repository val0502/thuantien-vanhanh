-- Quy cách của dòng (specs/002-ban-hang-tai-quay data-model.md line_pieces, FR-083; 21/12/2026): danh sách
-- đoạn theo kiểu của đơn vị, lưu từng đoạn để phiếu cắt GĐ2 (SX-01) dùng lại. Đoạn của dòng nháp đi theo
-- dòng nháp (xóa kéo theo); đoạn của dòng hóa đơn (kể cả hàng mới của phiếu đổi trả) không sửa, không xóa.

-- +goose Up
CREATE TABLE line_pieces (
    id            BIGSERIAL PRIMARY KEY,
    draft_line_id BIGINT REFERENCES sale_draft_lines (id) ON DELETE CASCADE,
    sale_line_id  BIGINT REFERENCES sale_lines (id),
    position      INT NOT NULL CHECK (position > 0),
    kind          TEXT NOT NULL CHECK (kind IN ('len', 'area', 'vol', 'text')),
    length_m      NUMERIC CHECK (length_m > 0 AND scale(length_m) <= 3),
    width_m       NUMERIC CHECK (width_m > 0 AND scale(width_m) <= 3),
    height_m      NUMERIC CHECK (height_m > 0 AND scale(height_m) <= 3),
    count         NUMERIC NOT NULL CHECK (count > 0 AND scale(count) <= 3),
    label         TEXT,
    CHECK ((draft_line_id IS NULL) <> (sale_line_id IS NULL)),
    CHECK (CASE kind
        WHEN 'len'  THEN length_m IS NOT NULL AND width_m IS NULL AND height_m IS NULL AND label IS NULL
        WHEN 'area' THEN length_m IS NOT NULL AND width_m IS NOT NULL AND height_m IS NULL AND label IS NULL
        WHEN 'vol'  THEN length_m IS NOT NULL AND width_m IS NOT NULL AND height_m IS NOT NULL AND label IS NULL
        ELSE length_m IS NULL AND width_m IS NULL AND height_m IS NULL AND btrim(coalesce(label, '')) <> ''
    END)
);
CREATE UNIQUE INDEX line_pieces_draft_pos ON line_pieces (draft_line_id, position) WHERE draft_line_id IS NOT NULL;
CREATE UNIQUE INDEX line_pieces_sale_pos ON line_pieces (sale_line_id, position) WHERE sale_line_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION line_pieces_sale_immutable() RETURNS trigger AS $$
BEGIN
    IF OLD.sale_line_id IS NOT NULL THEN
        RAISE EXCEPTION 'quy cách của dòng hóa đơn không sửa, không xóa được'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    IF NEW.sale_line_id IS NOT NULL THEN
        RAISE EXCEPTION 'quy cách của dòng nháp không chuyển sang dòng hóa đơn được (thanh toán chép đoạn mới)'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER line_pieces_immutable BEFORE UPDATE OR DELETE ON line_pieces
    FOR EACH ROW EXECUTE FUNCTION line_pieces_sale_immutable();

-- +goose Down
DROP TABLE line_pieces;
DROP FUNCTION line_pieces_sale_immutable();
