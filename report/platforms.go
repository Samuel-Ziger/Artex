package report

// Per-platform bug-bounty report serialization. Given one internal finding
// (db.DBFinding, the same row the Markdown/CSV exports render), PlatformReport
// shapes it for HackerOne, Bugcrowd or Intigriti: the discrete form fields each
// platform asks for plus an assembled Markdown body, with the submission's
// weakness taxonomy and severity tier derived from the finding.
//
// Every attacker-influenced string (the finding's name, summary, reporter-written
// report, evidence/PoC, vulnclass and the target URL — all ultimately derived from
// what a target returned) is routed through this package's existing injection-safe
// helpers: fencedBlock for code/payloads (it widens the fence past any backtick run
// inside, so captured output cannot close the block early), and
// escapeHeadingMarkers / headingName for anything placed in or next to a heading
// (so a crafted name cannot add a real heading to the report). Raw finding text is
// never interpolated into a heading or an unfenced block.

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/BaaRai/NeuroArtex/cvss"
	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/knowledge"
)

// Platform is a bug-bounty platform whose submission form shapes a finding
// differently (weakness taxonomy, severity tiers, required sections).
type Platform string

const (
	HackerOne Platform = "hackerone"
	Bugcrowd  Platform = "bugcrowd"
	Intigriti Platform = "intigriti"
)

// ParsePlatform maps a programimport "platform" enum value (see
// programimport.go: one of "intigriti","hackerone","bugcrowd","yeswehack",
// "other","") to a Platform. It returns ok=true only for the three platforms
// this package can shape a report for; "yeswehack", "other", "" and anything
// unknown return ok=false so the caller falls back to the generic report
// renderer (report.Markdown / report.FindingsMarkdown).
func ParsePlatform(s string) (Platform, bool) {
	switch Platform(strings.ToLower(strings.TrimSpace(s))) {
	case HackerOne:
		return HackerOne, true
	case Bugcrowd:
		return Bugcrowd, true
	case Intigriti:
		return Intigriti, true
	default:
		return "", false
	}
}

// Valid reports whether p is one of the platforms this package serializes for.
func (p Platform) Valid() bool {
	switch p {
	case HackerOne, Bugcrowd, Intigriti:
		return true
	}
	return false
}

// PlatformDoc is a finding shaped for one platform: the discrete form fields the
// platform asks for, the assembled Markdown body, and any non-fatal warnings the
// caller should surface (unmapped taxonomy, missing/invalid CVSS, a finding the
// caller asked to suppress). Which discrete fields are populated depends on
// Platform; an empty field means "not part of that platform's schema" — see each
// serializer. The field comments name the platform's own label for the field.
type PlatformDoc struct {
	Platform Platform

	Title      string // HackerOne Title · Bugcrowd Summary/Title · Intigriti Submission title
	Asset      string // HackerOne Asset · Bugcrowd Target · Intigriti Asset (scope identifier)
	Endpoint   string // Intigriti Endpoint: "METHOD URL" of the primary evidence exchange
	Weakness   string // HackerOne Weakness · Intigriti Vulnerability type (CWE name, or free-text vulnclass on fallback)
	CWE        string // canonical CWE id ("CWE-89") when known, else ""
	Severity   string // platform severity label: HackerOne band · Intigriti tier · Bugcrowd P-rating
	CVSSVector string // the finding's CVSS v3.1 vector when it carried a valid one, else ""

	// TechnicalSeverity is Bugcrowd's field: the VRT path when the CWE is mapped,
	// else the CVSS-derived P-rating. (A VRT path encodes both class and baseline
	// priority.) Empty for the other platforms.
	TechnicalSeverity string

	// IPUsed is Intigriti's "IP used" field. A finding does not record the tester's
	// source IP, so this is left empty for the operator to fill in.
	IPUsed string

	// Body. HackerOne and Bugcrowd assemble every section into Markdown. Intigriti
	// keeps Reproduction/PoC in Markdown and Impact + RecommendedSolution as
	// separate fields, because its form has distinct inputs for them.
	Markdown            string
	Impact              string
	RecommendedSolution string

	Warnings []string
}

// taxonomyEntry is the per-platform label set for one weakness class.
type taxonomyEntry struct {
	HackerOneWeakness string // HackerOne's weakness name (≈ the CWE name)
	BugcrowdVRT       string // a Bugcrowd VRT path; best-effort (see the map comment)
	IntigritiType     string // Intigriti's own vulnerability-type label
}

// platformTaxonomy maps a canonical CWE id — as knowledge.CanonicalCWE yields it,
// e.g. "CWE-89" — to each platform's label for that weakness class.
//
// PRAGMATIC SUBSET, NOT A COMPLETE TAXONOMY. This is a hand-curated starter set
// covering the common bug-bounty classes. The Bugcrowd VRT paths were aligned to the
// authoritative Vulnerability Rating Taxonomy (release 2026-07-08): each is the
// dot-joined parent.child path of a real VRT node. Two classes have no dedicated VRT
// entry — insecure deserialization (CWE-502) and business-logic flaws (CWE-840) — so
// they map to the nearest valid VRT category. Importing the full VRT and Intigriti's
// published type list, and tracking VRT releases, is roadmap. Several
// listed classes are reached only through the free-text fallback in
// classifyFinding rather than this map:
//   - reflected / stored / DOM XSS all share CWE-79, so they collapse to one entry
//     here (the variant is not recoverable from the CWE alone);
//   - subdomain takeover has no stable MITRE CWE, so it flows through the fallback;
//   - generic business-logic flaws map to CWE-840, which is not in the embedded
//     MITRE pack, so CanonicalCWE never returns it; aliasCWE maps the free-text
//     "business logic" to CWE-840 so this curated entry is still reached.
//
// Extend this map as coverage grows; classifyFinding degrades safely for any CWE
// not present here.
var platformTaxonomy = map[string]taxonomyEntry{
	"CWE-89":   {"SQL Injection", "server_side_injection.sql_injection", "SQL Injection"},
	"CWE-79":   {"Cross-site Scripting (XSS)", "cross_site_scripting_xss", "Cross-site Scripting (XSS)"},
	"CWE-639":  {"Insecure Direct Object Reference (IDOR)", "broken_access_control.idor", "Insecure Direct Object Reference (IDOR)"},
	"CWE-284":  {"Improper Access Control - Generic", "broken_access_control", "Broken Access Control"},
	"CWE-918":  {"Server-Side Request Forgery (SSRF)", "server_security_misconfiguration.server_side_request_forgery_ssrf", "Server-Side Request Forgery (SSRF)"},
	"CWE-77":   {"Command Injection - Generic", "insecure_os_firmware.command_injection", "OS Command Injection"},
	"CWE-78":   {"OS Command Injection", "insecure_os_firmware.command_injection", "OS Command Injection"},
	"CWE-94":   {"Code Injection", "server_side_injection.remote_code_execution_rce", "Remote Code Execution (RCE)"},
	"CWE-287":  {"Improper Authentication - Generic", "broken_authentication_and_session_management.authentication_bypass", "Authentication Bypass"},
	"CWE-352":  {"Cross-Site Request Forgery (CSRF)", "cross_site_request_forgery_csrf", "Cross-Site Request Forgery (CSRF)"},
	"CWE-22":   {"Path Traversal", "server_security_misconfiguration.path_traversal", "Path Traversal"},
	"CWE-611":  {"XML External Entities (XXE)", "server_side_injection.xml_external_entity_injection_xxe", "XML External Entity Injection (XXE)"},
	"CWE-601":  {"Open Redirect", "unvalidated_redirects_and_forwards.open_redirect", "Open Redirect"},
	"CWE-200":  {"Information Disclosure", "sensitive_data_exposure", "Sensitive Data Exposure"},
	"CWE-502":  {"Deserialization of Untrusted Data", "server_side_injection", "Insecure Deserialization"},
	"CWE-1336": {"Server-Side Template Injection (SSTI)", "server_side_injection.ssti", "Server-Side Template Injection (SSTI)"},
	"CWE-942":  {"Permissive Cross-domain Policy with Untrusted Domains (CORS)", "server_security_misconfiguration.unsafe_cross_origin_resource_sharing", "CORS Misconfiguration"},
	"CWE-1021": {"UI Redressing (Clickjacking)", "server_security_misconfiguration.clickjacking", "Clickjacking"},
	"CWE-345":  {"Insufficient Verification of Data Authenticity (JWT/OAuth)", "broken_authentication_and_session_management.authentication_bypass", "JSON Web Token (JWT) / OAuth Issues"},
	"CWE-840":  {"Business Logic Errors", "broken_access_control", "Business Logic Errors / Flaws"},
}

// aliasCWE maps a free-text or slug vulnclass to a canonical CWE id that
// platformTaxonomy covers. In practice findings store values like "sqli", "XSS",
// "IDOR", "SSRF" or "path traversal" rather than a literal "CWE-NN", so
// knowledge.CanonicalCWE (which only recognises an explicit "CWE-NN") returns ""
// for them; without this alias the curated taxonomy would essentially never fire
// and every report would fall back with a manual-review note. It is conservative:
// unrecognised text returns "", and the caller then uses the safe free-text
// fallback. Checks are ordered most-specific first (OS command injection before
// generic command injection; IDOR before broad access control).
func aliasCWE(vulnClass string) string {
	rep := strings.NewReplacer("-", " ", "_", " ", "/", " ", ".", " ", ",", " ")
	s := " " + strings.Join(strings.Fields(rep.Replace(strings.ToLower(vulnClass))), " ") + " "
	has := func(subs ...string) bool {
		for _, sub := range subs {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}
	switch {
	case has(" ssti ", "template injection"):
		return "CWE-1336"
	case has(" xxe ", "xml external entity"):
		return "CWE-611"
	case has(" ssrf ", "server side request forgery"):
		return "CWE-918"
	case has(" sqli ", "sql injection"):
		return "CWE-89"
	case has(" xss ", "cross site scripting"):
		return "CWE-79"
	case has(" idor ", " bola ", "insecure direct object", "broken object level"):
		return "CWE-639"
	case has(" csrf ", " xsrf ", "cross site request forgery"):
		return "CWE-352"
	case has("os command injection", "operating system command"):
		return "CWE-78"
	case has("command injection", "shell injection"):
		return "CWE-77"
	case has(" rce ", "remote code execution", "code injection", "arbitrary code"):
		return "CWE-94"
	case has("path traversal", "directory traversal", " lfi ", "local file inclusion", "arbitrary file read", "file read"):
		return "CWE-22"
	case has("open redirect", "unvalidated redirect"):
		return "CWE-601"
	case has("insecure deserial", "deserialization"):
		return "CWE-502"
	case has(" cors ", "cross origin resource sharing"):
		return "CWE-942"
	case has("clickjack", "ui redress"):
		return "CWE-1021"
	case has(" jwt ", " oauth ", "json web token"):
		return "CWE-345"
	case has("authentication bypass", "auth bypass", "broken authentication"):
		return "CWE-287"
	case has("broken access control", "access control", "privilege escalation", "missing authorization", "improper authorization", "missing function level"):
		return "CWE-284"
	case has("sensitive data", "information disclosure", "info disclosure", "information leak", "info leak", "data exposure", "data leak", "sensitive information"):
		return "CWE-200"
	case has("business logic", "logic flaw", "logic error"):
		return "CWE-840"
	}
	return ""
}

// classifyFinding resolves a finding to its per-platform taxonomy labels. It maps
// the finding's vulnclass to a canonical CWE via the one existing taxonomy
// primitive (knowledge.CanonicalCWE, which recognises only an explicit "CWE-NN"
// vulnclass that is present in the embedded MITRE pack — it never guesses a CWE
// from free text). A mapped, curated CWE wins. Otherwise it falls back to the
// finding's free-text vulnclass as the label for every platform — never an empty
// required field — and returns a warning plus reviewNote=true so the serializer
// prints a visible "classification needs manual review" note in the body.
func classifyFinding(f *db.DBFinding) (entry taxonomyEntry, cwe, warning string, reviewNote bool) {
	cwe = knowledge.CanonicalCWE(f.VulnClass)
	if cwe == "" {
		// The common case: a finding stores a free-text / slug vulnclass ("sqli",
		// "XSS", "IDOR"), not a literal "CWE-NN", so CanonicalCWE returns "". Map it
		// to a canonical CWE that platformTaxonomy covers.
		cwe = aliasCWE(f.VulnClass)
	}
	if cwe != "" {
		if e, ok := platformTaxonomy[cwe]; ok {
			return e, cwe, "", false
		}
	}
	label := cleanField(f.VulnClass)
	if label == "" {
		label = "Unclassified"
	}
	// "other" is Bugcrowd's catch-all VRT bucket; HackerOne and Intigriti accept a
	// free-text weakness label.
	fallback := taxonomyEntry{HackerOneWeakness: label, BugcrowdVRT: "other", IntigritiType: label}
	if cwe != "" {
		warning = fmt.Sprintf("CWE %s is not in the curated platform taxonomy; used the finding's vulnclass %q — classification needs manual review", cwe, label)
	} else {
		warning = fmt.Sprintf("no canonical CWE for vulnclass %q — classification needs manual review", label)
	}
	return fallback, cwe, warning, true
}

// ---- severity banding -------------------------------------------------------

// hackerOneBand maps a CVSS v3.1 base score to HackerOne's severity, which uses
// the FIRST qualitative bands (None / Low / Medium / High / Critical) — the same
// bands cvss.RatingForScore computes, just title-cased.
func hackerOneBand(score float64) string {
	switch cvss.RatingForScore(score) {
	case "critical":
		return "Critical"
	case "high":
		return "High"
	case "medium":
		return "Medium"
	case "low":
		return "Low"
	default:
		return "None"
	}
}

// intigritiBand maps a score to Intigriti's tiers, which split the top band into
// Critical (9.0-9.4) and Exceptional (9.5-10.0) above None/Informative.
func intigritiBand(score float64) string {
	switch {
	case score <= 0:
		return "Informative"
	case score < 4.0:
		return "Low"
	case score < 7.0:
		return "Medium"
	case score < 9.0:
		return "High"
	case score < 9.5:
		return "Critical"
	default:
		return "Exceptional"
	}
}

// bugcrowdBand maps a score to Bugcrowd's baseline technical-severity P-rating.
func bugcrowdBand(score float64) string {
	switch {
	case score <= 0:
		return "P5"
	case score < 4.0:
		return "P4"
	case score < 7.0:
		return "P3"
	case score < 9.0:
		return "P2"
	default:
		return "P1"
	}
}

func bandForScore(score float64, p Platform) string {
	switch p {
	case Intigriti:
		return intigritiBand(score)
	case Bugcrowd:
		return bugcrowdBand(score)
	default:
		return hackerOneBand(score)
	}
}

// bandForStoredSeverity maps the finding's stored (normalized) severity string to
// a platform label when there is no usable CVSS vector. Intigriti cannot tell
// Critical from Exceptional without a score, so stored "critical" maps to Critical.
func bandForStoredSeverity(norm string, p Platform) string {
	switch p {
	case Bugcrowd:
		switch norm {
		case db.SeverityCritical:
			return "P1"
		case db.SeverityHigh:
			return "P2"
		case db.SeverityMedium:
			return "P3"
		case db.SeverityLow:
			return "P4"
		default:
			return "P5"
		}
	case Intigriti:
		switch norm {
		case db.SeverityCritical:
			return "Critical"
		case db.SeverityHigh:
			return "High"
		case db.SeverityMedium:
			return "Medium"
		case db.SeverityLow:
			return "Low"
		default:
			return "Informative"
		}
	default: // HackerOne
		switch norm {
		case db.SeverityCritical:
			return "Critical"
		case db.SeverityHigh:
			return "High"
		case db.SeverityMedium:
			return "Medium"
		case db.SeverityLow:
			return "Low"
		default:
			return "None"
		}
	}
}

// platformSeverity derives the platform severity label from the finding's CVSS
// vector. With no valid vector it degrades to a label mapped from the finding's
// stored severity string and returns a warning, so a missing or malformed vector
// never panics and never silently reads as the lowest band.
func platformSeverity(f *db.DBFinding, p Platform) (label, vector, warning string) {
	if v, err := cvss.Parse(f.CVSSVector); f.CVSSVector != "" && err == nil {
		return bandForScore(v.Score(), p), v.String(), ""
	}
	norm := db.NormalizeSeverity(f.Severity)
	label = bandForStoredSeverity(norm, p)
	if strings.TrimSpace(f.CVSSVector) == "" {
		warning = fmt.Sprintf("no CVSS vector; %s severity %q derived from the finding's stored severity %q", p, label, nz(norm, "unrated"))
	} else {
		warning = fmt.Sprintf("CVSS vector %q did not parse; %s severity %q derived from the finding's stored severity %q", f.CVSSVector, p, label, nz(norm, "unrated"))
	}
	return label, "", warning
}

// ---- sanitization / field helpers -------------------------------------------

// cleanField makes an attacker-influenced value safe for a single-line discrete
// field: collapse all whitespace (so it cannot span into a heading), keep only
// valid UTF-8, and neutralize backticks the way findingTrafficMarkdown does.
func cleanField(s string) string {
	s = oneLine(strings.ToValidUTF8(s, "\uFFFD"))
	return strings.ReplaceAll(s, "`", "%60")
}

// sanitizeProse neutralizes heading/quote injection in free text placed as a
// paragraph under a fixed section heading, returning placeholder when empty so a
// required section never renders blank.
func sanitizeProse(s, placeholder string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, "\uFFFD"))
	if s == "" {
		return placeholder
	}
	// Close any code fence the text left open (an attacker-influenced summary ending
	// in ``` would otherwise swallow the fixed sections that follow it) as well as
	// neutralizing heading/quote markers.
	return closeOpenFence(escapeHeadingMarkers(s))
}

// reproductionBody renders the reporter-written detailed report nested one level
// below a level-2 section heading (reindentMarkdownHeadings shifts the shallowest
// heading to depth 3, using a CommonMark parser so '#' inside code is left alone),
// with any author-left open top-level code fence closed so it cannot swallow the
// following sections. An empty report yields a placeholder.
func reproductionBody(f *db.DBFinding) string {
	body := reportBody(f.Report, findingTitle(f), db.NormalizeSeverity(f.Severity), f.Severity)
	body = strings.TrimSpace(strings.ToValidUTF8(body, "\uFFFD"))
	if body == "" {
		return "_No reproduction write-up was recorded with this finding._"
	}
	return closeOpenFence(reindentMarkdownHeadings(body, 3))
}

// closeOpenFence appends a matching delimiter when s ends with an open top-level
// code fence, reusing the report package's own unclosedFence detector.
func closeOpenFence(s string) string {
	if fence := unclosedFence(s); fence != "" {
		return s + "\n" + fence
	}
	return s
}

// evidenceBlock wraps the finding's raw evidence/PoC in an injection-safe code
// fence (fencedBlock widens the fence past any backtick run inside), or returns ""
// when there is no evidence. The trailing newline fencedBlock adds is trimmed; the
// section writer controls spacing.
func evidenceBlock(f *db.DBFinding) string {
	ev := strings.TrimSpace(strings.ToValidUTF8(f.Evidence, "\uFFFD"))
	if ev == "" {
		return ""
	}
	return strings.TrimRight(fencedBlock(ev), "\n")
}

// impactNarrative derives an Impact statement from the CVSS vector's impact
// metrics, or from the platform severity label when there is no vector. It embeds
// no raw finding text (only the derived label and the canonical vector string), so
// it needs no escaping.
func impactNarrative(f *db.DBFinding, label string) string {
	if v, err := cvss.Parse(f.CVSSVector); f.CVSSVector != "" && err == nil {
		return fmt.Sprintf(
			"Assessed severity: **%s** (CVSS v3.1 base score %.1f, `%s`). Impact on confidentiality: %s; integrity: %s; availability: %s.",
			label, v.Score(), v.String(), ciaWord(v.C), ciaWord(v.I), ciaWord(v.A),
		)
	}
	return fmt.Sprintf("Assessed severity: **%s** (no CVSS vector was recorded for this finding).", label)
}

func ciaWord(metric string) string {
	switch metric {
	case "H":
		return "high"
	case "L":
		return "low"
	default:
		return "none"
	}
}

// primaryExchange returns the method and URL of the first traffic binding that
// carries a URL, used to derive the Asset and Endpoint fields.
func primaryExchange(f *db.DBFinding) (method, rawURL string) {
	for _, b := range f.TrafficBindings {
		if strings.TrimSpace(b.Snapshot.URL) != "" {
			return b.Snapshot.Method, b.Snapshot.URL
		}
	}
	return "", ""
}

// assetLabel derives a human-readable target: the host of the primary evidence
// URL, else the raw URL, else the finding's asset ids, else a placeholder so the
// field is never empty.
func assetLabel(f *db.DBFinding) string {
	if _, rawURL := primaryExchange(f); rawURL != "" {
		if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && u.Host != "" {
			return cleanField(u.Host)
		}
		return cleanField(rawURL)
	}
	if len(f.AssetIDs) > 0 {
		ids := make([]string, 0, len(f.AssetIDs))
		for _, id := range f.AssetIDs {
			ids = append(ids, fmt.Sprintf("#%d", id))
		}
		return "asset " + strings.Join(ids, ", ")
	}
	return "(asset not specified)"
}

// endpointLabel derives Intigriti's "METHOD URL" endpoint from the primary
// evidence exchange, or a placeholder when none was bound.
func endpointLabel(f *db.DBFinding) string {
	method, rawURL := primaryExchange(f)
	if rawURL == "" {
		return "(endpoint not recorded)"
	}
	if method = strings.TrimSpace(method); method != "" {
		return cleanField(method + " " + rawURL)
	}
	return cleanField(rawURL)
}

// ---- assembly helpers -------------------------------------------------------

// manualReviewNote is the visible, safe (package-authored) blockquote prepended
// to a report whose weakness class could not be mapped to the platform taxonomy.
const manualReviewNote = "> **Classification needs manual review** — this finding's weakness class could not be mapped to the platform's taxonomy; the fields below fall back to the reporter's free-text vulnclass.\n\n"

// writeSection appends a fixed (package-authored) heading and an already-sanitized
// body. The heading text is a constant, never finding-derived.
func writeSection(b *strings.Builder, heading, body string) {
	b.WriteString(heading)
	b.WriteString("\n\n")
	b.WriteString(strings.TrimRight(body, "\n"))
	b.WriteString("\n\n")
}

// ---- top-level API ----------------------------------------------------------

// ShouldSuppressFinding reports whether a finding is triaged as a non-issue and so
// should not be submitted to a program: either a goal-invalidating triage status
// (false positive, duplicate, ignored — via db.FindingStatusInvalidatesGoal, the
// single source of truth the goal logic uses) or a verification status of false
// positive. The CALLER filters with this before calling PlatformReport, so
// suppression is applied consistently across platforms and never hidden inside a
// serializer.
func ShouldSuppressFinding(f *db.DBFinding) bool {
	if f == nil {
		return false
	}
	if db.FindingStatusInvalidatesGoal(f.Status) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(f.VerificationStatus), db.VerificationFalsePositive)
}

// PlatformReport shapes one finding for the given platform. It returns an error
// only for a nil finding or an unknown platform; every other degradation (unmapped
// taxonomy, missing/invalid CVSS) is reported through PlatformDoc.Warnings with a
// best-effort document still produced.
//
// suppressFP does NOT drop the finding here — the caller filters with
// ShouldSuppressFinding so suppression stays consistent. When suppressFP is set and
// the finding would be suppressed, PlatformReport still renders it but adds a
// warning telling the caller to filter it out.
func PlatformReport(f *db.DBFinding, p Platform, suppressFP bool) (PlatformDoc, error) {
	if f == nil {
		return PlatformDoc{Platform: p}, fmt.Errorf("report: PlatformReport got a nil finding")
	}
	if !p.Valid() {
		return PlatformDoc{Platform: p}, fmt.Errorf("report: unknown platform %q (use ParsePlatform; yeswehack/other fall back to the generic report)", string(p))
	}

	entry, cwe, classWarn, reviewNote := classifyFinding(f)
	label, vector, sevWarn := platformSeverity(f, p)

	var doc PlatformDoc
	switch p {
	case HackerOne:
		doc = hackerOneDoc(f, entry, cwe, label, vector, reviewNote)
	case Bugcrowd:
		doc = bugcrowdDoc(f, entry, cwe, label, vector, reviewNote)
	case Intigriti:
		doc = intigritiDoc(f, entry, cwe, label, vector, reviewNote)
	}
	doc.Platform = p

	if classWarn != "" {
		doc.Warnings = append(doc.Warnings, classWarn)
	}
	if sevWarn != "" {
		doc.Warnings = append(doc.Warnings, sevWarn)
	}
	if suppressFP && ShouldSuppressFinding(f) {
		doc.Warnings = append(doc.Warnings, "finding is triaged as a non-issue (false positive / duplicate / ignored); suppressFP was requested — filter it out with ShouldSuppressFinding before submitting")
	}
	return doc, nil
}

// ---- HackerOne --------------------------------------------------------------

// hackerOneDoc renders one Markdown body — Summary, numbered-intent Steps to
// Reproduce (the reporter's detailed report plus a fenced Evidence block), Impact,
// and an optional Remediation — and the discrete fields {Title, Asset, Weakness,
// Severity}. A finding carries no dedicated remediation field, so the optional
// Remediation section is omitted rather than invented.
func hackerOneDoc(f *db.DBFinding, entry taxonomyEntry, cwe, label, vector string, reviewNote bool) PlatformDoc {
	var b strings.Builder
	if reviewNote {
		b.WriteString(manualReviewNote)
	}
	writeSection(&b, "## Summary", sanitizeProse(f.Summary, "_No summary was recorded for this finding._"))

	steps := reproductionBody(f)
	if ev := evidenceBlock(f); ev != "" {
		steps += "\n\n**Evidence**\n\n" + ev
	}
	writeSection(&b, "## Steps to Reproduce", steps)
	writeSection(&b, "## Impact", impactNarrative(f, label))

	return PlatformDoc{
		Title:      headingName(findingTitle(f)),
		Asset:      assetLabel(f),
		Weakness:   entry.HackerOneWeakness,
		CWE:        cwe,
		Severity:   label,
		CVSSVector: vector,
		Markdown:   strings.TrimRight(b.String(), "\n") + "\n",
	}
}

// ---- Bugcrowd ---------------------------------------------------------------

const bugcrowdMaxChars = 25000

// truncMarker is the visible marker left where Bugcrowd content was cut.
const truncMarker = "\n\n[...truncated...]"

// truncSlack is reserved when sizing an in-place truncation so the appended marker
// and any fence closer still fit under the cap.
const truncSlack = 48

// bugcrowdSummaryCap bounds the attacker-influenced summary that the fixed,
// non-truncatable Overview section carries, so a huge summary alone cannot blow the
// character cap and force a hard cut that drops the later required section headings.
const bugcrowdSummaryCap = 8000

// bcSection is one Bugcrowd section; truncatable marks the lower-priority sections
// (raw evidence, then the walkthrough) that may be shortened to honor the cap.
type bcSection struct {
	heading     string
	body        string
	truncatable bool
}

func joinBugcrowd(sections *[4]bcSection) string {
	var b strings.Builder
	for _, s := range sections {
		b.WriteString(s.heading)
		b.WriteString("\n\n")
		b.WriteString(strings.TrimRight(s.body, "\n"))
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// bugcrowdDoc renders the four fixed sections in order — Overview, Walkthrough and
// POC, Vulnerability Evidence, Demonstrated Impact — capped at 25000 chars, plus
// the discrete fields {Title (Summary/Title), Asset (Target), TechnicalSeverity}.
// The body is restricted to safe Markdown: package-authored section headings,
// escaped prose, fenced evidence, and the reporter's report with its headings
// re-nested below the sections. (Stripping any author-supplied tables or raw HTML
// to a strict subset is roadmap; the mandatory injection defenses are applied.)
func bugcrowdDoc(f *db.DBFinding, entry taxonomyEntry, cwe, label, vector string, reviewNote bool) PlatformDoc {
	priority := label // Bugcrowd P-rating
	technical := entry.BugcrowdVRT
	if technical == "" || technical == "other" {
		technical = priority
	}

	meta := "Bugcrowd priority: " + priority + ". Weakness: " + entry.HackerOneWeakness
	if cwe != "" {
		meta += " (" + cwe + ")"
	}
	meta += "."

	// Overview is a fixed (non-truncatable) section, so bound the one attacker-
	// influenced part it carries before assembly.
	overview := capProse(sanitizeProse(f.Summary, "_No summary was recorded for this finding._"), bugcrowdSummaryCap)

	sections := [4]bcSection{
		{heading: "## Overview", body: overview + "\n\n" + meta},
		{heading: "## Walkthrough and POC", body: reproductionBody(f), truncatable: true},
		{heading: "## Vulnerability Evidence", body: nz(evidenceBlock(f), "_No raw evidence was captured for this finding._"), truncatable: true},
		{heading: "## Demonstrated Impact", body: impactNarrative(f, priority)},
	}

	// Reserve room for the manual-review note so the final body (note + sections)
	// still honors Bugcrowd's hard character limit.
	limit := bugcrowdMaxChars
	if reviewNote {
		limit -= len(manualReviewNote)
	}
	var warnings []string
	body := fitBugcrowd(&sections, &warnings, limit)
	if reviewNote {
		body = manualReviewNote + body
	}

	return PlatformDoc{
		Title:             headingName(findingTitle(f)),
		Asset:             assetLabel(f),
		CWE:               cwe,
		Severity:          priority,
		CVSSVector:        vector,
		TechnicalSeverity: technical,
		Markdown:          body,
		Warnings:          warnings,
	}
}

// fitBugcrowd assembles the four sections and, if the body exceeds the cap,
// truncates the lower-priority sections in place — the raw evidence first, then the
// walkthrough — so the Overview and Demonstrated Impact narrative and the
// four-section order survive, each cut marked with "[...truncated...]". A final
// hard cut guarantees the limit even for pathological input (e.g. an enormous
// backtick run that forces a long fence closer).
func fitBugcrowd(sections *[4]bcSection, warnings *[]string, limit int) string {
	body := joinBugcrowd(sections)
	if len(body) <= limit {
		return body
	}
	for _, idx := range []int{2, 1} { // Vulnerability Evidence, then Walkthrough and POC
		if len(body) <= limit {
			break
		}
		if !sections[idx].truncatable {
			continue
		}
		over := len(body) - limit
		sections[idx].body = truncateSection(sections[idx].body, len(sections[idx].body)-over-truncSlack)
		body = joinBugcrowd(sections)
	}
	if len(body) > limit {
		body = hardCapBody(body, limit)
	}
	*warnings = append(*warnings, fmt.Sprintf("Bugcrowd report exceeded the %d-character limit; lower-priority sections were truncated (see the [...truncated...] marker)", bugcrowdMaxChars))
	return body
}

// truncateSection cuts body to budget bytes on a valid UTF-8 boundary, closes any
// code fence the cut left open, and appends the visible truncation marker.
func truncateSection(body string, budget int) string {
	if budget < 0 {
		budget = 0
	}
	if len(body) <= budget {
		return body
	}
	s := trimToValidUTF8(body[:budget])
	s = strings.TrimRight(s, " \t\r\n")
	if fence := unclosedFence(s); fence != "" {
		s += "\n" + fence
	}
	return s + truncMarker
}

// hardCapBody is the last-resort cut of an assembled body that is still over the
// limit. It reserves room for the marker and, when the cut lands inside a fenced
// block, for the fence closer — whose length tracks an attacker-influenced backtick
// run, so it is not a fixed size. If that closer will not fit, it drops the trailing
// open-fence region line by line until no closer is needed, so the result never
// exceeds limit.
func hardCapBody(body string, limit int) string {
	if len(body) <= limit {
		return body
	}
	budget := limit - len(truncMarker)
	if budget < 0 {
		budget = 0
	}
	s := strings.TrimRight(trimToValidUTF8(body[:budget]), " \t\r\n")
	closer := ""
	if fence := unclosedFence(s); fence != "" {
		closer = "\n" + fence
	}
	for closer != "" && len(s)+len(closer)+len(truncMarker) > limit {
		nl := strings.LastIndexByte(s, '\n')
		if nl < 0 {
			s, closer = "", ""
			break
		}
		s = strings.TrimRight(s[:nl], " \t\r\n")
		if fence := unclosedFence(s); fence != "" {
			closer = "\n" + fence
		} else {
			closer = ""
		}
	}
	return s + closer + truncMarker
}

// trimToValidUTF8 drops a trailing partial rune left by a byte-offset cut. The
// loop is bounded by the longest UTF-8 rune, so invalid bytes cannot walk it back
// through the whole string.
func trimToValidUTF8(s string) string {
	for i := 0; i < utf8.UTFMax && len(s) > 0 && !utf8.ValidString(s); i++ {
		s = s[:len(s)-1]
	}
	return s
}

// capProse bounds an already-sanitized prose block to max bytes, cutting on a valid
// UTF-8 boundary, closing any fence the cut left open, and marking the cut.
func capProse(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = strings.TrimRight(trimToValidUTF8(s[:max]), " \t\r\n")
	return closeOpenFence(s) + truncMarker
}

// ---- Intigriti --------------------------------------------------------------

// intigritiDoc renders the discrete fields {SubmissionTitle, Asset, Endpoint,
// VulnerabilityType, Severity, IPUsed} with the Reproduction/PoC as the Markdown
// body (headings and code blocks allowed) and Impact + RecommendedSolution as
// separate fields, matching Intigriti's form.
func intigritiDoc(f *db.DBFinding, entry taxonomyEntry, cwe, label, vector string, reviewNote bool) PlatformDoc {
	var b strings.Builder
	if reviewNote {
		b.WriteString(manualReviewNote)
	}
	writeSection(&b, "## Reproduction and Proof of Concept", reproductionBody(f))
	if ev := evidenceBlock(f); ev != "" {
		writeSection(&b, "## Evidence", ev)
	}

	vtype := entry.IntigritiType
	sol := "Remediation guidance was not recorded with this finding; address the underlying " + vtype
	if cwe != "" {
		sol += " (" + cwe + ")"
	}
	sol += " weakness and re-test against the reproduction steps above."

	return PlatformDoc{
		Title:               headingName(findingTitle(f)),
		Asset:               assetLabel(f),
		Endpoint:            endpointLabel(f),
		Weakness:            vtype,
		CWE:                 cwe,
		Severity:            label,
		CVSSVector:          vector,
		Markdown:            strings.TrimRight(b.String(), "\n") + "\n",
		Impact:              impactNarrative(f, label),
		RecommendedSolution: sol,
	}
}
