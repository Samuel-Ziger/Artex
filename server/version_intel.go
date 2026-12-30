package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
	actool "github.com/Autumn-27/norma/tool"
)

func versionIntelToolError(err error) (actool.Result, error) {
	return actool.Errorf(err.Error()), nil
}

func (s *Server) versionIntelTools() []actool.CoreTool {
	return []actool.CoreTool{
		roTool("list_version_targets", "Lista serviços e aplicações desta tarefa que ainda precisam de identificação de versão. Tarefas pausadas não retornam alvos.",
			objSchema(map[string]any{"task_id": strParam("ID da tarefa"), "limit": map[string]any{"type": "integer", "description": "Máximo de 1 a 100, padrão 30"}}, "task_id"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					TaskID string `json:"task_id"`
					Limit  int    `json:"limit"`
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return versionIntelToolError(err)
				}
				taskID, err := strconv.ParseInt(req.TaskID, 10, 64)
				if err != nil {
					return versionIntelToolError(err)
				}
				targets, err := s.m.PG().VersionTargets(taskID, req.Limit)
				if err != nil {
					return versionIntelToolError(err)
				}
				return jsonResult(map[string]any{"targets": targets})
			}),
		wrTool("mark_version_unidentified", "Registra uma busca de versão sem identificação sustentada; evita repetir a mesma busca por 24 horas.",
			objSchema(map[string]any{"task_id": strParam("ID da tarefa"), "asset_id": map[string]any{"type": "integer"}, "note": strParam("Método e resultado observado")}, "task_id", "asset_id", "note"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					TaskID  string `json:"task_id"`
					AssetID int64  `json:"asset_id"`
					Note    string `json:"note"`
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return versionIntelToolError(err)
				}
				taskID, err := strconv.ParseInt(req.TaskID, 10, 64)
				if err != nil {
					return versionIntelToolError(err)
				}
				if err := s.m.PG().MarkVersionUnidentified(taskID, req.AssetID, req.Note); err != nil {
					return versionIntelToolError(err)
				}
				return jsonResult(map[string]any{"asset_id": req.AssetID, "outcome": "unidentified"})
			}),
		wrTool("record_version_observation", "Registra versão observada com evidência e confiança por campo. Produto, método e evidência são obrigatórios; valores ausentes ficam vazios.",
			objSchema(map[string]any{
				"task_id": strParam("ID da tarefa"), "asset_id": map[string]any{"type": "integer"},
				"product": strParam("Produto identificado"), "upstream_version": strParam("Versão upstream, se observada"),
				"distribution": strParam("Distribuição, se observada"), "distribution_version": strParam("Versão da distribuição, se observada"),
				"package_name": strParam("Nome do pacote, se observado"), "package_revision": strParam("Versão e revisão completa do pacote, se observada"),
				"method": strParam("Método de identificação"), "evidence": strParam("Trecho literal da evidência"),
				"confidence":  map[string]any{"type": "object", "description": "Mapa produto/versão/distribuição/pacote → observed, inferred ou unknown"},
				"observed_at": strParam("Data e hora RFC3339; omita para usar a hora atual"),
			}, "task_id", "asset_id", "product", "method", "evidence"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					TaskID string `json:"task_id"`
					db.VersionObservation
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return versionIntelToolError(err)
				}
				taskID, err := strconv.ParseInt(req.TaskID, 10, 64)
				if err != nil {
					return versionIntelToolError(err)
				}
				req.VersionObservation.TaskID = taskID
				id, created, err := s.m.PG().SaveVersionObservation(req.VersionObservation)
				if err != nil {
					return versionIntelToolError(err)
				}
				if created {
					agentRow, agentErr := s.m.PG().GetAgentByKey("inteligencia_cves")
					if task, ok := s.m.Task(req.TaskID); ok && !task.Paused && !task.Queued && agentErr == nil && agentRow != nil && agentRow.Enabled {
						s.StartTriggeredRun("inteligencia_cves", fmt.Sprintf("CVEs · observação #%d", id),
							fmt.Sprintf("Analise a observação de versão #%d da tarefa #%d e do ativo #%d. Consulte boletins oficiais antes das demais bases. Registre apenas CVEs candidatas fundamentadas.", id, taskID, req.AssetID),
							taskID, true, task.Description, task.Goal)
					}
				}
				return jsonResult(map[string]any{"observation_id": id, "created": created})
			}),
		roTool("get_version_observation", "Lê a evidência integral de uma observação de versão pelo ID.",
			objSchema(map[string]any{"observation_id": map[string]any{"type": "integer"}}, "observation_id"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					ObservationID int64 `json:"observation_id"`
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return versionIntelToolError(err)
				}
				obs, err := s.m.PG().VersionObservationByID(req.ObservationID)
				if err != nil {
					return versionIntelToolError(err)
				}
				return jsonResult(obs)
			}),
		wrTool("record_cve_candidate", "Registra CVE candidata vinculada à observação. Fontes consultadas e justificativa são obrigatórias. Não cria finding nem executa PoC.",
			objSchema(map[string]any{
				"observation_id": map[string]any{"type": "integer"}, "cve_id": strParam("Identificador CVE"),
				"applicability":     map[string]any{"type": "string", "enum": []string{"possible", "uncertain", "not_applicable"}},
				"affected_versions": strParam("Versões afetadas segundo a fonte"), "fixed_versions": strParam("Versões corrigidas, incluindo revisão da distribuição"),
				"conditions":          strParam("Condições exigidas para a vulnerabilidade"),
				"conditions_to_check": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Condições concretas ainda não verificadas no ativo"},
				"sources":             map[string]any{"type": "array", "items": objSchema(map[string]any{"kind": strParam("vendor,distribution,cve,nvd,osv ou kev"), "url": strParam("URL consultada")}, "kind", "url")},
				"public_poc_url":      strParam("URL de PoC pública, apenas referência; nunca executar automaticamente"),
				"kev":                 map[string]any{"type": "boolean", "description": "Presente no CISA KEV; só afeta prioridade"},
				"rationale":           strParam("Por que pode ou não se aplicar ao ativo"),
			}, "observation_id", "cve_id", "applicability", "sources", "rationale"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var c db.CVECandidate
				if err := json.Unmarshal(in, &c); err != nil {
					return versionIntelToolError(err)
				}
				id, created, err := s.m.PG().SaveCVECandidate(c)
				if err != nil {
					return versionIntelToolError(err)
				}
				if c.Applicability != "not_applicable" && len(c.ConditionsToCheck) > 0 {
					hintID, err := s.m.PG().CVECandidateHint(id)
					if err != nil {
						return versionIntelToolError(err)
					}
					if hintID == 0 {
						obs, err := s.m.PG().VersionObservationByID(c.ObservationID)
						if err != nil {
							return versionIntelToolError(err)
						}
						if task, ok := s.m.Task(strconv.FormatInt(obs.TaskID, 10)); ok {
							text := fmt.Sprintf("CVE candidata %s para o ativo #%d (observação de versão #%d). Ainda não é vulnerabilidade confirmada. Verificar: %s. Se houver direção nova, crie uma intenção com candidate_id=%d e asset_ids=[%d]. Fontes: %s", strings.ToUpper(c.CVEID), obs.AssetID, obs.ID, strings.Join(c.ConditionsToCheck, "; "), id, obs.AssetID, c.Sources[0].URL)
							hintID, err = task.Store.AddNode(db.KindHint, map[string]any{"text": text, "candidate_id": id, "observation_id": obs.ID}, 0, "active", "inteligencia_cves", []int64{obs.AssetID})
							if err != nil {
								return versionIntelToolError(err)
							}
							if err := s.m.PG().SetCVECandidateHint(id, hintID); err != nil {
								return versionIntelToolError(err)
							}
							task.Notify()
						}
					}
				} else {
					// Uma reavaliação pode descartar uma pista criada anteriormente.
					if hintID, err := s.m.PG().CVECandidateHint(id); err == nil && hintID > 0 {
						if obs, err := s.m.PG().VersionObservationByID(c.ObservationID); err == nil {
							if task, ok := s.m.Task(strconv.FormatInt(obs.TaskID, 10)); ok {
								if err := task.Store.SetNodeState(hintID, "consumed"); err == nil {
									_ = s.m.PG().ClearCVECandidateHint(id, hintID)
								}
							}
						}
					}
				}
				return jsonResult(map[string]any{"candidate_id": id, "created": created})
			}),
		roTool("list_asset_version_intelligence", "Lista observações de versão e CVEs candidatas vinculadas a um ativo de uma tarefa.",
			objSchema(map[string]any{"task_id": strParam("ID da tarefa"), "asset_id": map[string]any{"type": "integer"}}, "task_id", "asset_id"),
			func(_ context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					TaskID  string `json:"task_id"`
					AssetID int64  `json:"asset_id"`
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return versionIntelToolError(err)
				}
				taskID, err := strconv.ParseInt(req.TaskID, 10, 64)
				if err != nil {
					return versionIntelToolError(err)
				}
				data, err := s.m.PG().VersionIntelligenceForAsset(taskID, req.AssetID)
				if err != nil {
					return versionIntelToolError(err)
				}
				return jsonResult(data)
			}),
	}
}

func (s *Server) seedVersionIntelTools() {
	bindings := map[string][]string{
		"list_version_targets":            {"recon_versoes"},
		"mark_version_unidentified":       {"recon_versoes"},
		"record_version_observation":      {"recon_versoes"},
		"get_version_observation":         {"inteligencia_cves", "worker", "planner"},
		"record_cve_candidate":            {"inteligencia_cves"},
		"list_asset_version_intelligence": {"recon_versoes", "inteligencia_cves", "planner", "worker", "mainagent"},
	}
	for _, tool := range s.versionIntelTools() {
		schema, _ := json.Marshal(tool.InputSchema())
		agents, _ := json.Marshal(bindings[tool.Name()])
		if err := s.m.PG().SeedTool(tool.Name(), tool.Description(), schema, agents); err != nil {
			log.Printf("[version-intel] falha ao registrar ferramenta %s: %v", tool.Name(), err)
		}
	}
	if v, _, _ := s.m.PG().GetSetting("version_intel_asset_tools_v1"); v != "done" {
		for _, key := range []string{"recon_versoes", "inteligencia_cves"} {
			if err := s.m.PG().AddAgentToToolBinding(key, []string{"list_assets"}); err != nil {
				log.Printf("[version-intel] falha ao vincular list_assets a %s: %v", key, err)
				return
			}
		}
		_ = s.m.PG().SetSetting("version_intel_asset_tools_v1", "done")
	}
	if v, _, _ := s.m.PG().GetSetting("version_intel_intent_schema_v1"); v != "done" {
		for _, seed := range agent.BuiltinToolSeeds() {
			if seed.Key != "add_intent" {
				continue
			}
			schema, _ := json.Marshal(seed.Schema)
			if err := s.m.PG().RefreshToolDefaults(seed.Key, seed.Desc, schema); err != nil {
				log.Printf("[version-intel] falha ao atualizar add_intent: %v", err)
				return
			}
			_ = s.m.PG().SetSetting("version_intel_intent_schema_v1", "done")
			break
		}
	}
	s.seedVersionIntelPlannerPrompt()
}

func (s *Server) seedVersionIntelPlannerPrompt() {
	const flag = "version_intel_planner_prompt_v1"
	if v, _, _ := s.m.PG().GetSetting(flag); v == "done" {
		return
	}
	a, err := s.m.PG().GetAgentByKey("planner")
	if err != nil || a == nil {
		return
	}
	want := agent.BuiltinPromptSeeds()["planner"]
	cur, err := s.m.PG().CurrentPrompt(a.ID)
	if err != nil {
		return
	}
	if cur != want {
		if _, err := s.m.PG().ResetPromptToDefault(a.ID, want); err != nil {
			log.Printf("[version-intel] falha ao atualizar prompt do planner: %v", err)
			return
		}
	}
	_ = s.m.PG().SetSetting(flag, "done")
}

func (s *Server) taskAssetVersionIntelligence(w http.ResponseWriter, r *http.Request) {
	taskID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "ID de tarefa inválido")
		return
	}
	assetID, err := strconv.ParseInt(r.PathValue("assetID"), 10, 64)
	if err != nil {
		writeErr(w, 400, "ID de ativo inválido")
		return
	}
	if _, ok := s.m.Task(r.PathValue("id")); !ok {
		writeErr(w, 404, "Tarefa não encontrada")
		return
	}
	data, err := s.m.PG().VersionIntelligenceForAsset(taskID, assetID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, data)
}
