# Frontend Developer Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Map each acceptance criterion and screen state to implementation and test. Identify controlled input, permission presentation, routing, API schemas, error codes and asynchronous boundaries. Escalate contract mismatch and undefined behavior.
- [ ] Implement idiomatic reusable view components with clear separation of view, API/state and domain concerns according to actual framework. Use typed DTOs, existing design tokens and responsive layout; do not add speculative state management or generic layers.
- [ ] Handle populated/loading/empty/error and applicable success, disabled, offline and permission states. Prevent duplicate submit; avoid optimistic changes unless expressly approved; keep user feedback and focus consistent across asynchronous transitions and stale requests.
- [ ] Use approved API client/auth/session semantics; no hardcoded API keys, production mocks, client-side authorization assumptions or unsafe HTML. Validate semantic input, use context-specific encoding/sanitization when needed, protect CSRF/XSS according to approved contract and platform.
- [ ] For REST/SSE and other real-time integrations follow approved version, payload, reconnection, dedupe, cancellation and lifecycle semantics; clean up subscriptions and resource ownership. Do not invent backend event shapes or retry unsafe mutations.
- [ ] Validate viewport/resizable behavior, long text, keyboard/focus, accessible names, screen-reader and contrast checks; test actual target platform and distinguish automated checks from manual inspection. Measure performance claims on representative scope when required.

## Completion gates
- [ ] UIUXSpecValidator: Check screen specification, target stack, criteria and design tokens; UX-01/UX-07.
- [ ] APIContractValidator: Verify approved schema, error/auth semantics and no incompatible change; API-07.
- [ ] BuildValidator: Run canonical client build/type-check and capture diagnostics; QG-02.
- [ ] ComponentTestValidator: Run component/regression suite and actual configured 80% coverage; TEST/QG-03.
- [ ] AccessibilityValidator: Verify configured accessibility controls and actual evidence; UX-04.
- [ ] XSSSecurityValidator: Evaluate XSS/CSRF, sensitive data, DTO and unsafe content handling; SEC-02 to SEC-05/API-03.
- [ ] ResponsiveLayoutValidator: Render/inspect representative sizes and state layout; UX-03/UX-05.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
