package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/BaaRai/NeuroArtex/llmrec"
	"github.com/BaaRai/NeuroArtex/programimport"
)

// importProgramReq is the body of POST /api/tasks/import-program: the raw
// program brief pasted by the operator, and optionally the LLM profile to run
// the extraction on (0/omitted = active profile).
type importProgramReq struct {
	Text      string `json:"text"`
	ProfileID *int64 `json:"profile_id,omitempty"`
}

// importProgram parses a pasted bug bounty / pentest program brief into the
// structured fields of the task-creation form. It creates no task and changes
// no state: it runs one bounded LLM completion and returns the parsed result for
// the operator to review, edit and confirm. The operator then submits the normal
// create-task request, which re-validates every field (scope, identity header,
// etc.). The pasted text is treated as untrusted data inside programimport.
func (s *Server) importProgram(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var req importProgramReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	var profileID int64
	if req.ProfileID != nil {
		profileID = *req.ProfileID
	}
	// Reuse the one-shot provider resolver (0 → active profile); present a neutral
	// message to the operator if no model is configured.
	prov, _, err := s.judgeProvider(profileID)
	if err != nil {
		writeErr(w, 400, "nenhum perfil de LLM utilizável está configurado para interpretar o programa")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	ctx = llmrec.WithWorker(ctx, "import")
	intake, err := programimport.Extract(ctx, prov, req.Text)
	if err != nil {
		// Status by cause: bad input is the client's to fix; a provider failure or
		// the timeout is an upstream problem worth a retry.
		switch {
		case errors.Is(err, programimport.ErrEmptyText):
			writeErr(w, 400, "cole o texto do programa para interpretar")
		case errors.Is(err, programimport.ErrTextTooLarge):
			writeErr(w, 413, "o texto do programa é muito grande; envie um trecho menor")
		case errors.Is(err, context.DeadlineExceeded):
			writeErr(w, 504, "a interpretação do programa demorou demais; tente novamente")
		default:
			writeErr(w, 502, "não foi possível interpretar o programa: "+err.Error())
		}
		return
	}
	writeJSON(w, 200, intake)
}
