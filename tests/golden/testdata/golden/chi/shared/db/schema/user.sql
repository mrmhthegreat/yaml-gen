CREATE TABLE IF NOT EXISTS users (
        id uuid PRIMARY KEY,
        username TEXT NOT NULL UNIQUE,
        email TEXT NOT NULL UNIQUE,
        password TEXT NOT NULL,
        fullname TEXT NOT NULL,
        bio text,
        avatar TEXT NOT NULL DEFAULT 'https://api.dicebear.com/7.x/avataaars/svg',
        verified BOOLEAN NOT NULL DEFAULT false,
        is_active BOOLEAN NOT NULL DEFAULT true,
        post_count BIGINT NOT NULL DEFAULT 0,
        follower_count BIGINT NOT NULL DEFAULT 0,
        "role" TEXT NOT NULL,
        home jsonb,
        phone TEXT UNIQUE,
        auth_provider TEXT NOT NULL DEFAULT 'local',
        facebook_id TEXT,
        google_id TEXT,
        fcm_token TEXT,
        created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_users_facebook_id ON users (facebook_id);
CREATE INDEX IF NOT EXISTS idx_users_google_id ON users (google_id);
CREATE INDEX IF NOT EXISTS idx_users_fcm_token ON users (fcm_token);
-- backs the default list order (ListUserLatest)
CREATE INDEX IF NOT EXISTS idx_users_latest ON users (created_at DESC, id DESC);

