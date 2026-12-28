package db

import (
	"fmt"
	"testing"
	"time"
)

func TestAgentLLMRoutesOrderAndValidation(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("PostgreSQL indisponível: %v", err)
	}
	defer d.Close()
	ids := make([]int64, 4)
	for i := range ids {
		name := fmt.Sprintf("rota-test-%d-%d", time.Now().UnixNano(), i)
		if err := d.QueryRow(`INSERT INTO llm_profiles(name,format,model) VALUES($1,'openai','teste') RETURNING id`, name).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
		defer d.Exec(`DELETE FROM llm_profiles WHERE id=$1`, ids[i])
	}
	if err := d.SetAgentLLMProfile("validador_independente", &ids[0]); err != nil {
		t.Fatal(err)
	}
	defer d.SetAgentLLMProfile("validador_independente", nil)
	if err := d.SetAgentLLMRoutes("validador_independente", &ids[0], AgentLLMRoutes{FallbackIDs: []int64{ids[1], ids[2]}, ParallelID: &ids[3]}); err != nil {
		t.Fatal(err)
	}
	defer d.SetAgentLLMRoutes("validador_independente", &ids[0], AgentLLMRoutes{})
	got, err := d.GetAgentLLMRoutes("validador_independente")
	if err != nil || len(got.FallbackIDs) != 2 || got.FallbackIDs[0] != ids[1] || got.FallbackIDs[1] != ids[2] || got.ParallelID == nil || *got.ParallelID != ids[3] {
		t.Fatalf("rotas: %+v %v", got, err)
	}
	if err := d.SetAgentLLMRoutes("validador_independente", &ids[0], AgentLLMRoutes{FallbackIDs: []int64{ids[0]}}); err == nil {
		t.Fatal("aceitou reserva igual à principal")
	}
}
