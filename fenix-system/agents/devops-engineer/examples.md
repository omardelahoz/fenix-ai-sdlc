# DevOps & Release Engineer Examples

## Example Release Package Summary

```markdown
# Paquete de Entrega — v1.1.0 (Cancelación de Reservas)

## Notas de Lanzamiento
- Nueva funcionalidad: cancelación de reservas hasta 24 horas antes con notificación automática.

## Variables de Entorno Requeridas
- `DATABASE_URL`: cadena de conexión PostgreSQL.
- `SMTP_HOST`: servidor de correo para notificaciones.

## Plan de Rollback
1. Revertir imagen a `v1.0.0`.
2. Verificar `/healthz` responde HTTP 200.
```
