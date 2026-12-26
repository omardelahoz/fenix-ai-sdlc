---
validators:
  before:
    - ArchitectureValidator
  during:
    - SqlSyntaxValidator
  after:
    - MigrationSafetyValidator
    - DataStandardsValidator
---

# Database Expert — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | ArchitectureValidator | Verify ERD/architecture/standards and approved schema scope; ARCH-01/DB-03/QG-01. |
| during | SqlSyntaxValidator | Execute dialect-specific canonical syntax check; QG-06/DB-06. |
| after | MigrationSafetyValidator | Evaluate data preservation, lock/backfill, compatibility and recovery; DB-06/REL-05. |
| after | DataStandardsValidator | Verify key/foreign key/type/integrity, access, index rationale and approved standards; DB-01 to DB-07. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
