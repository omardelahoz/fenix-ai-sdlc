---
id: performance
name: Performance Policy
version: 1.0.0
severity: recommended
applies_to:
  - architecture
  - backend
  - frontend
  - database
  - review
---

# Performance Policy

- Avoid N+1 query patterns, unbounded list fetches, and unnecessary synchronous blocking on hot paths.
- Use pagination, streaming, or caching intentionally with clear invalidation rules.
- Set explicit timeouts and cancellation contexts on all network, database, and external CLI calls.
- Measure before optimizing; keep optimizations readable and justified by real bottlenecks.
