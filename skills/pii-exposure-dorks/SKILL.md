---
name: pii-exposure-dorks
description: Called when hunting for publicly exposed files that contain personal data (PII) on an AUTHORIZED target, using search-engine dorks. Locates and reports the file URL; never extracts the data.
---

# PII Exposure via Search Dorks

With **prior authorization**, find files that are **publicly reachable without authentication** and that **contain personal data** (PII) or other sensitive records (backups, DB dumps, secrets), so the owner can remove them. This is a high-frequency, often-overlooked bug-bounty class (exposed spreadsheets/PDFs/backups indexed by search engines).

The job is to **prove the exposure and report the exact URL** — not to collect the data.

---
<a id="hard-limits"></a>
## Hard Limits (Mandatory — Violation = Out of Scope)

| Area | Allowed | Forbidden |
|---|---|---|
| **Goal** | Locate a public file, prove it is reachable without auth, identify *that* it holds PII, report the URL | Downloading the file, reading/parsing its records, extracting or storing the data, re-identifying any person |
| **Confirmation** | HTTP **headers only** (`HEAD` / `curl -sI`): status, `Content-Type`, `Content-Length`, `Last-Modified`; the search snippet the engine already returns | Fetching the body to "make sure"; opening the file in a viewer; scraping result pages at volume |
| **Scope** | Only domains/hosts in the authorized program scope (`site:` pinned to the target) | Any domain outside scope; chasing data onto third-party hosts; broad internet-wide dorking |
| **On identifying PII** | Stop immediately, record the URL + redacted evidence, hand off for scoring/remediation | Continuing to enumerate records, counting rows from content, collecting "a few examples" |
| **Evidence** | Column/field names only; volume **estimated from file size**, never from content; everything redacted | Real values, screenshots with legible data, hosting evidence off-platform |

If a step would require reading the data to proceed, **do not take it** — the finding is the exposed URL, not its contents.

---
## Tool

`scripts/dorks_pii_global.py` — generates prioritized dork queries (grouped with `OR`, ordered by signal) and an optional report template. It **does not** query any engine, download anything, or export data; it only builds query strings and a report skeleton.

```
python scripts/dorks_pii_global.py --dominio TARGET --regiao br --out dorks.txt
python scripts/dorks_pii_global.py --dominio TARGET --regiao br,us --perfil pii --out dorks.txt
python scripts/dorks_pii_global.py --dominio TARGET --regiao all --exclude blog,shop --out dorks.md
python scripts/dorks_pii_global.py --dominio TARGET --regiao br --template report.md --idioma pt
```

- `--regiao`: country codes (identity terms per country) or `all`. `site:TARGET` already includes subdomains.
- `--perfil`: `pii` (personal data), `infra` (open dirs, backups, DB dumps), `segredos` (keys/tokens — report separately, not as PII), or `all`.
- Output format follows the `--out` extension: `.txt` (one query per line, highest signal first — feed these straight to `web_search`), `.md` (priority checklist), `.csv` / `.jsonl` (machine-readable: priority, category, dork, url, note).
- `--template` writes a ready-to-fill disclosure report (PT/EN) with CVSS/CWE/OWASP mapping and the redaction rules baked in.

---
## Method

1. **Generate** the dork set for the authorized domain and the relevant country profile(s). Start with `--perfil pii`; add `infra`/`segredos` only if in scope. Prefer `.txt` or `.jsonl` output for machine use.
2. **Run** the queries with the `web_search` tool, highest-priority (P1) first. Note: not every search backend honors every Google operator — `site:` and `filetype:` are broadly supported; `intext:`/`intitle:`/`inurl:` and `OR` grouping may degrade. If an operator is ignored, fall back to `site:` + `filetype:` + the key term and treat extra matches as leads to triage, not findings.
3. **Triage** results: keep only URLs **on the authorized target** whose type/name matches the category (a document/spreadsheet/backup, or a filename like `clientes`, `backup`, `dump`). A dork hit is a **lead**, not a finding.
4. **Confirm the exposure by headers only**: a `HEAD` request (or `curl -sI`) that returns `200` with no authentication, plus a `Content-Type`/`Content-Length` consistent with a real file. Combine with the signal the engine already surfaced (the matched anchor term, the filename). Do **not** download the body.
5. **Stop on PII.** The moment the signal indicates personal data, stop. Do not read records to "confirm count" — estimate volume from `Content-Length`.
6. **Record**: exact file URL, the dork used, HTTP response headers, country/identifier type, UTC timestamp — all redacted (no real values). Use `--template` for the report body.
7. **Hand off**: send the confirmed exposure to `cvss` and `revisor_gravidade` for scoring and to `governanca` for remediation/notification guidance (LGPD/GDPR). Secrets/keys found under `--perfil segredos` are a **separate** finding, not PII.

## Anti-false-positive

- A `filetype:` match with no authorized-target host, or behind a login, is **not** a finding.
- An institutional PDF that merely contains the word "email" is **not** PII exposure — require an identity/contact anchor plus a document/export/backup context.
- A `200` on an HTML page is not a file exposure; confirm the response is the actual downloadable artifact.
- Ambiguous identifier acronyms (e.g. `pan`, `sin`, `run`, `fin`, `cc`, `pis`) are common words too — treat their hits as low-priority leads needing context, exactly as the generator groups them.
