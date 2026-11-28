CREATE TABLE rules (
 id BIGSERIAL PRIMARY KEY,
 summary TEXT NOT NULL CHECK (length(summary) BETWEEN 5 AND 160),
 context TEXT NOT NULL CHECK (length(context) BETWEEN 10 AND 2000),
 category TEXT NOT NULL CHECK (category IN ('Academics','Campus','Career','Life')),
 location TEXT NOT NULL DEFAULT '',
 course TEXT NOT NULL DEFAULT '',
 author_role TEXT NOT NULL CHECK (author_role IN ('New Student','Upperclassman','Alumni','Staff')),
 cohort TEXT NOT NULL DEFAULT '',
 is_sample BOOLEAN NOT NULL DEFAULT false,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE signals (
 rule_id BIGINT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
 visitor_id TEXT NOT NULL,
 slot TEXT NOT NULL CHECK (slot IN ('helpful','freshness')),
 kind TEXT NOT NULL CHECK (kind IN ('helpful','true','outdated')),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY (rule_id, visitor_id, slot),
 CHECK ((slot='helpful' AND kind='helpful') OR (slot='freshness' AND kind IN ('true','outdated')))
);
CREATE INDEX signals_rule ON signals(rule_id);
CREATE TABLE prompts (id SERIAL PRIMARY KEY, text TEXT NOT NULL);
INSERT INTO prompts(text) VALUES
 ('What would you tell yourself before your first group project?'),
 ('What small habit made your first week easier?'),
 ('What question were you afraid to ask on day one?');
