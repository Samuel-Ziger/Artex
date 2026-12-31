package server

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

// taskHasOpaqueURLRestriction marks task traffic whose URL rules cannot be
// enforced by an opaque TCP/TLS tool. Such tools must stay unavailable even
// when a separate, inspected HTTP client can fetch allowed paths on that host.
func taskHasOpaqueURLRestriction(pg *db.DB, taskID int64) (bool, error) {
	if pg == nil || taskID <= 0 {
		return true, errors.New("política de URL da tarefa indisponível")
	}
	global, err := pg.ListAssetInterceptRules()
	if err != nil {
		return true, err
	}
	blocks, allows, err := pg.Assets().TaskInterceptRulesSplit(taskID)
	if err != nil {
		return true, err
	}
	return opaqueURLRestrictionForRules(global, blocks, allows), nil
}

func opaqueURLRestrictionForRules(global, blocks, allows []db.AssetInterceptRule) bool {
	for _, rule := range append(append([]db.AssetInterceptRule(nil), blocks...), allows...) {
		if rule.Enabled && (rule.Kind == "exact_url" || rule.Kind == "fuzzy_url") {
			return true
		}
	}
	for _, rule := range global {
		if !rule.Enabled {
			continue
		}
		switch rule.Kind {
		case "fuzzy_url":
			// A substring rule can match any host, including an encoded spelling.
			return true
		case "exact_url":
			u, err := url.Parse(strings.TrimSpace(rule.Pattern))
			if err != nil || u.Hostname() == "" || u.User != nil {
				return true
			}
			host := u.Hostname()
			var domains, ips []string
			if ip := net.ParseIP(host); ip != nil {
				ips = []string{ip.String()}
			} else {
				domains = []string{host}
			}
			if db.EvaluateAssetGate(nil, allows, domains, ips, []string{rule.Pattern}).Allowed {
				return true
			}
		}
	}
	return false
}
