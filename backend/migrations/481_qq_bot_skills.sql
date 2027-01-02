-- Native read-only Agent Skills for QQ Bot.
-- Stores text-only markdown/json skill packages, precomputed lite digests, and
-- indexed reference chunks. Never stores or executes scripts.
CREATE TABLE IF NOT EXISTS qq_bot_skills (
    id                  TEXT PRIMARY KEY,
    app_id              TEXT NOT NULL,
    slug                TEXT NOT NULL,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    source_type         TEXT NOT NULL CHECK (source_type IN ('github', 'zip', 'manual')),
    source_url          TEXT NOT NULL DEFAULT '',
    source_repo         TEXT NOT NULL DEFAULT '',
    source_ref          TEXT NOT NULL DEFAULT '',
    source_subdir       TEXT NOT NULL DEFAULT '',
    source_commit       TEXT NOT NULL DEFAULT '',
    enabled             BOOLEAN NOT NULL DEFAULT FALSE,
    load_mode           TEXT NOT NULL DEFAULT 'on_demand' CHECK (load_mode IN ('always_lite', 'on_demand')),
    suppress_on_site_qa BOOLEAN NOT NULL DEFAULT TRUE,
    priority            INTEGER NOT NULL DEFAULT 100,
    group_scope         TEXT NOT NULL DEFAULT 'all' CHECK (group_scope IN ('all', 'allowlist', 'denylist')),
    group_ids           JSONB NOT NULL DEFAULT '[]',
    trigger_keywords    JSONB NOT NULL DEFAULT '[]',
    max_tokens          INTEGER NOT NULL DEFAULT 1200,
    skill_md            TEXT NOT NULL,
    lite_digest         TEXT NOT NULL DEFAULT '',
    lite_digest_custom  BOOLEAN NOT NULL DEFAULT FALSE,
    token_estimate      INTEGER NOT NULL DEFAULT 0,
    lite_token_estimate INTEGER NOT NULL DEFAULT 0,
    total_bytes         INTEGER NOT NULL DEFAULT 0,
    ignored_files       JSONB NOT NULL DEFAULT '[]',
    security_warnings   JSONB NOT NULL DEFAULT '[]',
    content_sha256      TEXT NOT NULL,
    last_synced_at      TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (app_id, slug)
);

CREATE INDEX IF NOT EXISTS qq_bot_skills_app_enabled_idx
    ON qq_bot_skills (app_id, enabled, priority, created_at);

CREATE TABLE IF NOT EXISTS qq_bot_skill_files (
    id             BIGSERIAL PRIMARY KEY,
    skill_id       TEXT NOT NULL REFERENCES qq_bot_skills(id) ON DELETE CASCADE,
    rel_path       TEXT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN ('reference', 'data', 'doc')),
    media_type     TEXT NOT NULL,
    priority_rank  SMALLINT NOT NULL DEFAULT 1,
    content        TEXT NOT NULL,
    chunks         JSONB NOT NULL DEFAULT '[]',
    byte_size      INTEGER NOT NULL DEFAULT 0,
    token_estimate INTEGER NOT NULL DEFAULT 0,
    sha256         TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (skill_id, rel_path)
);

CREATE INDEX IF NOT EXISTS qq_bot_skill_files_skill_idx
    ON qq_bot_skill_files (skill_id, priority_rank, id);
