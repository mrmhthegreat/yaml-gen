CREATE TABLE IF NOT EXISTS email_messages (id BIGSERIAL NOT NULL PRIMARY KEY,
message_id varchar(255) NOT NULL DEFAULT '',
"from" varchar(255) NOT NULL DEFAULT '',
"to" varchar(255) NOT NULL DEFAULT '',
subject varchar(255) NOT NULL DEFAULT '',
body text NOT NULL DEFAULT '',
direction varchar(20) NOT NULL DEFAULT '',
status varchar(20) NOT NULL DEFAULT 'unread',
is_html boolean NOT NULL DEFAULT true,
is_starred boolean NOT NULL DEFAULT false,
is_important boolean NOT NULL DEFAULT false,
user_id UUID REFERENCES users(id) ON DELETE SET NULL,
created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_email_messages_message_id ON email_messages (message_id);
CREATE INDEX IF NOT EXISTS idx_email_messages_from ON email_messages ("from");
CREATE INDEX IF NOT EXISTS idx_email_messages_to ON email_messages ("to");
CREATE INDEX IF NOT EXISTS idx_email_messages_direction ON email_messages (direction);
CREATE INDEX IF NOT EXISTS idx_email_messages_status ON email_messages (status);
CREATE INDEX IF NOT EXISTS idx_email_messages_is_starred ON email_messages (is_starred);
CREATE INDEX IF NOT EXISTS idx_email_messages_is_important ON email_messages (is_important);
CREATE INDEX IF NOT EXISTS idx_email_messages_user_id ON email_messages (user_id);
