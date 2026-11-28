CREATE TABLE IF NOT EXISTS replies (
 id BIGSERIAL PRIMARY KEY,
 rule_id BIGINT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
 owner_id BIGINT NOT NULL REFERENCES users(id),
 body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 240 AND btrim(body) <> ''),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS replies_rule ON replies(rule_id,id DESC);
ALTER TABLE replies ADD COLUMN IF NOT EXISTS different_perspective BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS reply_signals (
 reply_id BIGINT NOT NULL REFERENCES replies(id) ON DELETE CASCADE,
 visitor_id TEXT NOT NULL,
 kind TEXT NOT NULL CHECK (kind IN ('upvote','outdated')),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY (reply_id,visitor_id)
);
