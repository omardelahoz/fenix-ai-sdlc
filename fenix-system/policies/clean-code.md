---
id: clean-code
name: Clean Code Policy
version: 1.0.0
severity: required
applies_to:
  - backend
  - frontend
  - database
  - qa
  - review
  - uiux
---

# Clean Code Policy

- Use meaningful, intention-revealing names for files, types, functions, and variables.
- Keep functions small, cohesive, and focused on a single responsibility.
- Prefer early returns and shallow nesting over deeply nested conditionals.
- Eliminate dead code, commented-out blocks, and magic numbers (extract named constants).
- Avoid code duplication (DRY) without introducing premature or obscure abstractions.
- Write comments to explain **why** (non-obvious decisions or invariants), never **what** obvious code does.
