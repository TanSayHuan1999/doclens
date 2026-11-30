CREATE TABLE IF NOT EXISTS ask_log (
    id            BIGSERIAL PRIMARY KEY,
    collection_id BIGINT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    question      TEXT NOT NULL,
    retrieved     JSONB NOT NULL DEFAULT '[]',
    answer        TEXT NOT NULL DEFAULT '',
    cited         JSONB NOT NULL DEFAULT '[]',
    grounded      BOOLEAN NOT NULL DEFAULT false,
    latency_ms    INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
