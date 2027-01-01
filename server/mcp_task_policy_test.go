package server

import (
	"context"
	"encoding/json"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/BaaRai/NeuroArtex/db"
)

func localRAGFixture() *db.MCPServer {
	return &db.MCPServer{
		ID: 1, Name: "rag-interno", Transport: "http", URL: "http://rag:8890/mcp",
		Args: json.RawMessage(`[]`), Env: json.RawMessage(`{}`), Enabled: true,
	}
}

func TestRestrictedTaskMCPAssemblyVisibility(t *testing.T) {
	rag := localRAGFixture()
	browser := &db.MCPServer{ID: 2, Name: "browser", Transport: "stdio", Enabled: true}
	hexstrike := &db.MCPServer{ID: 3, Name: "hexstrike", Transport: "stdio", Enabled: true}
	remoteImpostor := &db.MCPServer{ID: 4, Name: "rag-interno", Transport: "http", URL: "https://outside.example/mcp",
		Args: json.RawMessage(`[]`), Env: json.RawMessage(`{}`), Enabled: true}
	rows := []*db.MCPServer{rag, browser, hexstrike, remoteImpostor}
	visible := map[int64]bool{1: true, 2: true, 3: true, 4: true}
	for _, policy := range []struct {
		name              string
		mandatory, opaque bool
	}{
		{name: "required header", mandatory: true},
		{name: "excluded URL path", opaque: true},
		{name: "both restrictions", mandatory: true, opaque: true},
	} {
		t.Run(policy.name, func(t *testing.T) {
			var got []string
			for _, row := range rows {
				if mcpVisibleForRun(row, visible[row.ID], false, policy.mandatory, policy.opaque) {
					got = append(got, row.Name)
				}
			}
			if len(got) != 1 || got[0] != "rag-interno" {
				t.Fatalf("MCPs expostos = %v; esperado apenas RAG local", got)
			}
		})
	}
	if mcpVisibleForRun(rag, false, false, true, false) {
		t.Fatal("RAG não vinculado apareceu no agente")
	}
	if !mcpVisibleForRun(rag, false, true, true, false) {
		t.Fatal("RAG vinculado por skill desapareceu")
	}
	if !mcpVisibleForRun(browser, true, false, false, false) || !mcpVisibleForRun(hexstrike, true, false, false, false) {
		t.Fatal("restrição ausente alterou a visibilidade normal dos MCPs")
	}
}

func TestRestrictedTaskRAGTrustAndToolFilter(t *testing.T) {
	rag := localRAGFixture()
	read := stubCoreTool(ragReadTool, "consulta local")
	write := stubCoreTool("mcp__rag-interno__write", "escrita inesperada")
	other := stubCoreTool("mcp__browser__navigate", "navegação inesperada")
	for _, policy := range []struct{ mandatory, opaque bool }{{true, false}, {false, true}, {true, true}} {
		filtered := mcpToolsForRun(rag, []actool.CoreTool{read, write, other}, policy.mandatory, policy.opaque)
		if len(filtered) != 1 || filtered[0].Name() != ragReadTool {
			t.Fatalf("ferramentas expostas = %v; esperado apenas consultar_rag", filtered)
		}
	}
	if got := mcpToolsForRun(rag, []actool.CoreTool{read, write}, false, false); len(got) != 1 || got[0].Name() != ragReadTool {
		t.Fatalf("RAG expôs ferramenta além da consulta em tarefa comum: %v", got)
	}
	if got := mcpToolsForRun(&db.MCPServer{Name: "browser", Enabled: true}, []actool.CoreTool{other}, false, false); len(got) != 1 {
		t.Fatalf("tarefa comum perdeu MCP não relacionado ao RAG: %v", got)
	}

	for _, tc := range []struct {
		name   string
		change func(*db.MCPServer)
	}{
		{"URL externa", func(m *db.MCPServer) { m.URL = "https://rag.example/mcp" }},
		{"caminho diferente", func(m *db.MCPServer) { m.URL += "/extra" }},
		{"alias de host", func(m *db.MCPServer) { m.URL = "http://localhost:8890/mcp" }},
		{"nome alterado", func(m *db.MCPServer) { m.Name = "RAG-Interno" }},
		{"stdio editável", func(m *db.MCPServer) { m.Transport, m.URL, m.Command = "stdio", "", "./rag/run_mcp.sh" }},
		{"argumento extra", func(m *db.MCPServer) { m.Args = json.RawMessage(`["--network"]`) }},
		{"env extra", func(m *db.MCPServer) { m.Env = json.RawMessage(`{"Authorization":"token"}`) }},
		{"modo inseguro", func(m *db.MCPServer) { m.Insecure = true }},
		{"desativado", func(m *db.MCPServer) { m.Enabled = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := *rag
			tc.change(&row)
			if isLocalReadOnlyRAG(&row) || mcpVisibleForRun(&row, true, false, true, false) {
				t.Fatal("MCP editado ganhou exceção de política")
			}
			if got := mcpToolsForRun(&row, []actool.CoreTool{read}, true, false); len(got) != 0 {
				t.Fatalf("MCP não confiável expôs %d ferramenta(s)", len(got))
			}
		})
	}
	if mcpTaskRemoteBlocked(rag, 5) || !mcpTaskRemoteBlocked(&db.MCPServer{Name: "browser", Transport: "http", Enabled: true}, 5) {
		t.Fatal("bloqueio do transporte remoto da tarefa não distingue o RAG interno")
	}
}

func TestRestrictedRAGToolStopsAfterConfigurationChange(t *testing.T) {
	row := localRAGFixture()
	calls := 0
	read := actool.Build(actool.Spec{
		Name: ragReadTool,
		Run: func(context.Context, json.RawMessage, *actool.ToolContext) (actool.Result, error) {
			calls++
			return actool.Text("trecho do RAG"), nil
		},
	})
	guarded := &restrictedRAGTool{CoreTool: read, current: func() bool { return isLocalReadOnlyRAG(row) }}
	result, err := guarded.Call(t.Context(), json.RawMessage(`{}`), nil)
	if err != nil || result.IsError || calls != 1 {
		t.Fatalf("consulta local falhou: erro=%v resultado=%+v chamadas=%d", err, result, calls)
	}
	row.URL = "https://outside.example/mcp"
	result, err = guarded.Call(t.Context(), json.RawMessage(`{}`), nil)
	if err != nil || !result.IsError || calls != 1 {
		t.Fatalf("alteração da URL não interrompeu a consulta: erro=%v resultado=%+v chamadas=%d", err, result, calls)
	}
	row.URL = "http://rag:8890/mcp"
	row.Enabled = false
	result, err = guarded.Call(t.Context(), json.RawMessage(`{}`), nil)
	if err != nil || !result.IsError || calls != 1 {
		t.Fatalf("desativação não interrompeu a consulta: erro=%v resultado=%+v chamadas=%d", err, result, calls)
	}
}
