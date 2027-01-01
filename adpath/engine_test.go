package adpath

import (
	"context"
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/execx"
)

func TestExecuteRunsGeneratedCommands(t *testing.T) {
	path := &AttackPath{Steps: []PathStep{
		{Source: ADNode{Name: "svc-user"}, Target: ADNode{Name: "dc01"}, Technique: TechKerberoast},
		{Source: ADNode{Name: "svc-user"}, Target: ADNode{Name: "dc01"}, Technique: TechDCSync},
	}}
	var ran []string
	exec := execx.Func(func(_ context.Context, command string) (string, int, error) {
		ran = append(ran, command)
		return "out", 0, nil
	})

	res, err := New().Execute(context.Background(), path, ExecutionConfig{Domain: "corp.local", Username: "svc-user", Hash: "aad3b435b51404eeaad3b435b51404ee"}, exec)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || !res.ReachedTarget {
		t.Fatalf("expected success, got %+v", res)
	}
	if len(res.StepResults) != 2 || len(ran) != 2 {
		t.Fatalf("expected 2 steps run, got %d/%d", len(res.StepResults), len(ran))
	}
	if !strings.Contains(ran[0], "rubeus kerberoast") {
		t.Fatalf("step 0 command = %q", ran[0])
	}
	if !strings.Contains(ran[1], "secretsdump") {
		t.Fatalf("step 1 command = %q", ran[1])
	}
	if res.StepResults[0].Status != StepCompleted || res.StepResults[1].Status != StepCompleted {
		t.Fatalf("unexpected statuses: %+v", res.StepResults)
	}
}

func TestExecuteStopsOnFailureAndSkips(t *testing.T) {
	path := &AttackPath{Steps: []PathStep{
		{Source: ADNode{Name: "a"}, Target: ADNode{Name: "b"}, Technique: TechKerberoast},
		{Source: ADNode{Name: "b"}, Target: ADNode{Name: "c"}, Technique: TechPassTheHash},
		{Source: ADNode{Name: "c"}, Target: ADNode{Name: "d"}, Technique: TechDCSync},
	}}
	exec := execx.Func(func(_ context.Context, command string) (string, int, error) {
		if strings.Contains(command, "sekurlsa") {
			return "", 1, nil
		}
		return "out", 0, nil
	})

	res, err := New().Execute(context.Background(), path, ExecutionConfig{Domain: "d", Username: "u", Hash: "h"}, exec)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success {
		t.Fatal("expected failure")
	}
	if res.StepResults[0].Status != StepCompleted {
		t.Fatalf("step 0 = %q", res.StepResults[0].Status)
	}
	if res.StepResults[1].Status != StepFailed {
		t.Fatalf("step 1 = %q", res.StepResults[1].Status)
	}
	if res.StepResults[2].Status != StepSkipped {
		t.Fatalf("step 2 = %q", res.StepResults[2].Status)
	}
}

func TestExecuteRejectsInvalidInputs(t *testing.T) {
	e := New()
	if _, err := e.Execute(context.Background(), nil, ExecutionConfig{}, execx.Func(func(context.Context, string) (string, int, error) { return "", 0, nil })); err == nil {
		t.Fatal("expected empty path error")
	}
	path := &AttackPath{Steps: []PathStep{{Technique: TechKerberoast}}}
	if _, err := e.Execute(context.Background(), path, ExecutionConfig{}, nil); err == nil {
		t.Fatal("expected nil executor error")
	}
}

func TestExecuteSkipsUnknownTechnique(t *testing.T) {
	path := &AttackPath{Steps: []PathStep{
		{Source: ADNode{Name: "a"}, Target: ADNode{Name: "b"}, Technique: Technique("made-up")},
	}}
	exec := execx.Func(func(_ context.Context, _ string) (string, int, error) {
		t.Fatal("executor must not run for an unknown technique")
		return "", 0, nil
	})
	res, err := New().Execute(context.Background(), path, ExecutionConfig{}, exec)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success {
		t.Fatal("expected failure")
	}
	if res.StepResults[0].Status != StepSkipped {
		t.Fatalf("status = %q", res.StepResults[0].Status)
	}
}
