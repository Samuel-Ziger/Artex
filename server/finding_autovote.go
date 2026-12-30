package server

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// seedAutoVoteSetting ensures the neuroartex_auto_vote setting exists in the
// database with a default of "false" (opt-in). Users enable it via the
// Settings UI or API: PUT /api/settings {key: "neuroartex_auto_vote", value: "true"}.
//
// When enabled, findings with low confidence are automatically scheduled for
// an independent retest using ARTEX's native retest system (db/finding_retests.go).
// This provides multi-agent voting: the original worker found the vuln, a fresh
// retester agent re-verifies it independently, and the verdict is recorded.
func (s *Server) seedAutoVoteSetting() {
	if val, _, _ := s.m.pg.GetSetting("neuroartex_auto_vote"); val != "" {
		return
	}
	_ = s.m.pg.SetSetting("neuroartex_auto_vote", "false")
	log.Printf("[neuroartex] auto-vote setting initialized (disabled by default)")
}

// maybeAutoVoteFinding checks a newly created finding and schedules an
// automatic retest (vote) when confidence is low. Called from the scheduler's
// OnFinding event loop in neuroartex_scheduler_hook.go.
func (s *Server) maybeAutoVoteFinding(ctx context.Context, findingID int64, poeLevel int, confidenceRationale, severity string) {
	val, _, _ := s.m.pg.GetSetting("neuroartex_auto_vote")
	if val != "true" {
		return
	}

	needsVote := false
	reason := ""

	switch {
	case poeLevel < 2:
		needsVote = true
		reason = fmt.Sprintf("PoE level %d < 2 (low confidence)", poeLevel)
	case confidenceRationale == "" && (strings.EqualFold(severity, "critical") || strings.EqualFold(severity, "high")):
		needsVote = true
		reason = "high/critical severity without confidence rationale"
	}

	if !needsVote {
		return
	}

	go func() {
		time.Sleep(3 * time.Second)
		if code, why := s.retestUnavailable(); code != 0 {
			log.Printf("[neuroartex-autovote] retest indisponivel para finding %d: %s", findingID, why)
			return
		}
		notes := fmt.Sprintf("[NeuroArtex Auto-Vote] %s. Re-verify this finding independently with a negative control.", reason)
		retest, conv, created, err := s.m.pg.CreateFindingRetest(ctx, findingID, notes)
		if err != nil {
			log.Printf("[neuroartex-autovote] failed to create retest for finding %d: %v", findingID, err)
			return
		}
		if !created {
			return
		}
		log.Printf("[neuroartex-autovote] retest %d (conv %d) for finding %d: %s", retest.ID, conv.ID, findingID, reason)
		busyKey := s.convBusyKey(conv.ID)
		s.chatMu.Lock()
		s.chatBusy[busyKey] = true
		s.chatMu.Unlock()
		s.runConversation(conv, retest.InitialMessage(), busyKey)
	}()
}
