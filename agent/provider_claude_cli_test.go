package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestClaudeCLIPlanLimitOnStdoutWithNonzeroExit(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' '{\"is_error\":true,\"result\":\"You have hit your weekly limit\"}'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	provider := &claudeCLIProvider{bin: bin, model: "test", effort: "high", workdir: t.TempDir()}
	_, _, _, err := provider.Complete(context.Background(), llm.CompletionRequest{})
	if err == nil || !strings.Contains(err.Error(), "You have hit your weekly limit") {
		t.Fatalf("mensagem de limite perdida: %v", err)
	}
	if !IsQuotaExhaustedMessage(err.Error()) {
		t.Fatalf("limite do Claude não classificado para a reserva: %v", err)
	}
}
