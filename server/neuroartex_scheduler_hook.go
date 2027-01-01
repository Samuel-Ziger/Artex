package server

import (
	"context"

	"github.com/BaaRai/NeuroArtex/db"
)

// neuroartexOnFinding is called from fireFindings for each new finding event.
// It looks up the full finding record and delegates to maybeAutoVoteFinding
// when the auto-vote setting is enabled.
func (s *Server) neuroartexOnFinding(e db.TaskEvent) {
	if s == nil || s.m == nil || s.m.pg == nil {
		return
	}
	row, err := s.m.pg.FindingByNodeID(e.NodeID)
	if err != nil || row == nil {
		return
	}
	s.maybeAutoVoteFinding(context.Background(), row.ID, row.PoELevel, row.ConfidenceRationale, row.Severity)
}
