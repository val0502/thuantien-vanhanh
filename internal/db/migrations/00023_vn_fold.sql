-- +goose Up
-- Bỏ dấu tiếng Việt trong câu truy vấn (trang Đơn hàng, tiêu chí 9.6–9.7): cùng kết quả với textnorm.Fold
-- cho chữ tiếng Việt: bỏ dấu, đ → d, chữ thường, gộp khoảng trắng. Không dùng lower() (theo locale máy chủ).
CREATE FUNCTION vn_fold(s TEXT) RETURNS TEXT
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT btrim(regexp_replace(translate(s,
        'AàÀáÁãÃảẢạẠăĂằẰắẮẵẴẳẲặẶâÂầẦấẤẫẪẩẨậẬEèÈéÉẽẼẻẺẹẸêÊềỀếẾễỄểỂệỆIìÌíÍĩĨỉỈịỊOòÒóÓõÕỏỎọỌôÔồỒốỐỗỖổỔộỘơƠờỜớỚỡỠởỞợỢUùÙúÚũŨủỦụỤưƯừỪứỨữỮửỬựỰYỳỲýÝỹỸỷỶỵỴđĐABCDEFGHIJKLMNOPQRSTUVWXYZ',
        'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaeeeeeeeeeeeeeeeeeeeeeeeiiiiiiiiiiiooooooooooooooooooooooooooooooooooouuuuuuuuuuuuuuuuuuuuuuuyyyyyyyyyyyddabcdefghijklmnopqrstuvwxyz'), '\s+', ' ', 'g'))
$$;

-- +goose Down
DROP FUNCTION vn_fold(TEXT);
