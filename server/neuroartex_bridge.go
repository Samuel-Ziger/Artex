package server

import (
	"log/slog"
	"sync"

	"github.com/BaaRai/NeuroArtex/integration"
	"github.com/BaaRai/NeuroArtex/oob"
	"github.com/BaaRai/NeuroArtex/shield"
	"github.com/BaaRai/NeuroArtex/stealth"

	actool "github.com/Autumn-27/norma/tool"
)

// neuroArtexBridge holds the lazy-initialized ToolsBridge that provides extra
// tools for ARTEX workers. It is created on first use so it adds zero cost
// when NeuroArtex capabilities are not enabled.
type neuroArtexBridge struct {
	once   sync.Once
	bridge *integration.ToolsBridge
}

func (n *neuroArtexBridge) init(skillDir, c2ConfigPath string, oobStore *oob.Store) {
	n.once.Do(func() {
		oc := integration.NewOffensiveCapabilities(
			integration.DefaultConfig(), integration.NewMemoryManager(), slog.Default(),
		)
		oc.OOB = oobStore
		ec := integration.NewEnhancedCapabilities(
			shield.ShieldConfig{Enabled: true, ScanEncoded: true},
			stealth.StealthConfig{Enabled: true, ProxyRotation: true, TLSImpersonation: true, BrowserEmulation: true},
		)
		ec.SkillsDir = skillDir
		n.bridge = integration.NewToolsBridge(oc, ec, skillDir)
		if c2ConfigPath != "" {
			n.bridge.SetC2ConfigPath(c2ConfigPath)
		}
		n.bridge.EnableAll()
	})
}

// neuroArtexExtraTools returns the extra tools to inject into the ARTEX worker.
// Returns nil when capabilities are not available (safe to pass to variadic).
func (s *Server) neuroArtexExtraTools() []actool.CoreTool {
	if s.nxBridge == nil {
		return nil
	}
	var oobStore *oob.Store
	if s.m != nil && s.m.oob != nil {
		oobStore = s.m.oob.store
	}
	s.nxBridge.init(s.skillDir, s.c2ConfigPath(), oobStore)
	return s.nxBridge.bridge.ExtraTools()
}
