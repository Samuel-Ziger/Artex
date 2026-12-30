package agent

import (
	"encoding/json"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestOperatorManagedGoalMarker(t *testing.T) {
	protected := &db.Node{Kind: db.KindGoal, Payload: json.RawMessage(`{"text":"Exploração contínua","operator_managed":true}`)}
	if !isOperatorManagedGoal(protected) {
		t.Fatal("meta controlada pelo operador não reconhecida")
	}
	ordinary := &db.Node{Kind: db.KindGoal, Payload: json.RawMessage(`{"text":"Relatório"}`)}
	if isOperatorManagedGoal(ordinary) {
		t.Fatal("meta comum marcada como controlada pelo operador")
	}
}
