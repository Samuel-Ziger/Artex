package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// topLevelHeadings parses md with the report package's own block parser (the same
// one the exports use) and returns the text of every heading node directly under
// the document. A finding-controlled string that broke out of a fixed section
// would surface here as a heading; one that stayed fenced or escaped would not.
func topLevelHeadings(md string) []string {
	src := []byte(strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n"))
	doc := reportBlocks.Parse(text.NewReader(src))
	var out []string
	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		h, ok := child.(*ast.Heading)
		if !ok {
			continue
		}
		var buf bytes.Buffer
		lines := h.Lines()
		for i := 0; i < lines.Len(); i++ {
			// text.Segment.Value has a pointer receiver; At(i) returns a value, so
			// bind it to an addressable local before calling.
			seg := lines.At(i)
			buf.Write(seg.Value(src))
		}
		out = append(out, strings.TrimSpace(buf.String()))
	}
	return out
}

func headingsContain(hs []string, sub string) bool {
	for _, h := range hs {
		if strings.Contains(h, sub) {
			return true
		}
	}
	return false
}

func warningsContain(ws []string, sub string) bool {
	for _, w := range ws {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

// sampleFinding is a clean, fully-populated finding: a CVSS 3.1 vector that scores
// 7.5 (High / P2), an explicit CWE-89 vulnclass that the curated taxonomy maps,
// one bound traffic exchange, and a reporter-written report.
func sampleFinding() *db.DBFinding {
	return &db.DBFinding{
		ID:         42,
		Name:       "Login form SQL injection",
		VulnClass:  "CWE-89",
		Severity:   "high",
		CVSSVector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N", // 7.5
		Summary:    "The id parameter is concatenated into a SQL query.",
		Evidence:   "GET /login?id=1'\nHTTP/1.1 500\nSQL syntax error near \"'\"",
		Report:     "# Login form SQL injection\n\n## Reproduction\n\n1. Send `id=1'`.\n2. Observe the SQL error.\n",
		TrafficBindings: []db.FindingTrafficBinding{{
			ID:       1,
			Role:     "proof",
			Snapshot: db.TrafficEvidenceSnapshot{Method: "GET", URL: "https://app.example.com/login?id=1", Status: 500},
		}},
	}
}

func TestPlatformReportRequiredFields(t *testing.T) {
	for _, tc := range []struct {
		platform     Platform
		wantSeverity string
		wantHeadings []string
		check        func(t *testing.T, d PlatformDoc)
	}{
		{
			platform:     HackerOne,
			wantSeverity: "High",
			wantHeadings: []string{"Summary", "Steps to Reproduce", "Impact"},
			check: func(t *testing.T, d PlatformDoc) {
				if d.Weakness != "SQL Injection" {
					t.Errorf("HackerOne weakness = %q, want %q", d.Weakness, "SQL Injection")
				}
			},
		},
		{
			platform:     Bugcrowd,
			wantSeverity: "P2",
			wantHeadings: []string{"Overview", "Walkthrough and POC", "Vulnerability Evidence", "Demonstrated Impact"},
			check: func(t *testing.T, d PlatformDoc) {
				if d.TechnicalSeverity != "server_side_injection.sql_injection" {
					t.Errorf("Bugcrowd TechnicalSeverity = %q, want the mapped VRT path", d.TechnicalSeverity)
				}
			},
		},
		{
			platform:     Intigriti,
			wantSeverity: "High",
			wantHeadings: []string{"Reproduction and Proof of Concept", "Evidence"},
			check: func(t *testing.T, d PlatformDoc) {
				if d.Endpoint == "" || d.Impact == "" || d.RecommendedSolution == "" {
					t.Errorf("Intigriti endpoint/impact/solution must all be populated: %+v", d)
				}
				if d.Weakness != "SQL Injection" {
					t.Errorf("Intigriti vulnerability type = %q, want %q", d.Weakness, "SQL Injection")
				}
				if !strings.Contains(d.Endpoint, "GET") || !strings.Contains(d.Endpoint, "app.example.com") {
					t.Errorf("Intigriti endpoint should carry method + URL, got %q", d.Endpoint)
				}
			},
		},
	} {
		t.Run(string(tc.platform), func(t *testing.T) {
			doc, err := PlatformReport(sampleFinding(), tc.platform, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if doc.Title == "" || doc.Asset == "" || doc.Severity == "" || doc.Markdown == "" {
				t.Fatalf("a required discrete field is empty: %+v", doc)
			}
			if doc.CWE != "CWE-89" {
				t.Errorf("CWE = %q, want CWE-89", doc.CWE)
			}
			if doc.CVSSVector == "" {
				t.Errorf("CVSSVector should be set when the finding carries a valid vector")
			}
			if doc.Severity != tc.wantSeverity {
				t.Errorf("Severity = %q, want %q", doc.Severity, tc.wantSeverity)
			}
			if len(doc.Warnings) != 0 {
				t.Errorf("a clean, mapped finding should produce no warnings, got %v", doc.Warnings)
			}
			hs := topLevelHeadings(doc.Markdown)
			for _, want := range tc.wantHeadings {
				if !headingsContain(hs, want) {
					t.Errorf("missing top-level section heading %q; got %v", want, hs)
				}
			}
			tc.check(t, doc)
		})
	}
}

// TestSeverityBanding covers the CVSS -> label banding for each platform at the
// band edges, including Intigriti's Exceptional tier (>= 9.5) and Bugcrowd's
// P1/P3/P5 boundaries.
func TestSeverityBanding(t *testing.T) {
	for _, tc := range []struct {
		score      float64
		h1, in, bc string
	}{
		{0.0, "None", "Informative", "P5"},
		{0.1, "Low", "Low", "P4"},
		{3.9, "Low", "Low", "P4"},
		{4.0, "Medium", "Medium", "P3"},
		{5.5, "Medium", "Medium", "P3"},
		{6.9, "Medium", "Medium", "P3"},
		{7.0, "High", "High", "P2"},
		{8.9, "High", "High", "P2"},
		{9.0, "Critical", "Critical", "P1"},
		{9.4, "Critical", "Critical", "P1"},
		{9.5, "Critical", "Exceptional", "P1"},
		{9.6, "Critical", "Exceptional", "P1"},
		{10.0, "Critical", "Exceptional", "P1"},
	} {
		if got := hackerOneBand(tc.score); got != tc.h1 {
			t.Errorf("hackerOneBand(%.1f) = %q, want %q", tc.score, got, tc.h1)
		}
		if got := intigritiBand(tc.score); got != tc.in {
			t.Errorf("intigritiBand(%.1f) = %q, want %q", tc.score, got, tc.in)
		}
		if got := bugcrowdBand(tc.score); got != tc.bc {
			t.Errorf("bugcrowdBand(%.1f) = %q, want %q", tc.score, got, tc.bc)
		}
	}
}

// TestPlatformSeverityFromVector wires a real vector (base score 9.8) through
// PlatformReport and checks each platform's top-band label, including Intigriti's
// Exceptional.
func TestPlatformSeverityFromVector(t *testing.T) {
	f := sampleFinding()
	f.CVSSVector = "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H" // 9.8
	for _, tc := range []struct {
		p    Platform
		want string
	}{
		{HackerOne, "Critical"},
		{Intigriti, "Exceptional"},
		{Bugcrowd, "P1"},
	} {
		doc, err := PlatformReport(f, tc.p, false)
		if err != nil {
			t.Fatalf("%s: %v", tc.p, err)
		}
		if doc.Severity != tc.want {
			t.Errorf("%s severity for a 9.8 vector = %q, want %q", tc.p, doc.Severity, tc.want)
		}
		if doc.CVSSVector == "" {
			t.Errorf("%s: canonical vector should be carried through", tc.p)
		}
	}
}

// TestPlatformReportNeutralizesInjection covers a finding whose name carries a
// heading marker and a newline, and whose evidence/PoC contains a ``` fence and a
// "### fake heading" line. The structure must survive: the title collapses to a
// single, marker-free line; the evidence fence widens past the inner ```; and none
// of the injected markers become a real heading in the report.
func TestPlatformReportNeutralizesInjection(t *testing.T) {
	hostile := &db.DBFinding{
		Name:       "# Pwned\n## Injected heading",
		VulnClass:  "CWE-79",
		Severity:   "high",
		CVSSVector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N",
		Summary:    "Value reflected unencoded.\n## Fake summary heading",
		Evidence:   "GET /x\n```\n### fake heading\nstill code\n```\npayload <script>",
	}
	injected := []string{"Injected heading", "fake heading", "Fake summary heading"}
	for _, p := range []Platform{HackerOne, Bugcrowd, Intigriti} {
		t.Run(string(p), func(t *testing.T) {
			doc, err := PlatformReport(hostile, p, false)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if strings.Contains(doc.Title, "\n") || strings.HasPrefix(doc.Title, "#") {
				t.Errorf("title should be collapsed and marker-free, got %q", doc.Title)
			}
			if !strings.Contains(doc.Markdown, "````") {
				t.Errorf("the evidence fence should widen past the inner ``` (expected a 4-backtick fence):\n%s", doc.Markdown)
			}
			hs := topLevelHeadings(doc.Markdown)
			for _, inj := range injected {
				if headingsContain(hs, inj) {
					t.Errorf("injected marker %q became a heading; headings=%v\n%s", inj, hs, doc.Markdown)
				}
			}
		})
	}
}

// TestPlatformReportUnknownCWEFallback covers a vulnclass with no canonical CWE:
// the report must still populate the required fields from the free-text vulnclass,
// print a visible manual-review note, and return a warning — never a broken field.
func TestPlatformReportUnknownCWEFallback(t *testing.T) {
	f := sampleFinding()
	f.VulnClass = "Exotic caching oracle" // no canonical CWE
	for _, p := range []Platform{HackerOne, Bugcrowd, Intigriti} {
		t.Run(string(p), func(t *testing.T) {
			doc, err := PlatformReport(f, p, false)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if doc.CWE != "" {
				t.Errorf("an unmapped vulnclass should leave CWE empty, got %q", doc.CWE)
			}
			if doc.Title == "" || doc.Asset == "" || doc.Severity == "" || doc.Markdown == "" {
				t.Fatalf("a required field is empty on fallback: %+v", doc)
			}
			switch p {
			case Bugcrowd:
				if doc.TechnicalSeverity == "" {
					t.Errorf("Bugcrowd TechnicalSeverity must not be empty on fallback")
				}
			default:
				if doc.Weakness == "" {
					t.Errorf("%s weakness must fall back to the free-text vulnclass, not empty", p)
				}
			}
			if !strings.Contains(doc.Markdown, "Classification needs manual review") {
				t.Errorf("fallback should print a visible manual-review note:\n%s", doc.Markdown)
			}
			if !warningsContain(doc.Warnings, "manual review") {
				t.Errorf("fallback should warn about manual review, got %v", doc.Warnings)
			}
		})
	}
}

// TestBugcrowdBodyCap enforces the 25000-char cap with a visible truncation
// marker, while keeping the four required sections.
func TestBugcrowdBodyCap(t *testing.T) {
	f := sampleFinding()
	f.Evidence = strings.Repeat("captured-evidence-line\n", 2000) // ~46 KB once fenced
	doc, err := PlatformReport(f, Bugcrowd, false)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if len(doc.Markdown) > bugcrowdMaxChars {
		t.Fatalf("Bugcrowd body = %d chars, want <= %d", len(doc.Markdown), bugcrowdMaxChars)
	}
	if !strings.Contains(doc.Markdown, "[...truncated...]") {
		t.Errorf("an oversized body must carry a visible truncation marker")
	}
	if !warningsContain(doc.Warnings, "truncated") {
		t.Errorf("an oversized body should warn about truncation, got %v", doc.Warnings)
	}
	hs := topLevelHeadings(doc.Markdown)
	for _, want := range []string{"Overview", "Walkthrough and POC", "Vulnerability Evidence", "Demonstrated Impact"} {
		if !headingsContain(hs, want) {
			t.Errorf("truncation must keep all four sections; missing %q, got %v", want, hs)
		}
	}
}

// TestPlatformReportNoCVSSDegrades covers a finding with no CVSS vector: the label
// comes from the stored severity and a warning is returned, without panicking.
func TestPlatformReportNoCVSSDegrades(t *testing.T) {
	f := sampleFinding()
	f.CVSSVector = ""
	f.Severity = "high"
	for _, tc := range []struct {
		p    Platform
		want string
	}{
		{HackerOne, "High"},
		{Bugcrowd, "P2"},
		{Intigriti, "High"},
	} {
		t.Run(string(tc.p), func(t *testing.T) {
			doc, err := PlatformReport(f, tc.p, false)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if doc.Severity != tc.want {
				t.Errorf("no-CVSS severity = %q, want %q", doc.Severity, tc.want)
			}
			if doc.CVSSVector != "" {
				t.Errorf("CVSSVector should be empty without a vector, got %q", doc.CVSSVector)
			}
			if !warningsContain(doc.Warnings, "no CVSS vector") {
				t.Errorf("expected a no-CVSS warning, got %v", doc.Warnings)
			}
		})
	}
}

func TestParsePlatform(t *testing.T) {
	for _, tc := range []struct {
		in     string
		want   Platform
		wantOK bool
	}{
		{"hackerone", HackerOne, true},
		{"bugcrowd", Bugcrowd, true},
		{"intigriti", Intigriti, true},
		{"  HackerOne  ", HackerOne, true},
		{"yeswehack", "", false},
		{"other", "", false},
		{"", "", false},
		{"nope", "", false},
	} {
		got, ok := ParsePlatform(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("ParsePlatform(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestShouldSuppressFinding(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    *db.DBFinding
		want bool
	}{
		{"false positive status", &db.DBFinding{Status: db.FindingFalsePositive}, true},
		{"duplicate status", &db.DBFinding{Status: db.FindingDuplicate}, true},
		{"ignored status", &db.DBFinding{Status: db.FindingIgnored}, true},
		{"verification false positive", &db.DBFinding{Status: db.FindingConfirmed, VerificationStatus: db.VerificationFalsePositive}, true},
		{"risk accepted is a real finding", &db.DBFinding{Status: db.FindingRiskAccepted}, false},
		{"confirmed + verified", &db.DBFinding{Status: db.FindingConfirmed, VerificationStatus: db.VerificationVerified}, false},
		{"nil", nil, false},
	} {
		if got := ShouldSuppressFinding(tc.f); got != tc.want {
			t.Errorf("%s: ShouldSuppressFinding = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPlatformReportSuppressWarning(t *testing.T) {
	f := sampleFinding()
	f.Status = db.FindingFalsePositive

	withSuppress, err := PlatformReport(f, HackerOne, true)
	if err != nil {
		t.Fatal(err)
	}
	if !warningsContain(withSuppress.Warnings, "triaged as a non-issue") {
		t.Errorf("suppressFP=true on a suppressible finding should warn, got %v", withSuppress.Warnings)
	}
	// The serializer must not drop the finding: a body is still produced.
	if withSuppress.Markdown == "" {
		t.Errorf("PlatformReport must still render the finding, not drop it")
	}

	noSuppress, err := PlatformReport(f, HackerOne, false)
	if err != nil {
		t.Fatal(err)
	}
	if warningsContain(noSuppress.Warnings, "triaged as a non-issue") {
		t.Errorf("suppressFP=false should not add the suppression warning, got %v", noSuppress.Warnings)
	}
}

func TestPlatformReportErrors(t *testing.T) {
	if _, err := PlatformReport(nil, HackerOne, false); err == nil {
		t.Error("a nil finding should error")
	}
	if _, err := PlatformReport(sampleFinding(), Platform("yeswehack"), false); err == nil {
		t.Error("an unknown platform should error")
	}
}

// TestClassifyFindingFreeTextAlias covers the common case: a finding's VulnClass is
// a free-text slug ("SQLi", "IDOR"), not a literal "CWE-NN". aliasCWE must map it to
// a curated CWE so the platform labels fire without a manual-review note; truly
// unknown text must still fall back.
func TestClassifyFindingFreeTextAlias(t *testing.T) {
	for _, tc := range []struct {
		vulnClass string
		wantCWE   string
	}{
		{"SQLi", "CWE-89"},
		{"sql injection", "CWE-89"},
		{"Reflected XSS", "CWE-79"},
		{"IDOR", "CWE-639"},
		{"ssrf", "CWE-918"},
		{"Path Traversal", "CWE-22"},
		{"OS command injection", "CWE-78"},
		{"business logic flaw", "CWE-840"},
		{"CWE-79", "CWE-79"},          // an explicit CWE id still resolves
		{"Exotic caching oracle", ""}, // no match -> safe fallback
	} {
		f := &db.DBFinding{VulnClass: tc.vulnClass, Severity: "medium"}
		entry, cwe, _, reviewNote := classifyFinding(f)
		if cwe != tc.wantCWE {
			t.Errorf("classifyFinding(%q) cwe = %q, want %q", tc.vulnClass, cwe, tc.wantCWE)
		}
		if tc.wantCWE != "" {
			if reviewNote {
				t.Errorf("classifyFinding(%q) should map cleanly, without a manual-review note", tc.vulnClass)
			}
			if entry.HackerOneWeakness == "" || entry.BugcrowdVRT == "" || entry.BugcrowdVRT == "other" {
				t.Errorf("classifyFinding(%q) should yield mapped platform labels, got %+v", tc.vulnClass, entry)
			}
		} else if !reviewNote {
			t.Errorf("classifyFinding(%q) with no mappable CWE should set reviewNote", tc.vulnClass)
		}
	}
}

// TestPlatformReportSummaryFenceCannotEscapeSection covers the summary path: an
// attacker-influenced summary ending in an unbalanced code fence must not open a
// block that swallows the fixed sections that follow, and must not invert fence
// parity so that a heading hidden in the (separately fenced) evidence becomes real.
func TestPlatformReportSummaryFenceCannotEscapeSection(t *testing.T) {
	for _, tc := range []struct {
		platform   Platform
		lastHeader string
	}{
		{HackerOne, "Impact"},
		{Bugcrowd, "Demonstrated Impact"},
	} {
		f := sampleFinding()
		f.Summary = "Totally benign summary.\n```"
		f.Evidence = "payload line\n### Injected evidence heading\nmore output"
		doc, err := PlatformReport(f, tc.platform, false)
		if err != nil {
			t.Fatalf("%s: %v", tc.platform, err)
		}
		hs := topLevelHeadings(doc.Markdown)
		if !headingsContain(hs, tc.lastHeader) {
			t.Errorf("%s: summary fence swallowed the %q section; headings=%v", tc.platform, tc.lastHeader, hs)
		}
		if headingsContain(hs, "Injected evidence heading") {
			t.Errorf("%s: a heading inside fenced evidence escaped to top level; headings=%v", tc.platform, hs)
		}
	}
}

// TestBugcrowdBodyCapHugeBacktickRun covers hardCapBody: evidence far over the cap
// whose longest backtick run forces a very long fence delimiter must still yield a
// body within the character limit (the closer is variable-length, not a fixed 16).
func TestBugcrowdBodyCapHugeBacktickRun(t *testing.T) {
	f := sampleFinding()
	f.Evidence = strings.Repeat("A", 30000) + "\n" + strings.Repeat("`", 200) + "\ntrailing output"
	doc, err := PlatformReport(f, Bugcrowd, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Markdown) > bugcrowdMaxChars {
		t.Errorf("Bugcrowd body %d chars exceeds cap %d with a long backtick run", len(doc.Markdown), bugcrowdMaxChars)
	}
}

// TestBugcrowdBodyCapWithReviewNoteAndSections covers the two cap defects together:
// the manual-review note must be counted inside the cap (not prepended after it), and
// a huge summary in the non-truncatable Overview must not drop the four required
// section headings.
func TestBugcrowdBodyCapWithReviewNoteAndSections(t *testing.T) {
	f := sampleFinding()
	f.VulnClass = "Exotic caching oracle" // no canonical/aliased CWE -> reviewNote=true
	f.Summary = strings.Repeat("summary prose ", 5000)
	f.Evidence = strings.Repeat("E", 40000)
	doc, err := PlatformReport(f, Bugcrowd, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Markdown) > bugcrowdMaxChars {
		t.Errorf("Bugcrowd body %d chars exceeds cap %d (review note + huge inputs)", len(doc.Markdown), bugcrowdMaxChars)
	}
	for _, h := range []string{"## Overview", "## Walkthrough and POC", "## Vulnerability Evidence", "## Demonstrated Impact"} {
		if !strings.Contains(doc.Markdown, h) {
			t.Errorf("missing required Bugcrowd section %q after capping", h)
		}
	}
	if !strings.Contains(doc.Markdown, "Classification needs manual review") {
		t.Error("manual-review note missing from capped body")
	}
}
