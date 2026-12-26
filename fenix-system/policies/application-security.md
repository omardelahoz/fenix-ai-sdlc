---
id: application-security
name: Application Security Policy (OWASP)
version: 1.0.0
severity: required
applies_to:
  - architecture
  - backend
  - frontend
  - uiux
  - review
  - devops
---

# Application Security Policy

- Never hardcode credentials, API keys, tokens, or private keys in source code or logs.
- Validate, sanitize, and encode all untrusted inputs at every trust boundary (prevent SQLi, XSS, command injection, path traversal).
- Enforce least privilege and explicit authorization checks on every protected action.
- Use secure defaults: HTTPS/TLS in transit, parameterized queries, CSRF protection, and safe deserialization.
- Never leak stack traces, internal paths, or sensitive PII in end-user error responses.
