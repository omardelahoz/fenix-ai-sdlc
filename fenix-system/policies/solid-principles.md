---
id: solid-principles
name: SOLID Principles Policy
version: 1.0.0
severity: required
applies_to:
  - architecture
  - backend
  - frontend
  - review
---

# SOLID Principles Policy

- **S — Single Responsibility:** Each module, service, or component must have one clear reason to change.
- **O — Open/Closed:** Favor extension through interfaces, composition, or strategy patterns over modifying stable core logic.
- **L — Liskov Substitution:** Implementations of an interface must honor its contract without unexpected panics or narrowed preconditions.
- **I — Interface Segregation:** Keep interfaces small and role-specific rather than monolithic "god" interfaces.
- **D — Dependency Inversion:** Depend on abstractions (interfaces/ports) at architectural boundaries; inject concrete adapters from the composition root.
