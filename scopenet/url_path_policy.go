package scopenet

import (
	"errors"
	"net/url"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

// checkInspectedURLBlocks applies URL block rules only to a trusted HTTP
// request whose full URL is visible. Opaque CONNECT keeps its broader denial.
func checkInspectedURLBlocks(rules []db.AssetInterceptRule, u *url.URL) error {
	var urlRules []db.AssetInterceptRule
	for _, rule := range rules {
		if rule.Enabled && (rule.Kind == "exact_url" || rule.Kind == "fuzzy_url") {
			urlRules = append(urlRules, rule)
		}
	}
	if len(urlRules) == 0 {
		return nil
	}
	actual, err := unambiguousURLPath(u)
	if err != nil {
		return err
	}
	host := db.CanonicalInterceptDomain(u.Hostname())
	if host == "" {
		return errors.New("host inválido para política de caminho")
	}
	query := strings.ToLower(u.RawQuery)
	for _, rule := range urlRules {
		pattern := strings.TrimSpace(rule.Pattern)
		switch rule.Kind {
		case "exact_url":
			blocked, err := url.Parse(pattern)
			if err != nil || blocked.Hostname() == "" || blocked.User != nil || blocked.Fragment != "" ||
				(blocked.Scheme != "http" && blocked.Scheme != "https") {
				return errors.New("regra URL inválida; acesso negado")
			}
			if strings.HasSuffix(blocked.Path, "/*") {
				blocked.Path = strings.TrimSuffix(blocked.Path, "/*")
				blocked.RawPath = ""
			}
			blockedPath, err := unambiguousURLPath(blocked)
			if err != nil {
				return errors.New("regra URL ambígua; acesso negado")
			}
			if db.CanonicalInterceptDomain(blocked.Hostname()) == host &&
				(pathPrefixAtStart(actual, blockedPath) || strings.Contains(query, strings.TrimSuffix(blockedPath, "/"))) {
				return errors.New("caminho excluído do escopo")
			}
		case "fuzzy_url":
			if strings.HasSuffix(pattern, "/*") {
				pattern = strings.TrimSuffix(pattern, "/*")
			}
			needle, err := unambiguousPath(pattern)
			if err != nil {
				return errors.New("regra URL sem caminho seguro; acesso negado")
			}
			if pathPrefixAnywhere(actual, needle) || strings.Contains(query, strings.ToLower(needle)) {
				return errors.New("caminho excluído do escopo")
			}
		}
	}
	return nil
}

func unambiguousURLPath(u *url.URL) (string, error) {
	if u == nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.RawPath != "" ||
		strings.ContainsAny(u.RawQuery, "%\\\r\n\t") {
		return "", errors.New("URL ambígua para política de caminho")
	}
	return unambiguousPath(u.EscapedPath())
}

func unambiguousPath(p string) (string, error) {
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "%\\;?\x00\r\n\t") || strings.Contains(p, "//") {
		return "", errors.New("caminho ambíguo para política de escopo")
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return "", errors.New("caminho com segmento relativo")
		}
	}
	return strings.ToLower(p), nil
}

func pathPrefixAtStart(actual, pattern string) bool {
	pattern = strings.TrimSuffix(pattern, "/")
	if pattern == "" {
		return true
	}
	return actual == pattern || strings.HasPrefix(actual, pattern+"/")
}

func pathPrefixAnywhere(actual, pattern string) bool {
	pattern = strings.TrimSuffix(pattern, "/")
	if pattern == "" {
		return true
	}
	for offset := 0; offset < len(actual); {
		i := strings.Index(actual[offset:], pattern)
		if i < 0 {
			return false
		}
		i += offset
		end := i + len(pattern)
		if end == len(actual) || actual[end] == '/' {
			return true
		}
		offset = i + 1
	}
	return false
}

func withoutURLRules(rules []db.AssetInterceptRule) []db.AssetInterceptRule {
	out := make([]db.AssetInterceptRule, 0, len(rules))
	for _, rule := range rules {
		if rule.Kind != "exact_url" && rule.Kind != "fuzzy_url" {
			out = append(out, rule)
		}
	}
	return out
}
