-- Dispatch decision log: an auditable record of when the system considered
-- engaging a task specialist and what it decided. Unlike task_specialist_dispatches,
-- which only holds dispatches that were actually created, this table also captures
-- the decisions that did NOT create a dispatch -- rejected, skipped, duplicate or
-- merely suggested -- together with the reason, so an operator can see on a task
-- why specialists are (or are not) being engaged. Best-effort: recording never
-- blocks the dispatch path.
CREATE TABLE IF NOT EXISTS dispatch_decisions (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    agent_key   TEXT NOT NULL DEFAULT '',
    intent_id   BIGINT NOT NULL DEFAULT 0,
    signal      TEXT NOT NULL DEFAULT '',
    outcome     TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL DEFAULT '',
    dispatch_id BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_dispatch_decisions_task ON dispatch_decisions(task_id, created_at DESC);
