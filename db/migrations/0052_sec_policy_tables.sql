-- Tabelas do motor de risco / policy (security/policy + db/security_policy.go).
-- A Phase 6 do NeuroArtex referenciava estas tabelas, mas nenhuma migração as
-- criava: RecordPolicyDecision, ListPolicyDecisions, PolicyDecisionSummary,
-- ActiveIndicators(WithTags) e ActiveRulesForRuntime quebravam em runtime.
-- Colunas e tipos derivados exatamente das queries em db/security_policy.go
-- (confidence=float64 -> double precision; signals/tags -> jsonb;
-- version/current_version -> integer para o JOIN casar).

CREATE TABLE IF NOT EXISTS sec_policy_decisions (
    id             BIGSERIAL PRIMARY KEY,
    tenant_id      TEXT             NOT NULL DEFAULT 'default',
    task_id        TEXT             NOT NULL DEFAULT '',
    agent_name     TEXT             NOT NULL DEFAULT '',
    tool_name      TEXT             NOT NULL DEFAULT '',
    risk_level     TEXT             NOT NULL DEFAULT 'info',
    confidence     DOUBLE PRECISION NOT NULL DEFAULT 0,
    decision       TEXT             NOT NULL DEFAULT '',
    reason         TEXT             NOT NULL DEFAULT '',
    signals        JSONB            NOT NULL DEFAULT '[]'::jsonb,
    input_digest   TEXT             NOT NULL DEFAULT '',
    policy_version TEXT             NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ      NOT NULL DEFAULT now()
);
-- WHERE tenant_id=$1 ... ORDER BY id DESC (ListPolicyDecisions / Summary)
CREATE INDEX IF NOT EXISTS idx_sec_policy_decisions_tenant ON sec_policy_decisions (tenant_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_sec_policy_decisions_task ON sec_policy_decisions (tenant_id, task_id);

CREATE TABLE IF NOT EXISTS sec_threat_indicators (
    id          BIGSERIAL PRIMARY KEY,
    tenant_id   TEXT        NOT NULL DEFAULT 'default',
    type        TEXT        NOT NULL,
    value       TEXT        NOT NULL,
    status      TEXT        NOT NULL DEFAULT 'active',
    tags        JSONB       NOT NULL DEFAULT '[]'::jsonb,
    valid_until TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- WHERE tenant_id=$1 AND type=$2 AND status='active' (ActiveIndicatorsWithTags)
CREATE INDEX IF NOT EXISTS idx_sec_threat_indicators_lookup ON sec_threat_indicators (tenant_id, type, status);

CREATE TABLE IF NOT EXISTS sec_detection_rules (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       TEXT        NOT NULL DEFAULT 'default',
    name            TEXT        NOT NULL DEFAULT '',
    severity        TEXT        NOT NULL DEFAULT '',
    format          TEXT        NOT NULL DEFAULT '',
    status          TEXT        NOT NULL DEFAULT 'active',
    current_version INTEGER     NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- WHERE r.tenant_id=$1 AND r.status='active' AND r.format=$2 ORDER BY r.id
CREATE INDEX IF NOT EXISTS idx_sec_detection_rules_runtime ON sec_detection_rules (tenant_id, status, format);

CREATE TABLE IF NOT EXISTS sec_rule_versions (
    id         BIGSERIAL PRIMARY KEY,
    rule_id    BIGINT      NOT NULL REFERENCES sec_detection_rules(id) ON DELETE CASCADE,
    version    INTEGER     NOT NULL,
    content    TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (rule_id, version)
);
-- JOIN sec_rule_versions v ON v.rule_id = r.id AND v.version = r.current_version
CREATE INDEX IF NOT EXISTS idx_sec_rule_versions_join ON sec_rule_versions (rule_id, version);
