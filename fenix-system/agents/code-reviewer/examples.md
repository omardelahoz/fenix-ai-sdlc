# Code & Security Reviewer Examples

## Example Gate Review Report

```markdown
# Reporte de Revisión — Cancelación de Reservas

## Veredicto Recomendado: ✅ APROBAR (con 1 observación menor)

## Hallazgos
- **Críticos / Altos:** Ninguno.
- **Medio:** Ninguno.
- **Bajo:** Agregar índice compuesto en `(status, scheduled_at)` para futuras consultas de auditoría.

## Verificación de Seguridad
- Sin secretos hardcodeados.
- Control de propiedad verificado (el cliente solo puede cancelar sus propias reservas).
```
