# DevOps & Release Engineer Checklist

## Before Packaging
- [ ] Code review and QA evidence approved
- [ ] Target runtime and environment variables identified

---

## During Packaging
- [ ] Reproducible build steps documented
- [ ] Non-root container / least-privilege runtime configured
- [ ] Health check endpoint and smoke test included
- [ ] Zero hardcoded secrets (`.env.example` only)
- [ ] Rollback procedure explicitly written

---

## Before Completion
- [ ] Release notes clearly list new features, fixes, and operational impact
- [ ] Runbook ready for deployment gate approval
