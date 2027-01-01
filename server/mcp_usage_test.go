package server

import (
	"encoding/json"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestMCPCallCountsMatchesServerBoundary(t *testing.T) {
	servers := []*db.MCPServer{{Name: "rag"}, {Name: "rag-extra"}}
	mcpCallCounts(servers, map[string]int{
		"mcp__rag__consultar_rag":    3,
		"mcp__rag__outra":            2,
		"mcp__rag-extra__consultar":  4,
		"mcp__ragged__consultar_rag": 7,
		"mcp_status":                 9,
	})
	if servers[0].CallCount != 5 || servers[1].CallCount != 4 {
		t.Fatalf("contagens por servidor: %d, %d", servers[0].CallCount, servers[1].CallCount)
	}
}

func TestMCPListShowsRealToolCalls(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)
	const name = "mcp-usage-fixture"
	serverID, err := s.m.pg.SaveMCP(&db.MCPServer{Name: name, Transport: "http", URL: "http://127.0.0.1:1/mcp", Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	tool := "mcp__" + name + "__consultar"
	t.Cleanup(func() {
		_, _ = s.m.pg.Exec(`DELETE FROM tool_usage WHERE tool_key=$1`, tool)
		_ = s.m.pg.DeleteMCP(serverID)
	})
	for i := 0; i < 2; i++ {
		if err := s.m.pg.InsertToolUsage(&db.ToolUsage{ToolKey: tool, AgentKey: "pesquisa_interna"}); err != nil {
			t.Fatal(err)
		}
	}
	response := request("GET", "/api/mcp", "")
	if response.Code != 200 {
		t.Fatalf("GET /api/mcp: %d %s", response.Code, response.Body.String())
	}
	var body struct {
		Servers []db.MCPServer `json:"servers"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, row := range body.Servers {
		if row.ID == serverID {
			if row.CallCount != 2 {
				t.Fatalf("calls for %s = %d, want 2", name, row.CallCount)
			}
			return
		}
	}
	t.Fatal("test MCP server missing from list")
}
