CREATE TABLE IF NOT EXISTS conversations (id TEXT NOT NULL PRIMARY KEY,
user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
receiver_id UUID REFERENCES users(id) ON DELETE SET NULL,
status varchar(20) NOT NULL DEFAULT 'open',
conv_type varchar(20) NOT NULL DEFAULT 'chat',
is_read_only boolean NOT NULL DEFAULT false,
last_message text NOT NULL DEFAULT '',
priority varchar(10) NOT NULL DEFAULT 'normal',
created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_conversations_user_id ON conversations (user_id);
CREATE INDEX IF NOT EXISTS idx_conversations_receiver_id ON conversations (receiver_id);
CREATE INDEX IF NOT EXISTS idx_conversations_status ON conversations (status);

CREATE TABLE IF NOT EXISTS messages (id TEXT NOT NULL PRIMARY KEY,
conversation_id TEXT NOT NULL DEFAULT '' REFERENCES conversations(id) ON DELETE CASCADE,
sender_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
sender_type varchar(20) NOT NULL DEFAULT 'user',
content text NOT NULL DEFAULT '',
is_read boolean NOT NULL DEFAULT false,
created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        deleted_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_messages_conversation_id ON messages (conversation_id);
CREATE INDEX IF NOT EXISTS idx_messages_sender_id ON messages (sender_id);
