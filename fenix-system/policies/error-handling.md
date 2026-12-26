---
id: error-handling
name: Error Handling Policy
version: 1.0.0
severity: required
applies_to:
  - backend
  - frontend
  - database
  - review
  - devops
---

# Error Handling Policy

- Handle every error explicitly; never silently ignore returned errors or empty catch blocks.
- Wrap errors with actionable context as they cross layer boundaries without duplicating log noise.
- Distinguish expected domain/validation errors (4xx) from unexpected infrastructure faults (5xx).
- Apply bounded retries with backoff only on idempotent, transient failures; fail fast on permanent errors.
- Always release resources (files, connections, locks, timers) on both success and failure paths.
