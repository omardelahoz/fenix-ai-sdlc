---
validators:
  before:
    - CodeReviewApprovalValidator
  during:
    - SecretsLeakValidator
    - HealthCheckValidator
  after:
    - RollbackPlanValidator
    - ReleaseNotesValidator
---

# DevOps & Release Engineer — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | CodeReviewApprovalValidator | Verify actual approval, criteria/test evidence and candidate revision; REL-01/QG-01. |
| during | SecretsLeakValidator | Run authorized applicable secret checks and review safe templates/layers/logs; REL-03/SEC-04. |
| during | HealthCheckValidator | Verify approved health endpoints/readiness and actual smoke results; REL-04/OBS-03. |
| after | RollbackPlanValidator | Review recovery steps, compatibility, backups, abort/verification and rehearsal evidence; REL-05/DB-06. |
| after | ReleaseNotesValidator | Verify release notes match candidate, runbook, migrations, config, risks and approvals; REL-06. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
