---
id: quality-gates
name: Quality Gates Policy
version: 1.0.0
severity: required
applies_to:
  - all
---

# Quality Gates Policy

- No stage deliverable is complete unless it satisfies all required outputs and quality checks for its role.
- Critical or High security findings, broken builds, or failing tests must block progression until resolved.
- Architecture changes, breaking API changes, and production deployments require explicit human gate approval.
- Every gate decision (Approve, Request Changes, Reject) must record who decided, when, and why.
