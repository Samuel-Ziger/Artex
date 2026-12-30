package agent

import (
	"encoding/json"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestCompactFactKeepsSpecialistConclusionStatus(t *testing.T) {
	node := &db.Node{
		ID:      42,
		Kind:    db.KindFact,
		State:   "confirmed",
		Payload: json.RawMessage(`{"summary":"Verificação da hipótese","status":"inconclusivo","specialist":"sqli"}`),
	}
	got := compactFact(node)
	if got["state"] != "confirmed" || got["status"] != "inconclusivo" || got["specialist"] != "sqli" {
		t.Fatalf("o resumo perdeu a distinção entre registro confirmado e hipótese inconclusiva: %#v", got)
	}

	ordinary := compactFact(&db.Node{ID: 43, Kind: db.KindFact, State: "confirmed", Payload: json.RawMessage(`{"summary":"Acesso observado"}`)})
	if _, ok := ordinary["status"]; ok {
		t.Fatalf("status de especialista inventado para fato comum: %#v", ordinary)
	}
	if _, ok := ordinary["specialist"]; ok {
		t.Fatalf("especialista inventado para fato comum: %#v", ordinary)
	}
}
