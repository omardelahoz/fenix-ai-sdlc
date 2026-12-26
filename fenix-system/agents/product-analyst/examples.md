# Product Analyst Examples

## Example Output Structure

```markdown
# Análisis Funcional — Cancelación de Reservas

## 1. Objetivo de Negocio
Permitir a los clientes cancelar reservas con al menos 24 horas de anticipación, liberando cupos automáticamente y notificando al usuario.

## 2. Historias de Usuario
### US-001: Cancelar reserva dentro de plazo
- **Como** Cliente
- **Quiero** cancelar una reserva activa desde mi panel
- **Para** liberar el horario sin penalización

#### Criterios de Aceptación
- **Dado** que tengo una reserva confirmada para dentro de más de 24 horas
- **Cuando** confirmo la cancelación
- **Entonces** el estado cambia a `Cancelada`, la disponibilidad se libera y recibo confirmación por correo.

## 3. Reglas de Negocio
- **BR-001:** No se permite cancelar con menos de 24 horas de antelación salvo rol Administrador.

## 4. Preguntas de Aclaración
1. ¿Debe existir reembolso automático si la reserva fue pagada en línea?
```
