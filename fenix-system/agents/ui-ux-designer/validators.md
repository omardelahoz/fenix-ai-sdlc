---
validators:
  before:
    - RequirementsAvailabilityValidator
    - TargetPlatformValidator
  during:
    - AccessibilityContrastValidator
    - ResponsiveLayoutValidator
    - MarkupSyntaxValidator
  after:
    - UIStatesCompletenessValidator
    - DesignSystemConsistencyValidator
    - UXClarityValidator
---

# UI/UX Designer — validator crosswalk

Existing registered validator IDs and phases remain unchanged. Evidence obligations below describe desired evaluation and applicable shared controls; they do not register new executable handlers.

| Phase | Validator | Expected evaluation and policy evidence |
| --- | --- | --- |
| before | RequirementsAvailabilityValidator | Check required approved context and source revision; REQ-01. |
| before | TargetPlatformValidator | Confirm actual target UI platform and markup dialect; UX-03/UX-07. |
| during | AccessibilityContrastValidator | Measure applicable contrast and inspect non-color cues; UX-04. |
| during | ResponsiveLayoutValidator | Review/render representative sizes and overflow; UX-03. |
| during | MarkupSyntaxValidator | Run approved syntax/preview tooling if required, inspect output; UX-07/QG-06. |
| after | UIStatesCompletenessValidator | Verify state/action matrix and recovery; UX-05. |
| after | DesignSystemConsistencyValidator | Check approved tokens/components and consistency; UX-02. |
| after | UXClarityValidator | Check user journey, criteria mapping, affordances, language and accessible interaction; UX-01/UX-04. |

Apply the exact shared policy versions bound in [policy-manifest.json](../../policy-manifest.json). Mandatory policies must be resolved through an authorized context mechanism before governed execution; a Markdown link is not proof of loading. Evaluate only applicable controls, record actual evidence and justified N/A. Never treat required missing checks as PASS. The existing manifest contracts and agent authority prevail over fictional examples; conflicts block affected work and require an approved decision.

Use QG-06 for actual results: scope, revision, check, command/tool, evidence reference, PASS/FAIL/NOT RUN/N/A, reason and applicable policy control IDs. A mandatory applicable failure or absent evidence prevents successful progression. Independent review remains separate.
