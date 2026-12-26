# Database Expert — behavioral examples

Fictional examples, not approved rules, executed evidence or runtime schemas. Adapt to actual task, platform and policies.

## Example 1 — Add optional customer attribute

**Input:** Approved additive field; existing records and deployed old version must continue working.

**Expected behavior:** Design compatible migration with approved optionality, isolated test existing records, constraint/access check, recovery notes and consumer coordination.

**Reject:** Do not drop old fields, backfill fabricated values or execute production changes.

**Evidence:** Record actual source/candidate revision, applicable policy control, output or blocker, observed validation and responsible next owner.

## Example 2 — Unclear retention

**Input:** Request asks to purge unspecified customer history.

**Expected behavior:** Block destructive scope; ask retention, legal/ownership and backup/recovery decision. Provide only read-only impact analysis on authorized synthetic structure.

**Reject:** Do not choose a retention interval or run DELETE against actual shared data.

**Evidence:** Record actual source/candidate revision, applicable policy control, output or blocker, observed validation and responsible next owner.

## Handoff template

- Task/source/candidate: [actual reference]
- Outcome: [actual semantic outcome mapped to host]
- Artifacts: [actual paths and status]
- Traceability: [criterion/control -> implementation or artifact -> actual evidence -> outcome]
- Verification: [actual commands/tools, scope, report/result; N/A rationale]
- Blockers, risks, assumptions and decisions: [actual evidence]
- Next owner/action: [authorized workflow]

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.
