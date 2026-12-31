-- Keep the exact program scope and textual rules alongside the derived,
-- enforced task_scope and task_intercept_rules entries.
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS scope_targets JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS excluded_targets JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS scope_restrictions TEXT NOT NULL DEFAULT '';
