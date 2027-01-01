package cloudattack

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/execx"
)

func TestExecuteChainRunsRealCommands(t *testing.T) {
	var ran []string
	exec := execx.Func(func(_ context.Context, command string) (string, int, error) {
		ran = append(ran, command)
		return "ok: " + command, 0, nil
	})

	chain := PrivescChain{Provider: AWS, Steps: []PrivescStep{
		{Technique: "a", Command: "aws sts get-caller-identity"},
		{Technique: "b", Command: "aws iam attach-user-policy --user-name x"},
	}}

	res, err := NewCloudEngine().ExecuteChain(context.Background(), chain, exec)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success {
		t.Fatalf("expected success, got steps: %+v", res.Steps)
	}
	if len(res.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(res.Steps))
	}
	if len(ran) != 2 {
		t.Fatalf("expected 2 commands run, got %d (%v)", len(ran), ran)
	}
	for i, want := range []string{"aws sts get-caller-identity", "aws iam attach-user-policy --user-name x"} {
		if ran[i] != want {
			t.Fatalf("step %d command = %q, want %q", i, ran[i], want)
		}
		if res.Steps[i].Status != "completed" {
			t.Fatalf("step %d status = %q", i, res.Steps[i].Status)
		}
	}
}

func TestExecuteChainStopsOnFailure(t *testing.T) {
	exec := execx.Func(func(_ context.Context, command string) (string, int, error) {
		if command == "fail" {
			return "", 1, errors.New("boom")
		}
		return "ok", 0, nil
	})

	chain := PrivescChain{Provider: Azure, Steps: []PrivescStep{
		{Technique: "a", Command: "ok-one"},
		{Technique: "b", Command: "fail"},
		{Technique: "c", Command: "never"},
	}}

	res, err := NewCloudEngine().ExecuteChain(context.Background(), chain, exec)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success {
		t.Fatal("expected failure")
	}
	if len(res.Steps) != 3 {
		t.Fatalf("expected 3 step results, got %d", len(res.Steps))
	}
	if res.Steps[0].Status != "completed" {
		t.Fatalf("step 0 status = %q", res.Steps[0].Status)
	}
	if res.Steps[1].Status != "failed" {
		t.Fatalf("step 1 status = %q", res.Steps[1].Status)
	}
	if res.Steps[2].Status != "skipped" {
		t.Fatalf("step 2 status = %q", res.Steps[2].Status)
	}
}

func TestExecuteChainRejectsEmptyAndNilExecutor(t *testing.T) {
	e := NewCloudEngine()
	if _, err := e.ExecuteChain(context.Background(), PrivescChain{}, execx.Func(func(context.Context, string) (string, int, error) { return "", 0, nil })); err == nil {
		t.Fatal("expected empty chain error")
	}
	if _, err := e.ExecuteChain(context.Background(), PrivescChain{Steps: []PrivescStep{{Command: "true"}}}, nil); err == nil {
		t.Fatal("expected nil executor error")
	}
}

func TestExecuteChainSkipsEmptyCommand(t *testing.T) {
	exec := execx.Func(func(_ context.Context, command string) (string, int, error) {
		return strings.TrimSpace(command), 0, nil
	})
	chain := PrivescChain{Provider: GCP, Steps: []PrivescStep{{Technique: "no-command"}}}
	res, err := NewCloudEngine().ExecuteChain(context.Background(), chain, exec)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success {
		t.Fatal("expected failure")
	}
	if res.Steps[0].Status != "skipped" {
		t.Fatalf("status = %q", res.Steps[0].Status)
	}
}
