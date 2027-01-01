package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CodexCLIDaybreakModel is a visible Daybreak Blue model in the signed-in
// Codex CLI's local catalog. Hidden internal models are never offered.
type CodexCLIDaybreakModel struct {
	ID        string
	Efforts   []string
	MaxEffort string
}

var codexEffortRank = map[string]int{
	"low": 1, "medium": 2, "high": 3, "xhigh": 4, "max": 5, "ultra": 6,
}

// CodexCLIDaybreakModels reads the catalog maintained by the installed Codex
// CLI, avoiding guesses based on models that may only exist in the API.
func CodexCLIDaybreakModels() ([]CodexCLIDaybreakModel, error) {
	home := strings.TrimSpace(os.Getenv("CODEX_HOME"))
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("localizar catálogo do Codex CLI: %w", err)
		}
		home = filepath.Join(userHome, ".codex")
	}
	path := filepath.Join(home, "models_cache.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler catálogo do Codex CLI em %s: %w; abra o Codex CLI com a conta Daybreak para atualizar os modelos", path, err)
	}
	var catalog struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
			Access     struct {
				Cyber                []string `json:"cyber"`
				DaybreakAvailability string   `json:"daybreak_availability"`
			} `json:"available_access_programs"`
			Reasoning []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, fmt.Errorf("catálogo de modelos do Codex CLI inválido: %w", err)
	}
	models := make([]CodexCLIDaybreakModel, 0, len(catalog.Models))
	seen := make(map[string]bool)
	for _, entry := range catalog.Models {
		if entry.Visibility != "list" || entry.Access.DaybreakAvailability != "available" ||
			!containsCodexValue(entry.Access.Cyber, "daybreak_blue") || entry.Slug == "" || seen[entry.Slug] {
			continue
		}
		model := CodexCLIDaybreakModel{ID: entry.Slug}
		for _, level := range entry.Reasoning {
			if codexEffortRank[level.Effort] == 0 || containsCodexValue(model.Efforts, level.Effort) {
				continue
			}
			model.Efforts = append(model.Efforts, level.Effort)
			if codexEffortRank[level.Effort] > codexEffortRank[model.MaxEffort] {
				model.MaxEffort = level.Effort
			}
		}
		if model.MaxEffort == "" {
			continue
		}
		seen[entry.Slug] = true
		models = append(models, model)
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("nenhum modelo Daybreak Blue selecionável consta no catálogo do Codex CLI; atualize a sessão do CLI")
	}
	return models, nil
}

// ResolveCodexCLIDaybreakEffort validates the selected model and effort. An
// omitted effort always uses that model's highest supported level.
func ResolveCodexCLIDaybreakEffort(modelID, effort string) (string, error) {
	models, err := CodexCLIDaybreakModels()
	if err != nil {
		return "", err
	}
	for _, model := range models {
		if model.ID != modelID {
			continue
		}
		if effort == "" {
			return model.MaxEffort, nil
		}
		if containsCodexValue(model.Efforts, effort) {
			return effort, nil
		}
		return "", fmt.Errorf("esforço %q não é suportado por %q no Codex CLI (máximo: %s)", effort, modelID, model.MaxEffort)
	}
	return "", fmt.Errorf("modelo %q não está disponível com Daybreak Blue no Codex CLI", modelID)
}

func containsCodexValue(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
