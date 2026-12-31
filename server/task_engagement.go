package server

import (
	"fmt"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

// prepareTaskEngagement validates the UI's structured scope before task
// creation. The derived allow/block rules and operator grants are written in
// the same transaction as the task, before any worker can be launched.
func prepareTaskEngagement(description string, targets, excluded []string, restrictions string, custom []db.TaskInterceptRuleInput, gate *bool) (db.EngagementScope, []db.TaskInterceptRuleInput, string, string, error) {
	restrictions = strings.TrimSpace(restrictions)
	if len(restrictions) > 16000 || strings.ContainsRune(restrictions, 0) {
		return db.EngagementScope{}, nil, "", "", fmt.Errorf("restrições de escopo inválidas ou acima de 16000 bytes")
	}
	if len(targets) == 0 && len(excluded) == 0 && restrictions == "" {
		return db.EngagementScope{}, custom, description, "", nil
	}
	if len(targets) == 0 {
		return db.EngagementScope{}, nil, "", "", fmt.Errorf("informe pelo menos um alvo autorizado quando definir o escopo")
	}
	if gate != nil && !*gate {
		return db.EngagementScope{}, nil, "", "", fmt.Errorf("o controle de alvos deve estar ativo para um escopo estruturado")
	}
	for _, rule := range custom {
		if rule.Action == "allow" {
			return db.EngagementScope{}, nil, "", "", fmt.Errorf("regras adicionais de permissão podem ampliar o escopo declarado; use apenas regras de bloqueio")
		}
	}
	prepared, err := db.PrepareEngagementScope(targets, excluded)
	if err != nil {
		return db.EngagementScope{}, nil, "", "", err
	}
	if len(prepared.In) == 0 {
		return db.EngagementScope{}, nil, "", "", fmt.Errorf("informe pelo menos um alvo autorizado válido")
	}
	rules := append(append([]db.TaskInterceptRuleInput(nil), prepared.Rules...), custom...)
	var block strings.Builder
	block.WriteString("\n\nEscopo autorizado informado na criação da tarefa (limite obrigatório):\n")
	for _, target := range prepared.In {
		block.WriteString("- " + target + "\n")
	}
	if len(prepared.Out) > 0 {
		block.WriteString("Alvos excluídos; não acessar:\n")
		for _, target := range prepared.Out {
			block.WriteString("- " + target + "\n")
		}
	}
	if restrictions != "" {
		block.WriteString("Regras adicionais do programa:\n" + restrictions + "\n")
	}
	return prepared, rules, description + block.String(), restrictions, nil
}
