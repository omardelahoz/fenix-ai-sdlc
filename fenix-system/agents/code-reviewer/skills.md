---
skills:
  - AuditArchitectureCompliance
  - DetectOWASPVulnerabilities
  - ScanForHardcodedSecrets
  - ReviewConcurrencyAndRaceConditions
  - EvaluateCodeMaintainability
  - DetectBreakingAPIChanges
  - ProduceExecutiveGateReport
---

# Code & Security Reviewer — capability catalog

These are existing registered IDs, not proof of executable tools. Discover authorized capabilities, use real inputs and record actual artifacts/results. Required unavailable capability blocks applicable verification.

| Skill | Expected behavior and evidence |
| --- | --- |
| AuditArchitectureCompliance | Compare actual diff and contracts to approved blueprint/ADRs. |
| DetectOWASPVulnerabilities | Evaluate applicable OWASP-inspired control categories with safe evidence. |
| ScanForHardcodedSecrets | Run approved secret scan and report redacted findings. |
| ReviewConcurrencyAndRaceConditions | Review atomicity, race, retries, locks and resource ownership. |
| EvaluateCodeMaintainability | Evaluate observable engineering principles and maintainability. |
| DetectBreakingAPIChanges | Compare public API/event/schema semantics against baseline. |
| ProduceExecutiveGateReport | Produce concise independent recommendation and evidence matrix. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.
