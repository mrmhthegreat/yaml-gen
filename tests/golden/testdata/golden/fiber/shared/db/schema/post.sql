CREATE TABLE IF NOT EXISTS posts (
        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
        title TEXT NOT NULL,
        slug TEXT NOT NULL UNIQUE,
        excerpt text,
        content text NOT NULL,
        featured_image TEXT,
        author_id uuid NOT NULL REFERENCES users(id),
        category_id BIGINT REFERENCES categories(id),
        status varchar(20) NOT NULL DEFAULT 'draft',
        featured BOOLEAN NOT NULL DEFAULT false,
        published_at TIMESTAMPTZ,
        view_count BIGINT NOT NULL DEFAULT 0,
        like_count BIGINT NOT NULL DEFAULT 0,
        comment_count BIGINT NOT NULL DEFAULT 0,
        visibility TEXT NOT NULL,
        priority TEXT,
        scores bigint[] NOT NULL,
        flags boolean[] NOT NULL,
        ratings double precision[] NOT NULL,
        config jsonb NOT NULL,
        location jsonb,
        attachments jsonb NOT NULL,
        extra jsonb NOT NULL,
        meta jsonb NOT NULL,
        shipping jsonb,
        created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_posts_title ON posts (title);
CREATE INDEX IF NOT EXISTS idx_posts_author_id ON posts (author_id);
CREATE INDEX IF NOT EXISTS idx_posts_category_id ON posts (category_id);
CREATE INDEX IF NOT EXISTS idx_posts_featured ON posts (featured);
CREATE INDEX IF NOT EXISTS idx_posts_published_at ON posts (published_at);
-- backs the default list order (ListPostLatest)
CREATE INDEX IF NOT EXISTS idx_posts_latest ON posts (created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS post_tags (
    posts_id bigint NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    tag_id bigint NOT NULL,
    PRIMARY KEY (posts_id, tag_id)
);

