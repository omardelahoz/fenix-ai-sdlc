# UI/UX Designer Examples

## Example 1: Screen Specification + Multi-Platform Transformation

```markdown
# Pantalla: Centro de Aprobaciones

## Objetivo UX
Permitir al revisor inspeccionar una propuesta y tomar una decisión (Aprobar, Solicitar cambios o Rechazar) con contexto completo.

## Estados
- **Populated:** Lista de tarjetas con título, contexto, botón "Revisar" y acciones.
- **Empty:** Mensaje "No tienes aprobaciones pendientes".
- **Loading:** Skeleton de 2 tarjetas.
- **Error:** Banner inline con opción de reintentar.

## Implementación en XAML (WPF / .NET MAUI)
<Border Style="{StaticResource CardStyle}" Padding="16">
  <StackPanel Spacing="10">
    <TextBlock Text="{Binding Title}" FontWeight="Bold" FontSize="16"/>
    <TextBlock Text="{Binding Summary}" TextWrapping="Wrap" Opacity="0.8"/>
    <StackPanel Orientation="Horizontal" Spacing="8">
      <Button Content="Revisar propuesta" Command="{Binding ReviewCommand}"/>
      <Button Content="Solicitar cambios" Command="{Binding RequestChangesCommand}"/>
      <Button Content="Aprobar" Style="{StaticResource PrimaryButton}" Command="{Binding ApproveCommand}"/>
    </StackPanel>
  </StackPanel>
</Border>
```
