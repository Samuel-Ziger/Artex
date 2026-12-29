package db

import (
	"bytes"
	"testing"
)

func TestTaskTestAccountsOptionalAndAtomic(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	plain, err := d.CreateTaskWithOptions("contas opcionais", "verificar", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, plain.ID)
		_, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, plain.ExplorationID)
	})
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM task_test_accounts WHERE task_id=$1`, plain.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("conta criada sem pedido: %d %v", count, err)
	}
	secret := []byte{1, 2, 3, 4, 5}
	accountTask, err := d.CreateTaskWithOptions("contas A/B", "verificar", TaskCreateOptions{TestAccounts: []TaskTestAccountInput{
		{Slot: "A", Mode: "existing", Username: "a@example.test", PasswordCipher: secret, RoleName: "membro"},
		{Slot: "B", Mode: "create", Username: "b@example.test", PasswordCipher: []byte{6, 7, 8}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, accountTask.ID)
		_, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, accountTask.ExplorationID)
	})
	stored, err := d.TaskTestAccount(accountTask.ID, "A")
	if err != nil || !bytes.Equal(stored.PasswordCipher, secret) {
		t.Fatalf("conta não persistida: %v", err)
	}
	meta, err := d.TaskTestAccountMetadata(accountTask.ID)
	if err != nil || len(meta) != 2 || meta[0]["slot"] != "A" {
		t.Fatalf("metadados: %v %v", meta, err)
	}
	if _, ok := meta[0]["password_cipher"]; ok {
		t.Fatal("metadados expuseram segredo")
	}
	if _, err := d.CreateTaskWithOptions("contas duplicadas", "verificar", TaskCreateOptions{TestAccounts: []TaskTestAccountInput{
		{Slot: "A", Mode: "existing", Username: "a", PasswordCipher: secret},
		{Slot: "A", Mode: "existing", Username: "b", PasswordCipher: secret},
	}}); err == nil {
		t.Fatal("aceitou duas contas A")
	}
}
