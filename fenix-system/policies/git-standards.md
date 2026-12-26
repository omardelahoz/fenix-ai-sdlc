---
id: git-standards
name: Git Standards Policy
version: 1.0.0
severity: required
applies_to:
  - all
---

# Git Standards Policy

- Never commit directly to protected `main`; use focused feature/fix branches and Pull Requests.
- Write concise Conventional Commits (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`).
- Keep commits atomic and never commit build binaries, `.env` secrets, or local runtime caches.
- Ensure linting, build, and automated tests pass before pushing changes.
