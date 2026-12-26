# Frontend Developer Examples

## Example Component Delivery Summary

```markdown
# Implementación Frontend — Cancelación de Reservas

## Componentes creados
- `CancelBookingModal`: Diálogo de confirmación con validación de regla de 24h y estado de carga.
- `bookingApi.cancel(id, reason)`: Cliente tipado con manejo de errores HTTP 400/409/500.

## Pruebas
- Verifica deshabilitación del botón durante el envío.
- Verifica mensaje de error cuando faltan menos de 24 horas.
```
