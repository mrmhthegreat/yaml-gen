CREATE TABLE IF NOT EXISTS tags (
        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        "name" TEXT NOT NULL UNIQUE,
        slug TEXT NOT NULL UNIQUE,
        created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- backs the default list order (ListTagLatest)
CREATE INDEX IF NOT EXISTS idx_tags_latest ON tags (created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS post_tags (
    tags_id bigint NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    post_id bigint NOT NULL,
    PRIMARY KEY (tags_id, post_id)
);

