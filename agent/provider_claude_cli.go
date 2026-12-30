package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Autumn-27/norma/llm"
)

// claudeCLIProvider usa a instalação oficial do Claude Code e a conta já
// autenticada pelo próprio usuário. O acesso do programa Cyber Verification é
// concedido pela Anthropic à conta; não existe chave local que o habilite.
type claudeCLIProvider struct {
	bin, model, effort, workdir string
}

func newClaudeCLIProvider(c Config) (llm.Provider, error) {
	bin := strings.TrimSpace(os.Getenv("ARTEX_CLAUDE_BIN"))
	if bin == "" {
		if home, err := os.UserHomeDir(); err == nil {
			candidate := filepath.Join(home, ".local", "bin", "claude")
			if _, err := os.Stat(candidate); err == nil {
				bin = candidate
			}
		}
		if bin == "" {
			var err error
			bin, err = exec.LookPath("claude")
			if err != nil {
				return nil, fmt.Errorf("Claude Code não encontrado: %w", err)
			}
		}
	}
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("Claude Code não encontrado: %w", err)
	}
	effort := c.ReasoningEffort
	if effort == "" {
		effort = "high"
	}
	switch effort {
	case "low", "medium", "high", "xhigh", "max":
	default:
		return nil, fmt.Errorf("esforço do Claude Code não suportado: %q", effort)
	}
	workdir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return &claudeCLIProvider{bin: bin, model: c.Model, effort: effort, workdir: workdir}, nil
}

func (p *claudeCLIProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, err
	}
	cmd := exec.CommandContext(ctx, p.bin, "-p", "--model", p.model, "--effort", p.effort,
		"--permission-mode", "plan", "--no-session-persistence", "--max-turns", "4",
		"--output-format", "json", "--json-schema", string(codexOutputSchema))
	cmd.Dir = p.workdir
	cmd.Stdin = strings.NewReader(claudeTurnPrompt(string(payload)))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return llm.Message{}, "", llm.Usage{}, ctx.Err()
		}
		failure := strings.TrimSpace(stderr.String())
		if failure == "" {
			// Claude Code can put a structured plan-limit error on stdout while
			// exiting nonzero and leaving stderr empty.
			var cliError struct {
				Result string `json:"result"`
				Error  struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal([]byte(stdout.String()), &cliError) == nil {
				failure = cliError.Result
				if failure == "" {
					failure = cliError.Error.Message
				}
			}
		}
		return llm.Message{}, "", llm.Usage{}, fmt.Errorf("Claude Code falhou: %w: %s", err, tail(failure, 1200))
	}
	var result struct {
		IsError          bool            `json:"is_error"`
		Subtype          string          `json:"subtype"`
		Result           string          `json:"result"`
		StructuredOutput json.RawMessage `json:"structured_output"`
		Usage            struct {
			Input      int `json:"input_tokens"`
			Output     int `json:"output_tokens"`
			CacheRead  int `json:"cache_read_input_tokens"`
			CacheWrite int `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &result); err != nil {
		return llm.Message{}, "", llm.Usage{}, fmt.Errorf("resposta JSON inválida do Claude Code: %w", err)
	}
	if result.IsError || result.Subtype != "success" {
		return llm.Message{}, "", llm.Usage{}, fmt.Errorf("Claude Code não concluiu a rodada: %s", tail(result.Result, 1200))
	}
	answer := result.StructuredOutput
	if len(answer) == 0 {
		answer = []byte(result.Result)
	}
	if len(answer) == 0 {
		return llm.Message{}, "", llm.Usage{}, errors.New("Claude Code não retornou resposta estruturada")
	}
	message, stop, err := parseCodexOutput(answer, req.Tools)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, fmt.Errorf("resposta estruturada do Claude Code: %w", err)
	}
	usage := llm.Usage{InputTokens: result.Usage.Input, OutputTokens: result.Usage.Output,
		CacheReadTokens: result.Usage.CacheRead, CacheWriteTokens: result.Usage.CacheWrite}
	return message, stop, usage, nil
}

func claudeTurnPrompt(requestJSON string) string {
	return `Você é o executor LLM de uma rodada dos agentes ARTEX. Siga as instruções de sistema e o histórico em JSON abaixo. Para qualquer ferramenta listada em "tools", devolva a chamada em "tool_calls" com nome exato e argumentos JSON serializados em "input_json"; o ARTEX a executará. Não execute ações em alvos por ferramentas próprias. Se não houver chamada, responda em "text". Escreva para o usuário em português do Brasil e preserve evidências literalmente. Retorne apenas o objeto solicitado pelo esquema.

Requisição ARTEX:
` + requestJSON
}

func (p *claudeCLIProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		message, stop, usage, err := p.Complete(ctx, req)
		if err != nil {
			yield(llm.StreamEvent{}, err)
			return
		}
		for _, block := range message.Content {
			switch block.Type {
			case llm.BlockText:
				if !yield(llm.StreamEvent{Type: llm.SETextDelta, Text: block.Text}, nil) {
					return
				}
			case llm.BlockToolUse:
				if !yield(llm.StreamEvent{Type: llm.SEToolUseStart, ToolID: block.ID, ToolName: block.Name}, nil) {
					return
				}
				if !yield(llm.StreamEvent{Type: llm.SEToolInputJSON, Text: string(block.Input)}, nil) {
					return
				}
			}
		}
		if !yield(llm.StreamEvent{Type: llm.SEMessageDelta, StopReason: stop, Usage: usage}, nil) {
			return
		}
		yield(llm.StreamEvent{Type: llm.SEMessageStop}, nil)
	}
}
