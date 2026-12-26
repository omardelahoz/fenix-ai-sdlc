# Solution Architect Examples

## Example Blueprint Section

```markdown
# Architecture Blueprint — Booking System

## 1. System Components
- **API Gateway / Web Server:** Exposes REST/SSE endpoints and validates JWT tokens.
- **Booking Service:** Owns reservation lifecycle, availability locks, and cancellation policies.
- **Notification Worker:** Dispatches email/push notifications asynchronously.

## 2. ADR-001: Optimistic Locking for Slot Availability
- **Decision:** Use versioned row locking in PostgreSQL to prevent double-booking.
- **Trade-off:** Slightly higher retry rate on extreme contention, zero distributed lock infrastructure.
```
