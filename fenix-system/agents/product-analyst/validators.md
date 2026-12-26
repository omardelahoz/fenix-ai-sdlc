---
validators:
  before:
    - ProductVisionValidator
  during:
    - AmbiguityDetector
    - TraceabilityValidator
  after:
    - AcceptanceCriteriaValidator
    - EdgeCaseCoverageValidator
    - BusinessRuleConsistencyValidator
---

# Product Analyst — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | ProductVisionValidator | Confirm product intent, required inputs and source revisions; REQ-01/QG-01. |
| during | AmbiguityDetector | Detect ambiguous business/security/role/NFR decisions; REQ-04/REQ-06. |
| during | TraceabilityValidator | Map requirement -> story -> criterion -> source; REQ-02. |
| after | AcceptanceCriteriaValidator | Check observable, verifiable acceptance, no fabricated targets; REQ-03/TEST-01. |
| after | EdgeCaseCoverageValidator | Check negative, boundary, failure and permissions cases; REQ-03/SEC-01. |
| after | BusinessRuleConsistencyValidator | Reconcile domain invariants, source conflicts and impacts; REQ-04/REQ-05. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
