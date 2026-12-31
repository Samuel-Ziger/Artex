---
name: reporting
description: Canonical finding schema with evidence, verification, and negative control
metadata:
  category: reporting
  mitre: []
---

# Finding Protocol

## Purpose
Standardize how findings are recorded, verified, and reported during engagements. Every finding MUST follow this schema to ensure consistency, evidence quality, and false positive elimination.

## Finding Schema

```yaml
finding:
  id: "FINDING-{engagement}-{sequential}"
  title: "Short descriptive title"
  severity: critical|high|medium|low|informational
  confidence: confirmed|probable|possible
  
  vulnerability:
    type: "CWE-XXX or category"
    cvss: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"
    mitre_attack: "T1190"
    affected_asset: "hostname:port/path"
    
  evidence:
    request: "Full HTTP request or command"
    response: "Relevant response excerpt"
    screenshot: "path/to/screenshot.png"
    timestamp: "ISO-8601"
    tool_used: "tool name and version"
    
  verification:
    method: "How the finding was confirmed"
    baseline: "Normal behavior observation"
    exploit_proof: "Proof that exploitation succeeded"
    negative_control: "Test that proves this isn't a false positive"
    
  impact:
    business: "What an attacker could achieve"
    data_at_risk: "What data is exposed"
    lateral_movement: "Can this lead to lateral movement?"
    
  remediation:
    short_term: "Immediate mitigation"
    long_term: "Proper fix"
    references: ["URL1", "URL2"]
```

## Verification Requirements

### Negative Control
Every finding MUST include a negative control — a test that proves the finding is NOT a false positive:

1. **Baseline Test**: Run the same request without the payload → should behave normally
2. **Canary Test**: Run with an obviously invalid payload → should be rejected
3. **Confirmation Test**: Run with the actual exploit → should succeed
4. **Reproduction**: Repeat the confirmation at least once to rule out transient behavior

### Evidence Standards

| Severity | Minimum Evidence |
|----------|-----------------|
| Critical | Full request/response + screenshot + negative control + reproduction |
| High     | Full request/response + negative control + reproduction |
| Medium   | Request/response + negative control |
| Low      | Request/response |
| Info     | Description + reference |

## Confidence Levels

- **Confirmed**: Fully exploited with proof of impact (data extracted, code executed, access gained)
- **Probable**: Strong indicators but no full exploitation (error messages, timing differences with consistent results)
- **Possible**: Circumstantial evidence (unusual behavior, version matching known CVE but unconfirmed)

## Finding Lifecycle

```
Discovered → Verified → Negative Control → Documented → Reviewed → Reported
```

1. **Discovered**: Initial detection by tool or manual testing
2. **Verified**: Reproduced manually or with different tool
3. **Negative Control**: Baseline and canary tests passed
4. **Documented**: Full schema filled with evidence
5. **Reviewed**: Second worker or human review
6. **Reported**: Included in engagement report

## Anti-False-Positive Checklist

Before marking a finding as confirmed:

- [ ] Can I reproduce it consistently (not just once)?
- [ ] Does the baseline (no payload) behave differently?
- [ ] Does an invalid payload get rejected (canary)?
- [ ] Is this not just a WAF/IDS/security tool response?
- [ ] Is this not a reflection without execution (for XSS)?
- [ ] Is there actual impact, not just an error message?
- [ ] Have I tested from a different source/IP to rule out caching?

## Deduplication

Before creating a new finding:
1. Check existing findings for the same host+port+path+vuln_type
2. If the same vuln exists on multiple endpoints of the same app, group as one finding with multiple affected endpoints
3. Same vulnerability type on different hosts = separate findings
4. Same root cause (e.g., missing CSP) appearing in multiple places = one finding, multiple locations

## Integration with Gates

When validation gates are enabled, findings automatically go through:
1. **Duplicate Check Gate**: Is this already reported?
2. **False Positive Gate**: Does it pass negative control?
3. **Evidence Quality Gate**: Does it meet minimum evidence for its severity?
4. **Impact Assessment Gate**: Is the severity rating justified?

## Worker Instructions

When you discover a potential vulnerability:

1. Record the initial evidence immediately
2. Run the negative control before marking as confirmed
3. Fill the full finding schema
4. If confidence < confirmed, note what additional testing would confirm it
5. Tag with MITRE ATT&CK technique ID when applicable
6. Include remediation — this is not optional
