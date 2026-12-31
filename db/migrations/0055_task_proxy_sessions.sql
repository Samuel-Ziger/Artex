-- Capture-proxy session lifecycle for the human-driven browser capture.
-- The captured request/response exchanges live in the traffic engine (SQLite
-- `exchanges`, scoped by task_id); this table only tracks the browsing-session
-- lifecycle and the listen address the user points their browser at. Correlate
-- a session's traffic by querying the engine for the task within the session
-- time window.
CREATE TABLE IF NOT EXISTS task_proxy_sessions (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    label       TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'capturing',
    listen_addr TEXT NOT NULL DEFAULT '',
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_task_proxy_sessions_task ON task_proxy_sessions(task_id,id);
