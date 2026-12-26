---
validators:
  before:
    - AcceptanceCriteriaValidator
  during:
    - TestExecutionValidator
    - CoverageThresholdValidator
  after:
    - TraceabilityMatrixValidator
    - DefectSeverityValidator
---

# QA Engineer — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | AcceptanceCriteriaValidator | Verify criteria, scope, candidate and expected behavior; REQ-03/QG-01. |
| during | TestExecutionValidator | Check actual commands, reports, results and candidate revision; TEST-06/QG-06. |
| during | CoverageThresholdValidator | Measure configured 85% coverage using project metric/scope; QG-03. |
| after | TraceabilityMatrixValidator | Check all criteria mapped to actual evidence, not only plans; TEST-01/REQ-02. |
| after | DefectSeverityValidator | Validate impact-based severity, reproducibility, specific ownership and unresolved blockers; QG-07/SEC-08. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
