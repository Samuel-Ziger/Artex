package db

import (
	"database/sql"
	"fmt"
	"strings"
)

// TaskTestAccountInput is already encrypted by the HTTP server. It is never
// serialized into a task, graph node, activity, or prompt.
type TaskTestAccountInput struct {
	Slot, Mode, Username, RoleName, Organization string
	PasswordCipher                               []byte
}

type TaskTestAccount struct {
	TaskTestAccountInput
	RegistrationStatus string
}

func insertTaskTestAccounts(tx *sql.Tx, taskID int64, accounts []TaskTestAccountInput) error {
	if len(accounts) > 2 {
		return fmt.Errorf("no máximo duas contas de teste")
	}
	seen := map[string]bool{}
	for _, account := range accounts {
		if (account.Slot != "A" && account.Slot != "B") || seen[account.Slot] {
			return fmt.Errorf("identificador de conta de teste inválido")
		}
		if (account.Mode != "existing" && account.Mode != "create") || strings.TrimSpace(account.Username) == "" || len(account.PasswordCipher) == 0 {
			return fmt.Errorf("dados incompletos da conta de teste %s", account.Slot)
		}
		seen[account.Slot] = true
		if _, err := tx.Exec(`INSERT INTO task_test_accounts(task_id,slot,mode,username,password_cipher,role_name,organization)
VALUES($1,$2,$3,$4,$5,$6,$7)`, taskID, account.Slot, account.Mode, account.Username, account.PasswordCipher, account.RoleName, account.Organization); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) TaskTestAccount(taskID int64, slot string) (TaskTestAccount, error) {
	var account TaskTestAccount
	err := d.QueryRow(`SELECT slot,mode,username,password_cipher,role_name,organization,registration_status
FROM task_test_accounts WHERE task_id=$1 AND slot=$2`, taskID, slot).Scan(
		&account.Slot, &account.Mode, &account.Username, &account.PasswordCipher,
		&account.RoleName, &account.Organization, &account.RegistrationStatus)
	return account, err
}

func (d *DB) TaskTestAccountMetadata(taskID int64) ([]map[string]string, error) {
	rows, err := d.Query(`SELECT slot,mode,username,role_name,organization,registration_status
FROM task_test_accounts WHERE task_id=$1 ORDER BY slot`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]string{}
	for rows.Next() {
		var slot, mode, username, role, organization, status string
		if err := rows.Scan(&slot, &mode, &username, &role, &organization, &status); err != nil {
			return nil, err
		}
		out = append(out, map[string]string{"slot": slot, "mode": mode, "username": username, "role": role, "organization": organization, "registration_status": status})
	}
	return out, rows.Err()
}

func (d *DB) SetTaskTestAccountRegistrationStatus(taskID int64, slot, status string) error {
	_, err := d.Exec(`UPDATE task_test_accounts SET registration_status=$3 WHERE task_id=$1 AND slot=$2`, taskID, slot, status)
	return err
}
