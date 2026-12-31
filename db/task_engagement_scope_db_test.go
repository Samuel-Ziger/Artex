package db

import "testing"

func TestCreateTaskWithInitialEngagementScope(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	prepared, err := PrepareEngagementScope(
		[]string{"api.example.com", "192.0.2.10"},
		[]string{"admin.example.com"},
	)
	if err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTaskWithOptions("teste de escopo", "confirmar limites", TaskCreateOptions{
		InitialScopes:  prepared.Scopes,
		InterceptRules: prepared.Rules,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.DeleteTask(task.ID) }()

	scopes, err := d.Assets().ListTaskScope(task.ID)
	if err != nil || len(scopes) != 2 {
		t.Fatalf("scopes=%+v err=%v", scopes, err)
	}
	grants, err := d.TaskEgressGrants(task.ID)
	if err != nil || len(grants) != 2 {
		t.Fatalf("operator grants=%+v err=%v", grants, err)
	}
	rules, err := d.Assets().ListTaskInterceptRules(task.ID)
	if err != nil || len(rules) != 3 {
		t.Fatalf("rules=%+v err=%v", rules, err)
	}
	var assetCount int
	if err := d.QueryRow(`SELECT count(*) FROM assets WHERE $1=ANY(task_ids)`, task.ID).Scan(&assetCount); err != nil || assetCount < 2 {
		t.Fatalf("assetCount=%d err=%v", assetCount, err)
	}
}
