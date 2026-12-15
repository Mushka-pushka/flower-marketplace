CREATE TEXT SEARCH DICTIONARY ru_search AS
    split_text(case := 'lower')
    | normalize_tokens('ru_RU.UTF-8', accent := false)
    | stem_words('ru_RU.UTF-8')
    WITH (frequency, position, norm);
CREATE TEXT SEARCH DICTIONARY tag_csv AS split_text_csv(',') | normalize_tokens('ru_RU.UTF-8', case := 'lower');
CREATE TABLE products_search (
    id TEXT PRIMARY KEY, name TEXT, category_slug TEXT, tags_csv TEXT, search_text TEXT,
    price DOUBLE PRECISION, stock INTEGER, rating DOUBLE PRECISION, views_count INTEGER,
    created_at TIMESTAMP, city TEXT, emb FLOAT[384]
);
CREATE INDEX products_idx ON products_search USING inverted
    (id, category_slug, city, price, stock, rating, created_at, tags_csv tag_csv, search_text ru_search,
     emb hnsw (metric = 'cosine'));