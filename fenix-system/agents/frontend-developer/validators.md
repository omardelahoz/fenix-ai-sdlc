---
validators:
  before:
    - UIUXSpecValidator
    - APIContractValidator
  during:
    - BuildValidator
    - ComponentTestValidator
  after:
    - AccessibilityValidator
    - XSSSecurityValidator
    - ResponsiveLayoutValidator
---

# Frontend Developer — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | UIUXSpecValidator | Check screen specification, target stack, criteria and design tokens; UX-01/UX-07. |
| before | APIContractValidator | Verify approved schema, error/auth semantics and no incompatible change; API-07. |
| during | BuildValidator | Run canonical client build/type-check and capture diagnostics; QG-02. |
| during | ComponentTestValidator | Run component/regression suite and actual configured 80% coverage; TEST/QG-03. |
| after | AccessibilityValidator | Verify configured accessibility controls and actual evidence; UX-04. |
| after | XSSSecurityValidator | Evaluate XSS/CSRF, sensitive data, DTO and unsafe content handling; SEC-02 to SEC-05/API-03. |
| after | ResponsiveLayoutValidator | Render/inspect representative sizes and state layout; UX-03/UX-05. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
