-- Danh sách chung (FR-030): nhóm hàng, thương hiệu, đơn vị tính, tên thuộc tính.
-- data-model.md categories, brands, units, attributes.

-- +goose Up
CREATE TABLE categories (
    id         BIGSERIAL PRIMARY KEY,
    parent_id  BIGINT REFERENCES categories (id),
    name       TEXT NOT NULL CHECK (name <> '' AND name = btrim(name)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Tên duy nhất trong cùng một cha, không phân biệt hoa thường (cấp 1: parent_id NULL).
CREATE UNIQUE INDEX categories_parent_name_key ON categories (COALESCE(parent_id, 0), lower(name));

CREATE TABLE brands (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL CHECK (name <> '' AND name = btrim(name)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX brands_name_key ON brands (lower(name));

-- Đơn vị luôn viết thường (quyết định 13/12/2026).
CREATE TABLE units (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE CHECK (name <> '' AND name = btrim(name) AND name = lower(name)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE attributes (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL CHECK (name <> '' AND name = btrim(name)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX attributes_name_key ON attributes (lower(name));

-- +goose Down
DROP TABLE attributes;
DROP TABLE units;
DROP TABLE brands;
DROP TABLE categories;
