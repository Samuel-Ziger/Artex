package db

import (
	"encoding/json"
	"testing"
)

func TestTaskSpecialistDispatchAndGraph(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("PostgreSQL indisponível: %v", err)
	}
	defer d.Close()
	task, err := d.CreateTask("Fluxo de teste", "Verificar convite próprio", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	var assetID int64
	err = d.QueryRow(`INSERT INTO assets(type,task_ids,service_type,service_name,port,ip) VALUES('service',$1,'other','web',443,'192.0.2.80') RETURNING id`, []int64{task.ID}).Scan(&assetID)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM assets WHERE id=$1`, assetID)
	store := d.Exploration(task.ExplorationID)
	intentID, err := store.AddIntent(map[string]any{"summary": "Verificar uso único do convite"}, 1, []int64{assetID}, "planner")
	if err != nil {
		t.Fatal(err)
	}
	first, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "fluxo de convite"})
	if err != nil || !created {
		t.Fatalf("despacho: %+v %v %v", first, created, err)
	}
	_, created, err = d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "fluxo de convite"})
	if err != nil || created {
		t.Fatalf("despacho duplicado: %v %v", created, err)
	}
	conv, err := d.CreateConversation("logica_negocio", "teste", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(first.ID, conv.ID); err != nil {
		t.Fatal(err)
	}
	result := TaskSpecialistResult{DispatchID: first.ID, Category: "A06:2025", Hypothesis: "Convite deve ser consumido uma vez", Control: "B aceitou", Variation: "C reutilizou", Expected: "C fora", Observed: "C fora", Status: "inferido", NextTest: "Verificar estado persistido", Details: json.RawMessage(`{"flow_id":"convite","regra_esperada":"uso unico"}`)}
	stored, err := d.RecordTaskSpecialistResult("logica_negocio", result)
	if err != nil || !stored.Created || stored.NodeID <= 0 || stored.HintID <= 0 {
		t.Fatalf("resultado: %+v %v", stored, err)
	}
	node, err := store.GetNode(stored.NodeID)
	if err != nil || node == nil || node.Kind != KindFact {
		t.Fatalf("fato: %+v %v", node, err)
	}
	second, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "nova captura do convite"})
	if err != nil || !created {
		t.Fatalf("segundo despacho: %v %v", created, err)
	}
	conv2, err := d.CreateConversation("logica_negocio", "segundo teste", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(second.ID, conv2.ID); err != nil {
		t.Fatal(err)
	}
	result.DispatchID = second.ID
	duplicate, err := d.RecordTaskSpecialistResult("logica_negocio", result)
	if err != nil || duplicate.Created || duplicate.NodeID != stored.NodeID {
		t.Fatalf("deduplicação: %+v %v", duplicate, err)
	}
	_, _, err = d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "owasp_a01", AssetIDs: []int64{assetID + 999999}, Signal: "fora do escopo"})
	if err == nil {
		t.Fatal("ativo fora da tarefa aceito")
	}
	failure, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "falha técnica no despacho"})
	if err != nil || !created {
		t.Fatalf("despacho para falha: %v", err)
	}
	conv3, err := d.CreateConversation("logica_negocio", "falha", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(failure.ID, conv3.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.FailTaskSpecialistDispatch(failure.ID, "technical", "timeout"); err != nil {
		t.Fatal(err)
	}
	retried, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "falha técnica no despacho"})
	if err != nil || !created || retried.ID != failure.ID {
		t.Fatalf("tentativa técnica: %+v %v %v", retried, created, err)
	}
}
