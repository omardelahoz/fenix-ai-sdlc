---
id: dependency-management
name: Dependency Management Policy
version: 1.0.0
severity: required
applies_to:
  - architecture
  - backend
  - frontend
  - devops
  - review
---

# Dependency Management Policy

- Prefer the standard library before adding third-party dependencies.
- Pin dependency versions via lockfiles (`go.sum`, `package-lock.json`, etc.) for reproducible builds.
- Avoid unmaintained, bloated, or license-incompatible packages.
- Keep dependencies scoped and remove unused packages promptly.
