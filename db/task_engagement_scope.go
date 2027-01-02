package db

import (
	"database/sql"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

const MaxEngagementTargets = 500

// EngagementScope is validated before task creation and committed with the task.
// Each target also becomes an allow rule; excluded targets become block rules.
type EngagementScope struct {
	Scopes []TaskScope
	Rules  []TaskInterceptRuleInput
	In     []string
	Out    []string
}

func PrepareEngagementScope(targets, excluded []string) (EngagementScope, error) {
	var result EngagementScope
	if len(targets) > MaxEngagementTargets || len(excluded) > MaxEngagementTargets {
		return result, fmt.Errorf("use no máximo %d alvos em cada lista", MaxEngagementTargets)
	}
	seen := map[string]bool{}
	totalBytes := 0
	for _, group := range []struct {
		lines  []string
		action string
		label  string
	}{{targets, "allow", "alvo"}, {excluded, "block", "exclusão"}} {
		for _, line := range group.lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if len(line) > 2048 {
				return result, fmt.Errorf("%s muito longo", group.label)
			}
			totalBytes += len(line)
			if totalBytes > 32768 {
				return result, fmt.Errorf("as listas de escopo devem ter no máximo 32 KiB no total")
			}
			scope, rule, normalized, err := parseEngagementTarget(line)
			if err != nil {
				return result, fmt.Errorf("%s %q inválido: %w", group.label, line, err)
			}
			key := group.action + ":" + rule.Kind + ":" + rule.Pattern
			if seen[key] {
				continue
			}
			seen[key] = true
			rule.Action = group.action
			rule.Note = "Definido no escopo da tarefa"
			result.Rules = append(result.Rules, rule)
			if group.action == "allow" {
				scope.Source = "manual"
				scope.Reason = "Alvo informado na criação da tarefa"
				scope.ApprovedByOperator = true
				result.Scopes = append(result.Scopes, scope)
				result.In = append(result.In, normalized)
			} else {
				result.Out = append(result.Out, normalized)
			}
		}
	}
	return result, nil
}

func parseEngagementTarget(raw string) (TaskScope, TaskInterceptRuleInput, string, error) {
	var scope TaskScope
	rule := TaskInterceptRuleInput{Enabled: true}
	// Host-only matching cannot preserve URL paths. Treating a path exclusion as
	// an entire-host block (or a path allow as an entire-host grant) silently
	// changes the program's scope, so reject it until URL path policy exists.
	if net.ParseIP(raw) == nil {
		if _, err := netip.ParsePrefix(raw); err != nil {
			candidate := raw
			if !strings.Contains(candidate, "://") {
				candidate = "https://" + candidate
			}
			u, err := url.Parse(candidate)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return scope, rule, "", fmt.Errorf("use URL HTTP(S), domínio, IP ou CIDR")
			}
			if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
				return scope, rule, "", fmt.Errorf("escopo por caminho, consulta ou fragmento de URL ainda não é suportado")
			}
			if u.Port() != "" {
				return scope, rule, "", fmt.Errorf("escopo por porta de URL ainda não é suportado")
			}
		}
	}
	wildcard := strings.HasPrefix(raw, "*.")
	value := raw
	if wildcard {
		value = strings.TrimPrefix(raw, "*.")
	}
	parsed, err := ParseScopeLine(value)
	if err != nil {
		return scope, rule, "", err
	}
	if wildcard && parsed.Kind != "domain" {
		return scope, rule, "", fmt.Errorf("curinga permitido apenas em domínios")
	}
	switch parsed.Kind {
	case "domain":
		host, _, err := scopeHostname(value)
		if err != nil {
			return scope, rule, "", err
		}
		root, isApex := RootDomain(host)
		if wildcard {
			scope.Kind, scope.Domain = "root_domain", root
			rule.Kind, rule.Pattern = "domain_suffix", host
			return scope, rule, "*." + host, nil
		}
		if isApex {
			scope.Kind = "root_domain"
		} else {
			scope.Kind = "subdomain"
		}
		scope.Domain = host
		rule.Kind, rule.Pattern = "exact_domain", host
		return scope, rule, host, nil
	case "ip":
		scope.Kind, scope.Net = "ip", parsed.Net
		ip, _, _ := net.ParseCIDR(parsed.Net)
		rule.Kind, rule.Pattern = "exact_ip", ip.String()
		return scope, rule, ip.String(), nil
	case "cidr":
		scope.Kind, scope.Net = "cidr", parsed.Net
		rule.Kind, rule.Pattern = "cidr", parsed.Net
		return scope, rule, parsed.Net, nil
	default:
		return scope, rule, "", fmt.Errorf("use domínio, URL, IP ou CIDR")
	}
}

// ExpandApexTargetsForSubdomains rewrites each bare apex-domain target (e.g.
// "example.com") to its subdomain-inclusive form ("*.example.com"), so the
// engagement allow rule becomes domain_suffix (host + all subdomains) instead of
// exact_domain (only the exact host). Targets that are already wildcards,
// subdomains, IPs, CIDRs or unparseable are returned unchanged — a wildcard is
// only valid on a registrable apex. Used when the operator opts OUT of "domain
// only" at task creation; the default (domain only) leaves apex targets exact,
// preserving current behavior.
func ExpandApexTargetsForSubdomains(targets []string) []string {
	out := make([]string, len(targets))
	for i, raw := range targets {
		out[i] = raw
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "*.") {
			continue
		}
		scope, rule, _, err := parseEngagementTarget(line)
		if err != nil {
			continue
		}
		if scope.Kind == "root_domain" && rule.Kind == "exact_domain" && scope.Domain != "" {
			out[i] = "*." + scope.Domain
		}
	}
	return out
}

func insertTaskInitialScopes(d *DB, tx *sql.Tx, taskID int64, scopes []TaskScope) error {
	if len(scopes) == 0 {
		return nil
	}
	if err := lockCompanyScopeMutation(tx); err != nil {
		return err
	}
	store := &AssetStore{db: d, company: d.Companies(), tx: tx}
	for _, scope := range scopes {
		scope.TaskID = taskID
		if err := store.upsertTaskScope(scope); err != nil {
			return err
		}
		var assetID int64
		var err error
		switch scope.Kind {
		case "root_domain":
			assetID, err = store.UpsertRootDomain(UpsertRootDomainReq{Domain: scope.Domain, TaskID: taskID})
		case "subdomain":
			assetID, err = store.UpsertSubdomain(UpsertSubdomainReq{Domain: scope.Domain, TaskID: taskID})
		case "ip":
			ip, _, _ := net.ParseCIDR(scope.Net)
			assetID, err = store.UpsertIP(UpsertIPReq{IP: ip.String(), TaskID: taskID})
		}
		if err != nil {
			return err
		}
		if assetID > 0 {
			if err := store.SetTaskAssetSource(taskID, assetID, "manual", scope.Reason, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
