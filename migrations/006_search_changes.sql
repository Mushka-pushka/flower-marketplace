-- +goose Up
CREATE TABLE IF NOT EXISTS search_changes (
    id         BIGSERIAL PRIMARY KEY,
    product_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION search_changes_product() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        INSERT INTO search_changes (product_id) VALUES (OLD.id);
        RETURN OLD;
    END IF;
    INSERT INTO search_changes (product_id) VALUES (NEW.id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION search_changes_by_shop() RETURNS trigger AS $$
BEGIN
    INSERT INTO search_changes (product_id) SELECT id FROM products WHERE shop_id = NEW.id;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION search_changes_by_category() RETURNS trigger AS $$
BEGIN
    INSERT INTO search_changes (product_id) SELECT id FROM products WHERE category_id = NEW.id;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_search_products ON products;
CREATE TRIGGER trg_search_products
    AFTER INSERT OR DELETE OR UPDATE OF shop_id, category_id, name, description, price, stock, tags, is_active, rating
    ON products FOR EACH ROW EXECUTE FUNCTION search_changes_product();

DROP TRIGGER IF EXISTS trg_search_shops ON shops;
CREATE TRIGGER trg_search_shops
    AFTER UPDATE OF name, is_verified ON shops
    FOR EACH ROW EXECUTE FUNCTION search_changes_by_shop();

DROP TRIGGER IF EXISTS trg_search_categories ON categories;
CREATE TRIGGER trg_search_categories
    AFTER UPDATE OF name, slug ON categories
    FOR EACH ROW EXECUTE FUNCTION search_changes_by_category();

INSERT INTO search_changes (product_id) SELECT id FROM products;

-- +goose Down
DROP TRIGGER IF EXISTS trg_search_categories ON categories;
DROP TRIGGER IF EXISTS trg_search_shops ON shops;
DROP TRIGGER IF EXISTS trg_search_products ON products;
DROP FUNCTION IF EXISTS search_changes_by_category();
DROP FUNCTION IF EXISTS search_changes_by_shop();
DROP FUNCTION IF EXISTS search_changes_product();
DROP TABLE IF EXISTS search_changes;