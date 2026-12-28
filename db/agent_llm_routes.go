package db

import (
	"database/sql"
	"errors"
	"fmt"
)

type AgentLLMRoutes struct {
	FallbackIDs []int64 `json:"fallback_profile_ids"`
	ParallelID  *int64  `json:"parallel_profile_id"`
}

func (d *DB) GetAgentLLMRoutes(key string) (AgentLLMRoutes, error) {
	out := AgentLLMRoutes{FallbackIDs: []int64{}}
	rows, err := d.Query(`SELECT mode,profile_id FROM agent_llm_routes WHERE agent_key=$1 ORDER BY mode,position`, key)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var mode string
		var id int64
		if err := rows.Scan(&mode, &id); err != nil {
			return out, err
		}
		if mode == "fallback" {
			out.FallbackIDs = append(out.FallbackIDs, id)
		} else if mode == "parallel" {
			out.ParallelID = &id
		}
	}
	return out, rows.Err()
}

func ValidateAgentLLMRoutes(primary *int64, routes AgentLLMRoutes) error {
	if len(routes.FallbackIDs) > 2 {
		return errors.New("máximo de duas LLMs de reserva")
	}
	seen := map[int64]bool{}
	if primary != nil {
		seen[*primary] = true
	}
	for _, id := range routes.FallbackIDs {
		if id <= 0 || seen[id] {
			return errors.New("LLMs de reserva duplicadas ou inválidas")
		}
		seen[id] = true
	}
	if routes.ParallelID != nil && (*routes.ParallelID <= 0 || seen[*routes.ParallelID]) {
		return errors.New("LLM paralela deve ser diferente da principal e das reservas")
	}
	if routes.ParallelID != nil && primary == nil {
		return errors.New("selecione uma LLM principal antes do modo paralelo")
	}
	return nil
}

func (d *DB) SetAgentLLMRoutes(key string, primary *int64, routes AgentLLMRoutes) error {
	if err := ValidateAgentLLMRoutes(primary, routes); err != nil {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var agentID int64
	if err = tx.QueryRow(`SELECT id FROM agents WHERE key=$1 FOR UPDATE`, key).Scan(&agentID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("agente não encontrado")
		}
		return err
	}
	if err = lockLLMProfileForReference(tx, primary); err != nil {
		return err
	}
	for _, id := range routes.FallbackIDs {
		if err = lockLLMProfileForReference(tx, &id); err != nil {
			return err
		}
	}
	if routes.ParallelID != nil {
		if err = lockLLMProfileForReference(tx, routes.ParallelID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`DELETE FROM agent_llm_routes WHERE agent_key=$1`, key); err != nil {
		return err
	}
	for i, id := range routes.FallbackIDs {
		if _, err = tx.Exec(`INSERT INTO agent_llm_routes(agent_key,mode,position,profile_id) VALUES($1,'fallback',$2,$3)`, key, i+1, id); err != nil {
			return err
		}
	}
	if routes.ParallelID != nil {
		if _, err = tx.Exec(`INSERT INTO agent_llm_routes(agent_key,mode,position,profile_id) VALUES($1,'parallel',1,$2)`, key, *routes.ParallelID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`UPDATE agents SET llm_profile_id=$2 WHERE key=$1`, key, primary); err != nil {
		return err
	}
	return tx.Commit()
}
