-- Burp-style capture proxy: human-driven browser traffic captured per task.
-- A session groups one browsing run; captures hold the full request/response
-- (bodies size-capped) plus an in_scope flag used to gate the AI analysis
-- pipeline. Tokens/cookies are kept raw on purpose (they are the raw material
-- the correlation pipeline extracts); they never leave this local database.
CREATE TABLE IF NOT EXISTS task_proxy_sessions (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    label       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'capturing',
    listen_addr TEXT NOT NULL DEFAULT '',
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS task_proxy_captures (
    id             BIGSERIAL PRIMARY KEY,
    session_id     BIGINT NOT NULL REFERENCES task_proxy_sessions(id) ON DELETE CASCADE,
    task_id        BIGINT NOT NULL,
    scheme         TEXT NOT NULL DEFAULT '',
    method         TEXT NOT NULL DEFAULT '',
    host           TEXT NOT NULL DEFAULT '',
    path           TEXT NOT NULL DEFAULT '',
    url            TEXT NOT NULL DEFAULT '',
    status         INTEGER NOT NULL DEFAULT 0,
    content_type   TEXT NOT NULL DEFAULT '',
    referer        TEXT NOT NULL DEFAULT '',
    req_headers    JSONB NOT NULL DEFAULT '{}'::jsonb,
    req_body       TEXT NOT NULL DEFAULT '',
    resp_headers   JSONB NOT NULL DEFAULT '{}'::jsonb,
    resp_body      TEXT NOT NULL DEFAULT '',
    in_scope       BOOLEAN NOT NULL DEFAULT FALSE,
    req_truncated  BOOLEAN NOT NULL DEFAULT FALSE,
    resp_truncated BOOLEAN NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_task_proxy_captures_session ON task_proxy_captures(session_id,id);
CREATE INDEX IF NOT EXISTS idx_task_proxy_captures_task ON task_proxy_captures(task_id,id);
