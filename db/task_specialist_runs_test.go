package db

import (
	"encoding/json"
	"fmt"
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

func TestSpecialistFindingRequiresIndependentValidation(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("PostgreSQL indisponível: %v", err)
	}
	defer d.Close()
	task, err := d.CreateTask("Validação de teste", "Reproduzir falha própria", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	var assetID int64
	if err := d.QueryRow(`INSERT INTO assets(type,task_ids,service_type,service_name,port,ip) VALUES('service',$1,'other','web',443,'192.0.2.81') RETURNING id`, []int64{task.ID}).Scan(&assetID); err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM assets WHERE id=$1`, assetID)
	store := d.Exploration(task.ExplorationID)
	intentID, err := store.AddIntent(map[string]any{"summary": "Fluxo de teste"}, 1, []int64{assetID}, "planner")
	if err != nil {
		t.Fatal(err)
	}
	source, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "logica_negocio", AssetIDs: []int64{assetID}, Signal: "fluxo observado"})
	if err != nil || !created {
		t.Fatalf("origem: %v", err)
	}
	conv, err := d.CreateConversation("logica_negocio", "origem", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(source.ID, conv.ID); err != nil {
		t.Fatal(err)
	}
	fact, err := d.RecordTaskSpecialistResult("logica_negocio", TaskSpecialistResult{DispatchID: source.ID, Category: "A06:2025", Hypothesis: "Convite reutilizado", Control: "convite normal", Variation: "reuso próprio", Expected: "sem acesso", Observed: "acesso", Impact: "acesso indevido", EvidenceRefs: []string{"traffic:101"}, Status: "confirmado", NextTest: "reproduzir com outra conta", Details: json.RawMessage(`{"flow_id":"convite"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.RequireIndependentSpecialistValidation(task.ID, intentID); err == nil {
		t.Fatal("aceitou relatório sem validação")
	}
	child, err := store.AddIntent(map[string]any{"summary": "Reprodução do convite"}, 1, []int64{assetID}, "planner")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Link(fact.NodeID, RelDerivedFrom, child); err != nil {
		t.Fatal(err)
	}
	if err := d.RequireIndependentSpecialistValidation(task.ID, child); err == nil {
		t.Fatal("aceitou intenção derivada sem validação")
	}
	crossIntentValidator, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: child, AgentKey: "validador_independente", AssetIDs: []int64{assetID}, EvidenceNodeIDs: []int64{fact.NodeID}, Signal: "validação cruzada"})
	if err != nil || !created {
		t.Fatalf("validador cruzado: %v", err)
	}
	crossConv, err := d.CreateConversation("validador_independente", "validação cruzada", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(crossIntentValidator.ID, crossConv.ID); err != nil {
		t.Fatal(err)
	}
	crossDetails := json.RawMessage(fmt.Sprintf(`{"source_dispatch_id":%d}`, source.ID))
	if _, err := d.RecordTaskSpecialistResult("validador_independente", TaskSpecialistResult{DispatchID: crossIntentValidator.ID, Category: "validacao_independente", Hypothesis: "outra intenção", Control: "controle", Variation: "variação", Expected: "sem acesso", Observed: "acesso", Status: "confirmado", EvidenceRefs: []string{"traffic:102"}, Details: crossDetails}); err == nil {
		t.Fatal("aceitou origem de outra intenção na validação")
	}
	validator, created, err := d.CreateTaskSpecialistDispatch(TaskSpecialistDispatch{TaskID: task.ID, IntentID: intentID, AgentKey: "validador_independente", AssetIDs: []int64{assetID}, EvidenceNodeIDs: []int64{fact.NodeID}, Signal: "validar fluxo"})
	if err != nil || !created {
		t.Fatalf("validador: %v", err)
	}
	conv2, err := d.CreateConversation("validador_independente", "validação", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartTaskSpecialistDispatch(validator.ID, conv2.ID); err != nil {
		t.Fatal(err)
	}
	details := json.RawMessage(fmt.Sprintf(`{"source_dispatch_id":%d,"estado_antes":"sem acesso","estado_depois":"acesso","acoes":["requisição"],"evidencias":["resposta"]}`, source.ID))
	_, err = d.RecordTaskSpecialistResult("validador_independente", TaskSpecialistResult{DispatchID: validator.ID, Category: "validacao_independente", Hypothesis: "Convite reutilizado", Control: "convite normal", Variation: "reuso com outra conta", Expected: "sem acesso", Observed: "acesso", Impact: "acesso indevido", EvidenceRefs: []string{"traffic:102"}, Status: "confirmado", Details: details})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.RequireIndependentSpecialistValidation(task.ID, intentID); err != nil {
		t.Fatal(err)
	}
	if err := d.RequireIndependentSpecialistValidation(task.ID, child); err != nil {
		t.Fatal(err)
	}
}
