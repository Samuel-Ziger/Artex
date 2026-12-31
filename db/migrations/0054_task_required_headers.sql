-- Program-mandated HTTP identification headers, immutable for a task run.
CREATE TABLE IF NOT EXISTS task_required_headers (
    task_id BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (task_id, name)
);
