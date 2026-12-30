package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Autumn-27/norma/llm"
)

// codexCLIProvider delegates each ARTEX model turn to the user's Codex CLI.
// Codex may consult its own skills and MCP servers before returning ARTEX tool
// calls. The host still executes and records those ARTEX calls.
type codexCLIProvider struct {
	bin, model, effort, workdir string
}

// ErrCodexInvalidToolArguments marks a malformed, deterministic tool response.
var ErrCodexInvalidToolArguments = errors.New("Codex CLI retornou argumentos inválidos para ferramenta ARTEX")

var codexOutputSchema = []byte(`{"type":"object","properties":{"text":{"type":"string"},"tool_calls":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},"input_json":{"type":"string"}},"required":["name","input_json"],"additionalProperties":false}}},"required":["text","tool_calls"],"additionalProperties":false}`)

type codexOutput struct {
	Text      string `json:"text"`
	ToolCalls []struct {
		Name      string `json:"name"`
		InputJSON string `json:"input_json"`
	} `json:"tool_calls"`
}

func newCodexCLIProvider(c Config) (llm.Provider, error) {
	if c.Model != "gpt-6-sol" && c.Model != "gpt-5.6-sol" {
		return nil, fmt.Errorf("Codex CLI Daybreak aceita apenas modelos Sol: %q", c.Model)
	}
	effort := c.ReasoningEffort
	if effort == "" {
		effort = "ultra"
	}
	validEffort := false
	for _, value := range []string{"low", "medium", "high", "xhigh", "max", "ultra"} {
		validEffort = validEffort || effort == value
	}
	if !validEffort {
		return nil, fmt.Errorf("esforço do Codex CLI não suportado: %q", effort)
	}
	bin := strings.TrimSpace(os.Getenv("ARTEX_CODEX_BIN"))
	if bin == "" {
		if home, err := os.UserHomeDir(); err == nil {
			bin = filepath.Join(home, ".local", "bin", "codex")
		}
	}
	if _, err := os.Stat(bin); err != nil {
		var lookupErr error
		bin, lookupErr = exec.LookPath("codex")
		if lookupErr != nil {
			return nil, fmt.Errorf("Codex CLI não encontrado: %w", lookupErr)
		}
	}
	workdir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return &codexCLIProvider{bin: bin, model: c.Model, effort: effort, workdir: workdir}, nil
}

func (p *codexCLIProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, err
	}
	prompt := codexTurnPrompt(string(payload))
	message, stop, usage, answer, err := p.completeOnce(ctx, req.Tools, prompt)
	if !errors.Is(err, ErrCodexInvalidToolArguments) {
		return message, stop, usage, err
	}
	// The ARTEX tool was not executed: request a corrected representation of
	// this one model turn before the engine considers replaying the whole work.
	corrected, correctedStop, retryUsage, _, retryErr := p.completeOnce(ctx, req.Tools, codexRepairPrompt(prompt, answer))
	usage.Add(retryUsage)
	if retryErr != nil {
		return llm.Message{}, "", usage, fmt.Errorf("Codex CLI não corrigiu os argumentos da ferramenta: %w", retryErr)
	}
	return corrected, correctedStop, usage, nil
}

func (p *codexCLIProvider) completeOnce(ctx context.Context, tools []llm.ToolSchema, prompt string) (llm.Message, string, llm.Usage, []byte, error) {
	dir, err := os.MkdirTemp("", "artex-codex-provider-")
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, nil, err
	}
	defer os.RemoveAll(dir)
	schemaPath, answerPath, eventsPath, errorPath := filepath.Join(dir, "schema.json"), filepath.Join(dir, "answer.json"), filepath.Join(dir, "events.jsonl"), filepath.Join(dir, "stderr.txt")
	if err := os.WriteFile(schemaPath, codexOutputSchema, 0600); err != nil {
		return llm.Message{}, "", llm.Usage{}, nil, err
	}
	events, err := os.Create(eventsPath)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, nil, err
	}
	defer events.Close()
	stderr, err := os.Create(errorPath)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, nil, err
	}
	defer stderr.Close()
	command := exec.CommandContext(ctx, p.bin, "exec", "--skip-git-repo-check", "-c", "daybreak=true", "--model", p.model, "--effort", p.effort,
		"--cyber-access-program", "daybreak_blue", "--sandbox", "read-only", "--approvals-reviewer", "auto-review",
		"--ephemeral", "--json", "--output-schema", schemaPath, "--output-last-message", answerPath, "-C", p.workdir, "-")
	command.Stdout, command.Stderr = events, stderr
	command.Stdin = strings.NewReader(prompt)
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return llm.Message{}, "", llm.Usage{}, nil, ctx.Err()
		}
		return llm.Message{}, "", llm.Usage{}, nil, fmt.Errorf("Codex CLI Daybreak falhou: %w: %s", err, codexError(eventsPath, errorPath))
	}
	answer, err := os.ReadFile(answerPath)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, nil, fmt.Errorf("Codex CLI não retornou resposta: %w", err)
	}
	message, stop, err := parseCodexOutput(answer, tools)
	if err != nil {
		return llm.Message{}, "", codexUsage(eventsPath), answer, err
	}
	return message, stop, codexUsage(eventsPath), answer, nil
}

func codexRepairPrompt(prompt string, previous []byte) string {
	return prompt + "\n\nA resposta anterior foi rejeitada porque um input_json de ferramenta ARTEX não era um objeto JSON válido. A ferramenta não foi executada. Corrija apenas a representação dos argumentos e devolva novamente o objeto completo do esquema, com as mesmas chamadas planejadas. Não execute as ferramentas pelo seu terminal. Resposta rejeitada:\n" + string(previous)
}

func codexTurnPrompt(requestJSON string) string {
	return `Você é o executor LLM de uma rodada dos agentes ARTEX. Cumpra as instruções de sistema e o histórico fornecidos em JSON abaixo. Use suas skills e seus servidores MCP configurados, incluindo Mind, quando forem úteis. Para as ferramentas listadas em "tools", devolva chamadas em "tool_calls" com o nome exato e os argumentos como JSON serializado em "input_json"; quem executa essas ferramentas é o ARTEX. "input_json" deve conter um objeto JSON válido, com os campos exigidos pelo esquema da ferramenta: por exemplo, para Bash, "{\"command\":\"pwd\"}". Escape aspas e quebras de linha dentro dessa string. Nunca use texto simples, array ou string vazia em "input_json". Não execute ferramentas ARTEX pelo seu terminal. Não acesse alvos pelo seu terminal nem por ferramentas próprias; ações no alvo devem passar pelas ferramentas ARTEX. Se não precisar de ferramenta ARTEX, responda em "text". Se precisar de ferramenta, pode deixar "text" vazio. Nunca retorne uma ferramenta inexistente. Escreva texto voltado ao usuário em português do Brasil e preserve evidências literalmente. Retorne somente o objeto do esquema solicitado.

Requisição ARTEX:
` + requestJSON
}

func parseCodexOutput(raw []byte, tools []llm.ToolSchema) (llm.Message, string, error) {
	var output codexOutput
	if err := json.Unmarshal(raw, &output); err != nil {
		return llm.Message{}, "", fmt.Errorf("resposta estruturada inválida do Codex CLI: %w", err)
	}
	if len(output.ToolCalls) > 16 {
		return llm.Message{}, "", errors.New("Codex CLI retornou ferramentas demais em uma rodada")
	}
	known := make(map[string]bool, len(tools))
	for _, tool := range tools {
		known[tool.Name] = true
	}
	message := llm.Message{Role: llm.RoleAssistant}
	if output.Text != "" {
		message.Content = append(message.Content, llm.TextBlock(output.Text))
	}
	for i, call := range output.ToolCalls {
		if !known[call.Name] {
			return llm.Message{}, "", fmt.Errorf("Codex CLI solicitou ferramenta ARTEX desconhecida: %q", call.Name)
		}
		input, err := parseCodexToolInput(call.InputJSON)
		if err != nil {
			return llm.Message{}, "", fmt.Errorf("%w: %s", ErrCodexInvalidToolArguments, call.Name)
		}
		message.Content = append(message.Content, llm.ContentBlock{
			Type: llm.BlockToolUse, ID: fmt.Sprintf("codex_%d_%d", time.Now().UnixNano(), i),
			Name: call.Name, Input: input,
		})
	}
	if len(message.Content) == 0 {
		return llm.Message{}, "", errors.New("Codex CLI terminou sem texto nem ferramentas")
	}
	if len(output.ToolCalls) > 0 {
		return message, "tool_use", nil
	}
	return message, "end_turn", nil
}

func parseCodexToolInput(value string) (json.RawMessage, error) {
	candidate := strings.TrimSpace(value)
	if strings.HasPrefix(candidate, "```") && strings.HasSuffix(candidate, "```") {
		candidate = strings.TrimSpace(strings.TrimSuffix(candidate, "```"))
		candidate = strings.TrimSpace(strings.TrimPrefix(candidate, "```"))
		candidate = strings.TrimSpace(strings.TrimPrefix(candidate, "json"))
	}
	for range 2 {
		var input map[string]any
		if err := json.Unmarshal([]byte(candidate), &input); err == nil && input != nil {
			return json.RawMessage(candidate), nil
		}
		var wrapped string
		if err := json.Unmarshal([]byte(candidate), &wrapped); err != nil {
			break
		}
		candidate = strings.TrimSpace(wrapped)
	}
	return nil, ErrCodexInvalidToolArguments
}

func (p *codexCLIProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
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

func codexUsage(path string) llm.Usage {
	f, err := os.Open(path)
	if err != nil {
		return llm.Usage{}
	}
	defer f.Close()
	var usage llm.Usage
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 2*1024*1024)
	for scanner.Scan() {
		var event struct {
			Type  string `json:"type"`
			Usage struct {
				Input      int `json:"input_tokens"`
				Output     int `json:"output_tokens"`
				Cached     int `json:"cached_input_tokens"`
				CacheWrite int `json:"cache_write_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Type == "turn.completed" {
			usage = llm.Usage{InputTokens: event.Usage.Input, OutputTokens: event.Usage.Output,
				CacheReadTokens: event.Usage.Cached, CacheWriteTokens: event.Usage.CacheWrite}
		}
	}
	return usage
}

func codexError(eventsPath, errorPath string) string {
	f, err := os.Open(eventsPath)
	if err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 4096), 2*1024*1024)
		for scanner.Scan() {
			var event struct {
				Type    string `json:"type"`
				Message string `json:"message"`
				Error   struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Type == "turn.failed" {
				return tail(event.Error.Message, 1200)
			}
		}
	}
	data, _ := os.ReadFile(errorPath)
	return tail(string(data), 1200)
}

func tail(value string, limit int) string {
	if len(value) > limit {
		return value[len(value)-limit:]
	}
	return value
}
