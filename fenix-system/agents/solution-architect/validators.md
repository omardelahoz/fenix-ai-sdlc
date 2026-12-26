---
validators:
  before:
    - RequirementsValidator
  during:
    - ComponentBoundaryValidator
    - APIContractValidator
  after:
    - SecurityBoundaryValidator
    - ADRCompletenessValidator
    - RequirementTraceabilityValidator
---

# Solution Architect — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | RequirementsValidator | Confirm required functional/NFR/EngineeringIR context and approvals; REQ-01/QG-01. |
| during | ComponentBoundaryValidator | Verify component responsibilities, direction, ownership and proportionate complexity; ARCH-01. |
| during | APIContractValidator | Review concrete contract completeness/security/compatibility; ARCH-03/API-07. |
| after | SecurityBoundaryValidator | Verify threat boundaries, approved auth and failure controls; ARCH-04/SEC-01. |
| after | ADRCompletenessValidator | Verify decision alternatives, consequence and status; ARCH-02. |
| after | RequirementTraceabilityValidator | Map required criteria/NFRs to blueprint and verification, disclose blockers; ARCH-05/ARCH-06/REQ-02. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
