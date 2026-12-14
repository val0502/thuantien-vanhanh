-- Ảnh hàng do hệ thống giữ (FR-038, quyết định giao diện 14/12/2026; data-model.md images, product_images).
-- Bỏ products.image_urls: 0.1.0 chưa phát hành, dữ liệu máy phát triển nhập lại từ file là có ảnh.

-- +goose Up
CREATE TABLE images (
    key        TEXT PRIMARY KEY CHECK (key ~ '^[0-9a-f]{64}$'),
    width      INT NOT NULL CHECK (width > 0),
    height     INT NOT NULL CHECK (height > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_images (
    product_id BIGINT NOT NULL REFERENCES products (id),
    position   INT NOT NULL CHECK (position >= 1),
    image_key  TEXT NOT NULL REFERENCES images (key),
    source_url TEXT CHECK (source_url <> ''),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id),
    PRIMARY KEY (product_id, position),
    UNIQUE (product_id, image_key)
);
CREATE INDEX product_images_source_idx ON product_images (source_url) WHERE source_url IS NOT NULL;

ALTER TABLE products DROP COLUMN image_urls;

-- Kết quả chép ảnh ở bước xem trước (link → khóa ảnh hoặc lỗi), để bước xác nhận không tải lại.
ALTER TABLE import_batches ADD COLUMN image_map JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE import_batches DROP COLUMN image_map;
ALTER TABLE products ADD COLUMN image_urls TEXT[] NOT NULL DEFAULT '{}';
DROP TABLE product_images;
DROP TABLE images;
