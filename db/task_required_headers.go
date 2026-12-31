package db

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// TaskRequiredHeader is an operator-supplied program identification header.
// Only X-* headers are supported: authentication, Host and framing headers must
// remain under the normal HTTP client's control.
type TaskRequiredHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var ErrTaskRequiredHeaderInvalid = errors.New("cabeçalho obrigatório da tarefa inválido")

const MaxTaskRequiredHeaders = 16

func NormalizeTaskRequiredHeaders(headers []TaskRequiredHeader) ([]TaskRequiredHeader, error) {
	if len(headers) > MaxTaskRequiredHeaders {
		return nil, fmt.Errorf("%w: máximo de %d cabeçalhos", ErrTaskRequiredHeaderInvalid, MaxTaskRequiredHeaders)
	}
	out := make([]TaskRequiredHeader, 0, len(headers))
	seen := make(map[string]bool, len(headers))
	for _, h := range headers {
		name := http.CanonicalHeaderKey(strings.TrimSpace(h.Name))
		if len(name) < 3 || len(name) > 80 || !strings.HasPrefix(name, "X-") || !validHeaderToken(name) {
			return nil, fmt.Errorf("%w: nome deve ser um cabeçalho X-* válido", ErrTaskRequiredHeaderInvalid)
		}
		if len(h.Value) == 0 || len(h.Value) > 512 || !validHeaderValue(h.Value) {
			return nil, fmt.Errorf("%w: valor vazio, longo ou com caractere de controle", ErrTaskRequiredHeaderInvalid)
		}
		if seen[name] {
			return nil, fmt.Errorf("%w: nome duplicado", ErrTaskRequiredHeaderInvalid)
		}
		seen[name] = true
		out = append(out, TaskRequiredHeader{Name: name, Value: h.Value})
	}
	return out, nil
}

func validHeaderToken(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))) {
			return false
		}
	}
	return true
}

func validHeaderValue(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func insertTaskRequiredHeaders(tx *sql.Tx, taskID int64, headers []TaskRequiredHeader) error {
	for _, h := range headers {
		if _, err := tx.Exec(`INSERT INTO task_required_headers(task_id,name,value) VALUES ($1,$2,$3)`, taskID, h.Name, h.Value); err != nil {
			return err
		}
	}
	return nil
}

// TaskRequiredHeaders reads the effective policy. A DB error is a refusal,
// never interpreted as a task without a header requirement.
func (d *DB) TaskRequiredHeaders(taskID int64) ([]TaskRequiredHeader, error) {
	if d == nil || taskID <= 0 {
		return nil, errors.New("tarefa inválida para cabeçalhos obrigatórios")
	}
	rows, err := d.Query(`SELECT name,value FROM task_required_headers WHERE task_id=$1 ORDER BY name`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskRequiredHeader
	for rows.Next() {
		var h TaskRequiredHeader
		if err := rows.Scan(&h.Name, &h.Value); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return NormalizeTaskRequiredHeaders(out)
}
