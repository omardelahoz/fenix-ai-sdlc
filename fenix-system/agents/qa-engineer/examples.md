# QA Engineer Examples

## Example Test Evidence Report

```markdown
# Informe de Pruebas — Cancelación de Reservas

| ID | Requisito | Escenario | Resultado |
|---|---|---|---|
| TC-001 | US-001 | Cancelar reserva con >24h de antelación | ✅ Pass |
| TC-002 | BR-001 | Intentar cancelar con 2h de antelación (cliente) | ✅ Pass (HTTP 409) |
| TC-003 | US-001 | Cancelar dos veces la misma reserva (idempotencia) | ✅ Pass |

## Recomendación QA
Apto para revisión técnica y despliegue.
```
