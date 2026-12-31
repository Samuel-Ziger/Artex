-- Security risk engine: policy decisions, threat indicators and runtime
-- detection rules used by guard/risk.go and security/policy.
-- These tables are queried on every gated tool call and written by the
-- decision recorder, so they must exist in every deployment.

BEGIN;

CREATE TABLE IF NOT EXISTS sec_policy_decisions (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       TEXT NOT NULL DEFAULT 'default',
    task_id         TEXT NOT NULL DEFAULT '',
    agent_name      TEXT NOT NULL DEFAULT '',
    tool_name       TEXT NOT NULL,
    risk_level      TEXT NOT NULL,
    confidence      DOUBLE PRECISION NOT NULL DEFAULT 0,
    decision        TEXT NOT NULL,
    reason          TEXT NOT NULL DEFAULT '',
    signals         JSONB NOT NULL DEFAULT '[]'::jsonb,
    input_digest    TEXT NOT NULL DEFAULT '',
    policy_version  TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sec_policy_decisions_tenant_created
    ON sec_policy_decisions (tenant_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_sec_policy_decisions_tenant_task
    ON sec_policy_decisions (tenant_id, task_id);
CREATE INDEX IF NOT EXISTS idx_sec_policy_decisions_tenant_risk
    ON sec_policy_decisions (tenant_id, risk_level);

CREATE TABLE IF NOT EXISTS sec_threat_indicators (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       TEXT NOT NULL DEFAULT 'default',
    type            TEXT NOT NULL CHECK (type IN ('domain', 'ipv4', 'ipv6', 'url')),
    value           TEXT NOT NULL,
    tags            JSONB NOT NULL DEFAULT '[]'::jsonb,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'disabled')),
    valid_until     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, type, value)
);

CREATE INDEX IF NOT EXISTS idx_sec_threat_indicators_active
    ON sec_threat_indicators (tenant_id, type, status, valid_until);

CREATE TABLE IF NOT EXISTS sec_detection_rules (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       TEXT NOT NULL DEFAULT 'default',
    name            TEXT NOT NULL,
    severity        TEXT NOT NULL DEFAULT 'medium',
    format          TEXT NOT NULL DEFAULT 'sigma',
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'archived')),
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE INDEX IF NOT EXISTS idx_sec_detection_rules_runtime
    ON sec_detection_rules (tenant_id, status, format);

CREATE TABLE IF NOT EXISTS sec_rule_versions (
    id              BIGSERIAL PRIMARY KEY,
    rule_id         BIGINT NOT NULL REFERENCES sec_detection_rules(id) ON DELETE CASCADE,
    version         INTEGER NOT NULL,
    content         TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (rule_id, version)
);

COMMIT;
