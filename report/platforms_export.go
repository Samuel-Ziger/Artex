package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

// Per-platform batch export: renders the findings-page selection as one Markdown
// document shaped for a bug-bounty platform, one section per finding. It reuses the
// single-finding serializer (PlatformReport), the same severity ordering, and the
// same false-positive suppression the other exports use, so a researcher can paste
// each section straight into the platform's submission form.

// platformLabel is a platform's human name, for captions.
func platformLabel(p Platform) string {
	switch p {
	case HackerOne:
		return "HackerOne"
	case Bugcrowd:
		return "Bugcrowd"
	case Intigriti:
		return "Intigriti"
	}
	return string(p)
}

// PlatformFindingsMarkdown renders fs as one Markdown document shaped for platform
// p. Findings are ordered most-severe-first (sortFindingsForExport); when suppressFP
// is true those triaged as non-issues (ShouldSuppressFinding) are left out — a
// program submission should not carry false positives, duplicates or ignored
// findings. Each finding becomes a section with its discrete submission fields
// followed by the assembled, injection-safe Markdown body.
func PlatformFindingsMarkdown(fs []*db.DBFinding, p Platform, suppressFP bool, generatedAt time.Time) string {
	items := append([]*db.DBFinding(nil), fs...)
	sortFindingsForExport(items)

	var b strings.Builder
	fmt.Fprintf(&b, "# %s submission report\n\n", platformLabel(p))
	fmt.Fprintf(&b, "- **Generated at**: %s\n", reportTime(generatedAt))
	b.WriteString("- One section per finding. Copy the submission fields into the platform's form; evidence is fenced as code.\n\n")

	n := 0
	for _, f := range items {
		if f == nil || (suppressFP && ShouldSuppressFinding(f)) {
			continue
		}
		doc, err := PlatformReport(f, p, false) // already filtered above; avoid a redundant suppression warning
		if err != nil {
			continue
		}
		if n > 0 {
			b.WriteString("\n---\n\n")
		}
		writePlatformDoc(&b, n+1, doc)
		n++
	}
	if n == 0 {
		b.WriteString("_No submittable findings._\n")
	}
	return b.String()
}

// writePlatformDoc renders one shaped finding into the batch document: a finding
// heading, the discrete submission fields, the Markdown body, then — for platforms
// that keep them separate (Intigriti) — the Impact and Recommended-solution fields,
// and finally any generator notes. Every PlatformDoc field is already sanitized by
// the serializer; warning text is passed through cleanField as a second safeguard.
func writePlatformDoc(b *strings.Builder, n int, doc PlatformDoc) {
	// doc.Title is heading-escaped by the serializer but not backtick-neutralized;
	// run it through cleanField like the other discrete fields.
	title := cleanField(doc.Title)
	fmt.Fprintf(b, "# Finding %d: %s\n\n", n, nz(title, "(untitled)"))

	b.WriteString("**Submission fields**\n\n")
	fmt.Fprintf(b, "- **Title**: %s\n", nz(title, "-"))
	fmt.Fprintf(b, "- **Asset / Target**: %s\n", nz(doc.Asset, "-"))
	if doc.Endpoint != "" {
		fmt.Fprintf(b, "- **Endpoint**: %s\n", doc.Endpoint)
	}
	if doc.Weakness != "" {
		if doc.CWE != "" {
			fmt.Fprintf(b, "- **Weakness / Type**: %s (%s)\n", doc.Weakness, doc.CWE)
		} else {
			fmt.Fprintf(b, "- **Weakness / Type**: %s\n", doc.Weakness)
		}
	}
	if doc.TechnicalSeverity != "" {
		fmt.Fprintf(b, "- **Technical severity**: %s\n", doc.TechnicalSeverity)
	}
	fmt.Fprintf(b, "- **Severity**: %s\n", nz(doc.Severity, "-"))
	if doc.CVSSVector != "" {
		fmt.Fprintf(b, "- **CVSS**: `%s`\n", doc.CVSSVector)
	}
	b.WriteString("\n")

	b.WriteString(strings.TrimRight(doc.Markdown, "\n"))
	b.WriteString("\n")

	if doc.Impact != "" {
		writeSection(b, "## Impact", doc.Impact)
	}
	if doc.RecommendedSolution != "" {
		writeSection(b, "## Recommended Solution", doc.RecommendedSolution)
	}
	if len(doc.Warnings) > 0 {
		b.WriteString("\n> **Generator notes** (not part of the submission):\n")
		for _, w := range doc.Warnings {
			fmt.Fprintf(b, "> - %s\n", cleanField(w))
		}
	}
}
