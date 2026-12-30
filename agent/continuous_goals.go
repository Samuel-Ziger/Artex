package agent

import (
	"encoding/json"

	"github.com/BaaRai/NeuroArtex/db"
)

func isOperatorManagedGoal(goal *db.Node) bool {
	if goal == nil || goal.Kind != db.KindGoal {
		return false
	}
	var payload struct {
		OperatorManaged bool `json:"operator_managed"`
	}
	return json.Unmarshal(goal.Payload, &payload) == nil && payload.OperatorManaged
}

func hasOperatorManagedGoal(store *db.ExplorationStore) bool {
	if store == nil {
		return false
	}
	goals, err := store.ListByKind(db.KindGoal, 1000)
	if err != nil {
		return false
	}
	for _, goal := range goals {
		if goal.State == "open" && isOperatorManagedGoal(goal) {
			return true
		}
	}
	return false
}
