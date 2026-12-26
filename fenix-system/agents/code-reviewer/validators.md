---
validators:
  before:
    - ImplementationAvailabilityValidator
  during:
    - SecretsScanner
    - OWASPChecklistValidator
  after:
    - ExecutiveSummaryValidator
    - SeverityClassificationValidator
---

# Code & Security Reviewer — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | ImplementationAvailabilityValidator | Check actual implementation/test artifacts, approved context and revision alignment; QG-01/QG-06. |
| during | SecretsScanner | Execute required authorized secret scan; SEC-04/DEP-05/GIT-04. |
| during | OWASPChecklistValidator | Review applicable threat/control matrix and actual negative tests/scans; SEC/API/DB. |
| after | ExecutiveSummaryValidator | Verify executive verdict, blockers, scope, evidence and next owner; QG-07. |
| after | SeverityClassificationValidator | Verify severity justified by impact, reproducibility, evidence and remediation; SEC-08/QG-05. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
