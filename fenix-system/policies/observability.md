---
id: observability
name: Observability Policy
version: 1.0.0
severity: recommended
applies_to:
  - architecture
  - backend
  - devops
  - review
---

# Observability Policy

- Emit structured logs (key-value / JSON) with correlation or trace IDs across requests and async jobs.
- Never log secrets, passwords, access tokens, or raw sensitive PII.
- Expose health (`/healthz`) and readiness checks for deployable services.
- Track key operational metrics: latency, throughput, error rate, and saturation.
