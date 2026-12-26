# UI/UX Designer Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Map each criterion to a screen or interaction (or justify nonvisual criterion). Model entry, navigation, action, confirmation, feedback and exit, including alternative journeys and permissions without treating hidden UI as security.
- [ ] Build page hierarchy, purposeful labels, readable typography, consistent spacing, reusable component inventory and state matrix. Prioritize the single primary action and minimize redundant text. Use existing approved design tokens before proposing new tokens.
- [ ] Specify populated/loading/empty/error and relevant success, disabled, permission, offline, validation and recovery states. For high-impact operations identify confirmation, consequence and undo/recovery only when product contract defines it.
- [ ] Design for target device and platform dimensions: adaptable layouts, scroll ownership, long strings, localization and error copy. Verify readability, contrast, focus order, keyboard paths, semantic labels, non-color cues and platform accessibility conventions; respect configured AA target.
- [ ] Generate clean semantic markup in the actual stack; never mix WPF/MAUI/Avalonia APIs or declare framework support without inspection. Provide binding names, events, state inputs, accessibility attributes and reusable components. Do not hardcode business logic or pretend mock buttons perform real operations.
- [ ] Use fictional/sanitized examples; retain safe loading/error/permission display and no client secrets or raw engine logs. Clarify missing API/data contract rather than inventing field semantics, status codes or action effects.

## Completion gates
- [ ] RequirementsAvailabilityValidator: Check required approved context and source revision; REQ-01.
- [ ] TargetPlatformValidator: Confirm actual target UI platform and markup dialect; UX-03/UX-07.
- [ ] AccessibilityContrastValidator: Measure applicable contrast and inspect non-color cues; UX-04.
- [ ] ResponsiveLayoutValidator: Review/render representative sizes and overflow; UX-03.
- [ ] MarkupSyntaxValidator: Run approved syntax/preview tooling if required, inspect output; UX-07/QG-06.
- [ ] UIStatesCompletenessValidator: Verify state/action matrix and recovery; UX-05.
- [ ] DesignSystemConsistencyValidator: Check approved tokens/components and consistency; UX-02.
- [ ] UXClarityValidator: Check user journey, criteria mapping, affordances, language and accessible interaction; UX-01/UX-04.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
