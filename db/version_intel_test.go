package db

import "testing"

func TestVersionIntelligenceFlow(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("PostgreSQL indisponível: %v", err)
	}
	defer d.Close()

	task, err := d.CreateTask("Teste de versões", "Verificar serviço de teste", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	if err := d.SetStatus(task.ID, "running"); err != nil {
		t.Fatal(err)
	}
	var assetID int64
	err = d.QueryRow(`INSERT INTO assets(type,task_ids,service_type,service_name,port,ip)
VALUES('service',$1,'other','ssh',22,'192.0.2.79') RETURNING id`, []int64{task.ID}).Scan(&assetID)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM assets WHERE id=$1`, assetID)

	targets, err := d.VersionTargets(task.ID, 5)
	if err != nil || len(targets) != 1 || targets[0].ID != assetID {
		t.Fatalf("alvo pendente: %+v, erro: %v", targets, err)
	}
	pending, err := d.PendingVersionReconTasks(10)
	foundTask := false
	for _, item := range pending {
		foundTask = foundTask || item.ID == task.ID
	}
	if err != nil || !foundTask {
		t.Fatalf("tarefa para reconhecimento: %+v, erro: %v", pending, err)
	}
	observation := VersionObservation{
		TaskID: task.ID, AssetID: assetID, Product: "OpenSSH", UpstreamVersion: "10.3",
		Method: "banner SSH", Evidence: "SSH-2.0-OpenSSH_10.3",
		Confidence: map[string]string{"product": "observed", "upstream_version": "inferred", "package_revision": "unknown"},
	}
	obsID, created, err := d.SaveVersionObservation(observation)
	if err != nil || !created {
		t.Fatalf("primeira observação: id=%d criada=%v erro=%v", obsID, created, err)
	}
	obsIDAgain, created, err := d.SaveVersionObservation(observation)
	if err != nil || created || obsIDAgain != obsID {
		t.Fatalf("observação duplicada: id=%d criada=%v erro=%v", obsIDAgain, created, err)
	}
	targets, err = d.VersionTargets(task.ID, 5)
	if err != nil || len(targets) != 0 {
		t.Fatalf("alvo já verificado deve aguardar 24 horas: %+v, erro: %v", targets, err)
	}
	candidate := CVECandidate{
		ObservationID: obsID, CVEID: "CVE-2026-123158", Applicability: "uncertain",
		ConditionsToCheck: []string{"Confirmar distribuição e revisão do pacote"},
		Sources:           []CVESource{{Kind: "distribution", URL: "https://security.alpinelinux.org/vuln/CVE-2026-123158"}},
		Rationale:         "O banner não informa a revisão do pacote.",
	}
	candidateID, created, err := d.SaveCVECandidate(candidate)
	if err != nil || !created {
		t.Fatalf("primeira candidata: id=%d criada=%v erro=%v", candidateID, created, err)
	}
	_, created, err = d.SaveCVECandidate(candidate)
	if err != nil || created {
		t.Fatalf("candidata duplicada: criada=%v erro=%v", created, err)
	}
	store := d.Exploration(task.ExplorationID)
	hintID, err := store.AddNode(KindHint, map[string]any{"candidate_id": candidateID}, 0, "active", "inteligencia_cves", []int64{assetID})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetCVECandidateHint(candidateID, hintID); err != nil {
		t.Fatal(err)
	}
	intentID, err := store.AddIntent(map[string]any{"summary": "Verificar condição", "candidate_id": candidateID}, 5, []int64{assetID}, "planner")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkCVECandidateIntent(candidateID, intentID); err != nil {
		t.Fatal(err)
	}
	intel, err := d.VersionIntelligenceForAsset(task.ID, assetID)
	if err != nil || len(intel.Observations) != 1 || len(intel.Candidates) != 1 {
		t.Fatalf("inteligência do ativo: %+v, erro: %v", intel, err)
	}
	if intel.Candidates[0].HintNodeID == nil || *intel.Candidates[0].HintNodeID != hintID ||
		intel.Candidates[0].VerificationIntentID == nil || *intel.Candidates[0].VerificationIntentID != intentID {
		t.Fatalf("pista ou intenção não vinculada: %+v", intel.Candidates[0])
	}
	if err := d.SetPaused(task.ID, true); err != nil {
		t.Fatal(err)
	}
	pending, err = d.PendingVersionReconTasks(10)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range pending {
		if item.ID == task.ID {
			t.Fatal("tarefa pausada entrou na fila de reconhecimento")
		}
	}
	if _, _, err := d.SaveVersionObservation(observation); err == nil {
		t.Fatal("tarefa pausada aceitou nova observação")
	}
	if _, _, err := d.SaveCVECandidate(candidate); err == nil {
		t.Fatal("tarefa pausada aceitou nova candidata")
	}
}
