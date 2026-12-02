CREATE TABLE IF NOT EXISTS notifications (id BIGSERIAL NOT NULL PRIMARY KEY,
user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
title TEXT NOT NULL DEFAULT '',
message TEXT NOT NULL DEFAULT '',
type TEXT NOT NULL DEFAULT '',
is_read BOOLEAN NOT NULL DEFAULT false,
priority varchar(10) NOT NULL DEFAULT 'normal',
reference_id BIGINT,
reference_type varchar(50),
action_url varchar(500),
metadata jsonb NOT NULL,
created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_id ON notifications (user_id);
CREATE INDEX IF NOT EXISTS idx_notifications_reference_id ON notifications (reference_id);
