CREATE TABLE IF NOT EXISTS comments (
        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        post_id BIGINT NOT NULL REFERENCES posts(id),
        user_id uuid NOT NULL REFERENCES users(id),
        parent_id BIGINT REFERENCES comments(id),
        content text NOT NULL,
        status varchar(20) NOT NULL DEFAULT 'pending',
        like_count BIGINT NOT NULL DEFAULT 0,
        mention_ids bigint[] NOT NULL,
        created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_comments_post_id ON comments (post_id);
CREATE INDEX IF NOT EXISTS idx_comments_user_id ON comments (user_id);
CREATE INDEX IF NOT EXISTS idx_comments_parent_id ON comments (parent_id);
-- backs the default list order (ListCommentLatest)
CREATE INDEX IF NOT EXISTS idx_comments_latest ON comments (created_at DESC, id DESC);

