# Code & Security Reviewer Checklist

## Security (OWASP)
- [ ] No hardcoded credentials, API keys, or tokens
- [ ] All user inputs validated and sanitized (SQLi, XSS, path traversal)
- [ ] Authentication and authorization enforced on every protected operation
- [ ] Error messages do not leak stack traces or internal secrets

---

## Architecture & Quality
- [ ] Implementation matches approved Architecture Blueprint and ADRs
- [ ] Error handling and timeouts properly implemented
- [ ] No race conditions or unclosed resources
- [ ] Tests cover critical paths and edge cases

---

## Gate Summary
- [ ] Clear recommendation (Approve / Request Changes / Reject)
- [ ] Findings grouped by severity with concrete fixes
