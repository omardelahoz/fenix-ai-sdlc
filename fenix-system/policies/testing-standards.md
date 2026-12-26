---
id: testing-standards
name: Testing Standards Policy
version: 1.0.0
severity: required
applies_to:
  - backend
  - frontend
  - qa
  - review
---

# Testing Standards Policy

- Every feature and bug fix must include automated tests mapped to its acceptance criteria.
- Cover happy paths, negative/invalid inputs, authorization checks, and boundary values.
- Keep unit tests fast, isolated, and deterministic (no flaky sleeps or external network dependencies).
- Prefer testing observable behavior and contracts over brittle internal implementation details.
- Never weaken assertions or skip failing tests to make a suite pass.
