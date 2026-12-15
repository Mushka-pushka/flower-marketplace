DROP TABLE IF EXISTS faq_chunks;
CREATE TABLE faq_chunks (
    id TEXT PRIMARY KEY,
    title TEXT,
    audience TEXT,
    body TEXT,
    search_text TEXT,
    emb FLOAT[384]
);
CREATE INDEX faq_idx ON faq_chunks USING inverted
    (id, audience, search_text ru_search, emb hnsw (metric = 'cosine'));