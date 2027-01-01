package server

import (
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

// mcpCallCounts uses the durable tool ledger, which includes archived tasks.
// A configured server or a successful connection alone is not a tool call.
func mcpCallCounts(servers []*db.MCPServer, usage map[string]int) {
	for _, server := range servers {
		prefix := "mcp__" + server.Name + "__"
		for toolName, calls := range usage {
			if strings.HasPrefix(toolName, prefix) {
				server.CallCount += calls
			}
		}
	}
}
