package server

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Ambiguity gate (ouroboros take, #99): a task must name a concrete target in
// its goal or validated structured scope, and have a testable objective before
// any token is spent.
// The live failure this guards against: a benchmark task whose goal named no
// target URL passed creation silently and the planner sent every worker to an
// unrelated asset. A goal that is deliberately target-less (pure analysis over
// provided material) can opt out with the literal marker [targetless].
var (
	goalMinLen = 80

	goalTargetlessRE = regexp.MustCompile(`\[targetless\]`)
	goalURLRE        = regexp.MustCompile(`(?i)\bhttps?://\S+`)
	goalDomainRE     = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]{1,61}\.[a-z]{2,}(:[0-9]+)?(/\S*)?\b`)
	goalIPv4RE       = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}(:\d+)?\b`)
	goalLocalhostRE  = regexp.MustCompile(`(?i)\blocalhost:[0-9]+\b`)
	goalPathRE       = regexp.MustCompile(`(?i)(^|\s)/[a-z0-9_-]+(/[a-z0-9_.-]+)+`)
)

// goalGateCheck returns a descriptive error when the task is too ambiguous to
// dispatch workers against. normalizedScopeTargets must come from
// db.PrepareEngagementScope, never directly from a request body.
func goalGateCheck(goal string, normalizedScopeTargets []string) error {
	g := strings.TrimSpace(goal)
	if goalTargetlessRE.MatchString(g) {
		return nil
	}
	if utf8.RuneCountInString(g) < goalMinLen {
		return errors.New("objetivo curto demais para uma verificação testável (mínimo de 80 caracteres): descreva o que será verificado e o resultado esperado; use [targetless] apenas em análises sem alvo")
	}
	if len(normalizedScopeTargets) > 0 || goalURLRE.MatchString(g) || goalDomainRE.MatchString(g) ||
		goalIPv4RE.MatchString(g) || goalLocalhostRE.MatchString(g) || goalPathRE.MatchString(g) {
		return nil
	}
	return errors.New("o objetivo não identifica um alvo: informe URL, domínio, IP ou caminho no objetivo ou adicione um alvo em Alvos no escopo; use [targetless] apenas em análises sem alvo")
}
