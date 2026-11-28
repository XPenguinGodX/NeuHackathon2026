CREATE TABLE IF NOT EXISTS concerns (
 id BIGSERIAL PRIMARY KEY,
 owner_id BIGINT NOT NULL REFERENCES users(id),
 body TEXT NOT NULL CHECK (char_length(body) BETWEEN 5 AND 240),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS concern_replies (
 id BIGSERIAL PRIMARY KEY,
 concern_id BIGINT NOT NULL REFERENCES concerns(id) ON DELETE CASCADE,
 owner_id BIGINT NOT NULL REFERENCES users(id),
 body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 240),
 linked_rule_id BIGINT REFERENCES rules(id) ON DELETE SET NULL,
 had_link BOOLEAN NOT NULL DEFAULT false,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS concern_replies_parent ON concern_replies(concern_id,id DESC);
CREATE TABLE IF NOT EXISTS concern_signals (
 concern_id BIGINT NOT NULL REFERENCES concerns(id) ON DELETE CASCADE,
 visitor_id TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(concern_id,visitor_id)
);
