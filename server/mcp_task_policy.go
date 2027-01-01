package server

import (
	"context"
	"encoding/json"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/BaaRai/NeuroArtex/db"
)

const ragReadTool = "mcp__rag-interno__consultar_rag"

// isLocalReadOnlyRAG recognizes only the built-in service on the private
// Compose network. The MCP name alone is editable and is not a trust boundary.
func isLocalReadOnlyRAG(m *db.MCPServer) bool {
	return m != nil && m.Enabled && m.Name == "rag-interno" &&
		m.Transport == "http" && m.URL == "http://rag:8890/mcp" &&
		m.Command == "" && !m.Insecure &&
		emptyJSONArray(m.Args) && emptyJSONObject(m.Env)
}

func emptyJSONArray(raw json.RawMessage) bool {
	var items []json.RawMessage
	return json.Unmarshal(raw, &items) == nil && items != nil && len(items) == 0
}

func emptyJSONObject(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	return json.Unmarshal(raw, &fields) == nil && fields != nil && len(fields) == 0
}

func mcpVisibleForRun(m *db.MCPServer, directVisible, skillGated, mandatoryHeaders, opaqueURLScope bool) bool {
	if m == nil || !m.Enabled || (!directVisible && !skillGated) {
		return false
	}
	return (!mandatoryHeaders && !opaqueURLScope) || isLocalReadOnlyRAG(m)
}

// Keep only the RAG's exact read tool even if its tools/list response advertises
// additional methods. The same rule applies to every task, not only restricted
// ones, so a later server update cannot add a write-capable tool to this bridge.
func mcpToolsForRun(m *db.MCPServer, tools []actool.CoreTool, mandatoryHeaders, opaqueURLScope bool) []actool.CoreTool {
	if isLocalReadOnlyRAG(m) {
		filtered := make([]actool.CoreTool, 0, 1)
		for _, tool := range tools {
			if tool.Name() == ragReadTool {
				filtered = append(filtered, tool)
			}
		}
		return filtered
	}
	if mandatoryHeaders || opaqueURLScope {
		return nil
	}
	return tools
}

func mcpTaskRemoteBlocked(m *db.MCPServer, taskID int64) bool {
	return taskID > 0 && (m.Transport == "http" || m.Transport == "sse") && !isLocalReadOnlyRAG(m)
}

// A run can outlive an administrator's change to the MCP row. Recheck the
// trusted local configuration immediately before every allowed RAG call.
type restrictedRAGTool struct {
	actool.CoreTool
	current func() bool
}

func (t *restrictedRAGTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	if t.current == nil || !t.current() {
		return actool.Errorf("MCP RAG interno alterado ou indisponível; consulta não executada"), nil
	}
	return t.CoreTool.Call(ctx, in, tc)
}
