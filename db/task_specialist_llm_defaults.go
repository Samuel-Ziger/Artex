package db

import "database/sql"

// Defaults for newly seeded specialists. Existing user bindings are untouched.
// IDs are resolved from format/model so exports can be installed in another DB.
func (d *DB) seedNewSpecialistLLMRoutes() error {
	models := map[string]struct{ format, model string }{
		"daybreak":  {"codex-cli", "gpt-6-sol"},
		"mythos":    {"claude-cli", "claude-mythos-5-2"},
		"opus":      {"claude-cli", "claude-opus-5"},
		"sonnet":    {"claude-cli", "claude-sonnet-5"},
		"deep_pro":  {"deepseek", "deepseek-v4-pro"},
		"deep_fast": {"deepseek", "deepseek-flash"},
	}
	ids := map[string]int64{}
	for label, m := range models {
		var id int64
		err := d.QueryRow(`SELECT id FROM llm_profiles WHERE format=$1 AND model=$2 ORDER BY id LIMIT 1`, m.format, m.model).Scan(&id)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			ids[label] = id
		}
	}
	preferred := map[string][]string{
		"upload_processamento":      {"deep_pro", "daybreak", "mythos"},
		"websocket_sse":             {"deep_pro", "daybreak", "mythos"},
		"webhooks_integracoes":      {"deep_pro", "daybreak", "mythos"},
		"cache_cdn":                 {"deep_pro", "daybreak", "mythos"},
		"concorrencia_idempotencia": {"daybreak", "deep_pro", "mythos"},
		"dns_takeover":              {"deep_fast", "deep_pro", "daybreak"},
		"firebase_baas":             {"deep_pro", "daybreak", "mythos"},
		"cloud_iam":                 {"daybreak", "mythos", "deep_pro"},
		"mobile_api":                {"deep_pro", "daybreak", "mythos"},
		"ad_privilegios":            {"daybreak", "mythos", "deep_pro"},
		"supabase":                  {"deep_pro", "daybreak", "mythos"},
		"oracle":                    {"deep_pro", "daybreak", "mythos"},
		"dotnet":                    {"deep_pro", "daybreak", "mythos"},
		"aws":                       {"daybreak", "mythos", "deep_pro"},
		"redes":                     {"daybreak", "deep_pro", "mythos"},
		"sqli":                      {"daybreak", "deep_pro", "mythos"},
		"path_traversal":            {"daybreak", "deep_pro", "mythos"},
		"rce":                       {"daybreak", "mythos", "deep_pro"},
		"negocio_publico":           {"deep_fast", "deep_pro", "daybreak"},
		"governanca":                {"deep_pro", "sonnet", "daybreak"},
		"revisor_gravidade":         {"daybreak", "mythos", "deep_pro"},
		"cvss":                      {"deep_fast", "deep_pro", "daybreak"},
	}
	for key, order := range preferred {
		var current sql.NullInt64
		if err := d.QueryRow(`SELECT llm_profile_id FROM agents WHERE key=$1`, key).Scan(&current); err != nil {
			return err
		}
		if current.Valid {
			continue
		}
		var routeCount int
		if err := d.QueryRow(`SELECT count(*) FROM agent_llm_routes WHERE agent_key=$1`, key).Scan(&routeCount); err != nil {
			return err
		}
		if routeCount != 0 {
			continue
		}
		chain := []int64{}
		for _, label := range order {
			if id := ids[label]; id > 0 {
				chain = append(chain, id)
			}
		}
		if len(chain) == 0 {
			continue
		}
		if err := d.SetAgentLLMRoutes(key, &chain[0], AgentLLMRoutes{FallbackIDs: chain[1:]}); err != nil {
			return err
		}
	}
	return nil
}
