---
id: api-security
name: API Security Policy
version: 1.0.0
severity: required
applies_to:
  - architecture
  - backend
  - frontend
  - review
---

# API Security Policy

- Authenticate every non-public endpoint and verify object-level ownership (prevent BOLA/IDOR).
- Enforce strict request schema validation, payload size limits, and explicit allow-lists for mutable fields.
- Apply rate limiting, timeouts, and CORS allow-lists appropriate to the deployment environment.
- Return consistent, structured error responses with accurate HTTP status codes and zero internal leakage.
- Version breaking API contracts explicitly and never silently break existing consumers.
