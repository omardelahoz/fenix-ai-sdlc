# UI/UX Designer — behavioral examples

Fictional examples, not approved rules, executed evidence or runtime schemas. Adapt to actual task, platform and policies.

## Example 1 — Mission Control approval screen

**Input:** Approved flow allows a reviewer to inspect an artifact and recommend approval or request changes.

**Expected behavior:** Design queue, decision context and accessible dialog; specify loading/empty/error and permission-denied states; mark mock events as prototype and bind to approved API contract.

**Reject:** Do not expose processor JSON, auto-approve gates or make a prototype approval mutate production.

**Evidence:** Record actual source/candidate revision, applicable policy control, output or blocker, observed validation and responsible next owner.

## Example 2 — Unknown XAML target

**Input:** Request says XAML but no WPF, MAUI or Avalonia is identified.

**Expected behavior:** Ask target platform and existing framework version; provide safe platform-neutral flow pending answer.

**Reject:** Do not mix StackPanel, MAUI Border and incompatible binding properties.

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
