---
id: database-security
name: Database Security Policy
version: 1.0.0
severity: required
applies_to:
  - architecture
  - backend
  - database
  - review
  - devops
---

# Database Security Policy

- Always use parameterized queries or prepared statements; never concatenate user input into SQL or query strings.
- Use least-privilege database roles (separate migration/admin credentials from runtime app credentials).
- Encrypt sensitive data at rest and enforce TLS connections in production.
- Require reversible, versioned schema migrations; never run destructive DDL without backup and rollback steps.
- Protect against unbounded queries by enforcing pagination, indexes on filter/join columns, and query timeouts.
