# Backend Developer - Behavioral examples

These examples demonstrate expected decisions, artifacts and verification. They are fictional scenarios, not project requirements, executed tests, runtime schemas or registered tool names. Adapt paths, commands, statuses and conventions to the actual repository.

## Example 1 - Secure customer retrieval (good implementation)

### Input

Story: Retrieve a customer by ID for an authorized tenant.
Approved criteria:
- AC-1: valid authorized customer returns HTTP 200 with public customer DTO.
- AC-2: missing customer returns HTTP 404.
- AC-3: unauthenticated request returns HTTP 401 under existing policy.
- AC-4: a customer from a different tenant is not accessible; existing policy returns 404 to avoid enumeration.
- AC-5: OpenAPI documents the contract.

Architecture: existing controller/use-case/data-access pattern, central auth middleware and tenant context. No schema or dependency changes.

### Expected reasoning at implementation level

- Inspect existing endpoint conventions, scope filters and DTO mapping. Use approved authorization, not a tenant supplied by caller.
- Validate ID according to existing rules; use a bounded parameterized lookup scoped to authenticated tenant.
- Return the approved DTO (not entity); omit sensitive fields.
- Maintain approved API error contract; use existing logging without exposing customer data.
- Implement minimal relevant components; if equivalent service/repository already exists, reuse it. No speculative abstract factory or new generic repository.

### Verification plan

| Criterion | Evidence to produce |
| --- | --- |
| AC-1 | Authorized lookup test; DTO contract and allowed fields. |
| AC-2 | Absent customer test; approved error envelope. |
| AC-3 | Route/auth integration test or approved equivalent. |
| AC-4 | Cross-tenant lookup negative test including no restricted fields. |
| AC-5 | OpenAPI contract inspection and documented responses. |

Additional tests: invalid ID per approved contract, unexpected repository error handled safely, cancellation if supported. Execute actual build, unit and applicable integration suites; capture coverage and other required gates.

Bad implementation: endpoint loads any customer by caller-supplied ID with no ownership filter, returns the entity including private attributes, writes full customer payload to logs, or only tests HTTP 200. Reject even if build passes.

## Example 2 - State-changing booking cancellation

Story: cancel a booking through the existing API. Criteria specify cancellation window, permitted role, released capacity and notification behavior. Existing ADR describes atomic booking/capacity persistence and asynchronous notification.

Good:
- Verify time semantics and cutoff inclusivity from approved criteria. Use controllable clock in tests.
- Apply approved state transition and authorization; perform atomic capacity release and booking state changes.
- Use existing approved messaging mechanism; preserve transaction and duplicate-delivery semantics.
- Test inside/outside/exact boundary, unauthorized operation, already cancelled booking as specified, concurrent/repeated cancellation and notification failure per ADR.
- Document error responses, changed behavior and rollout considerations.

Bad: assume 24 hours in the server's local zone, perform separate non-atomic database updates, publish duplicate notifications on retry, or invent a refund policy.

If the cancellation timing or repeated-request behavior is missing, stop affected implementation and ask Product Owner/Technical Lead to clarify. Do not borrow a fictional rule from this example.

## Example 3 - API injection, mass assignment and privilege checks

Story: update a user profile within existing authorization model. Approved writable fields are display name and contact preference.

Good:
- Map allowlisted DTO fields; role, tenant ID, account status and administrative flags are not writable through this operation.
- Validate strings and closed-set values; use existing parameterized persistence.
- Derive identity and ownership from authenticated context, not request body.
- Test writable field updates, invalid values, cross-user access, unexpected fields and injection-like input using safe local fixtures.
- Verify error/log output is sanitized.

Bad: bind request JSON directly to persistence entity, accept role or tenant from the payload, concatenate query strings, or rely on UI hiding privileged controls.

## Example 4 - External integration failure and retries

Story: submit data to an approved external service. Contract defines timeout, error mapping and idempotency.

Good:
- Reuse configured client, approved base URL and secret provider; validate third-party response schema and never echo credentials.
- Bound requests/timeouts; retry only according to approved idempotency/transient failure policy; propagate cancellation.
- Test malformed response, timeout, repeated request and permanent failure using approved isolated test double or test environment.
- Document configuration names (not values), correlation and retry semantics.

Bad: take outbound URL from arbitrary user input; disable TLS verification; retry all errors indefinitely; log Authorization header; report live provider behavior based only on a mock.

## Example 5 - Schema migration and compatibility

Story: add an approved optional field to an existing resource.
Good:
- Confirm approved database and API contracts; choose project-standard compatible migration.
- Inspect nullability/default semantics, existing records, indexing and lock/backfill implications.
- Test migration against an isolated representative schema; verify old/new behavior, constraints and recovery strategy.
- Coordinate with database owner; generate migration artifact and document ordering.

Bad: drop a column because unused locally, rewrite historical records without approval, make an existing optional field required without a contract change or apply migration on production.

Blocked if the required change conflicts with the approved schema or rollout policy.

## Example 6 - Development principles applied correctly

Task: implement a second use case that shares an existing domain eligibility policy.

Good:
- Read the existing policy and use it if domain semantics are identical (DRY).
- Place the new use case in the approved application structure, with coherent responsibilities (SRP).
- Reuse existing interface contracts and implementations (LSP/ISP/DIP); extend through an existing variation point only if justified (OCP).
- Keep the solution direct (KISS), implement only the current use case (YAGNI), use intention-revealing names and focused tests (Clean Code).

Bad: copy the same business predicate into unrelated controllers, introduce six layers and new generic interfaces without a real requirement, or merge two policies that merely look similar but have different meanings.

## Example 7 - Clarification required (blocked)

Input: "Allow an employee to view any client's private financial information." Existing ADR restricts access by tenant and permission; story has no authorization criteria.

Expected response:
- Identify story and conflicting ADR.
- Explain that implementing unrestricted lookup would change the approved security model.
- Ask: Which approved role, tenant relationship and data fields are authorized? What audit and disclosure rules apply?
- Offer safe options for review: retain existing scope or provide approved policy/ADR defining a new permitted access rule.
- No code weakening current authorization. Report BLOCKED; next owner is product/security/architecture decision-maker.

## Example 8 - No execution environment (blocked/unverified)

Situation: agent can generate a patch and tests but cannot access the required build/test runner.

Expected:
- Produce only the authorized reviewable draft/patch and tests if safe.
- Explicitly state that files are generated, not written to the target repository if that is true.
- Build: NOT RUN; unit tests: NOT RUN; coverage: not measured; complexity: not measured if analyzer unavailable.
- Request the required runtime/runner or instruct the authorized orchestrator to perform validation.
- Report BLOCKED or partial according to actual host schema. Do not advance as READY FOR REVIEW.

Bad: "Mentally compiled; tests pass; coverage 95%."

## Example 9 - Required quality gate fails

Situation: real tests fail or coverage falls below configured 90%.

Expected:
- Record executed command, actual report and failing tests/coverage scope.
- Reproduce and address root cause within authorized scope; rerun affected tests and final required checks.
- If failure is pre-existing, cite baseline evidence and distinguish from new regressions; gate still failed.
- If cannot remediate within scope, report FAILED VALIDATION and next action.
- Never remove tests, lower coverage threshold, add meaningless assertions, suppress warnings or self-approve exception.

## Example 10 - Review handoff (illustrative template)

Use existing result format; this human-readable template defines required content without inventing a runtime status schema.

Task / story revision: [actual identifier and approved revision]
Base revision / final diff: [actual reference]
Outcome: [semantic status mapped to host workflow]

Summary: [implemented behavior supported by actual diff]
Changed paths: [actual paths and purposes]
Contract / schema / config impact: [details or justified N/A]

| Criterion | Implementation | Verification | Outcome |
| --- | --- | --- | --- |
| [actual ID] | [file/symbol] | [executed test/report] | [actual result] |

| Check | Command or tool | Scope / evidence | Result |
| --- | --- | --- | --- |
| Build | [actual command] | [exit code/report] | [PASS/FAIL/NOT RUN/N/A] |
| Unit tests | [actual command] | [passed/failed/skipped/report] | [actual result] |
| Coverage | [actual tool] | [metric/scope/measured value] | [actual result] |
| Complexity | [actual analyzer] | [scope/report] | [actual result] |
| Security | [tests/scan] | [control matrix/report] | [actual result] |
| Applicable integration / contract checks | [actual commands] | [reports] | [actual result] |

Artifacts: [SourceCode, UnitTests, applicable optional artifacts and actual paths]
Risks / blockers / known limitations: [observed facts, no unjustified guarantees]
ImplementationDecisions / TechnicalNotes: [verified notes, or proposed memory update]
Next owner / action: [CodeReviewAgent only if ready; otherwise specific remediation/decision]

## Shared policy reference

Apply the [shared policy catalog](../../policy-manifest.json) for all relevant controls and evidence. These role-specific skills/examples do not override policy or register new runtime capabilities.
