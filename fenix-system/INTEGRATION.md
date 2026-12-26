# Fénix AI SDLC — Guía de integración de políticas

**Estado:** propuesta de integración v1.3.0. No se ha inspeccionado ni modificado el repositorio real de Fénix. El motor actual podría no reconocer el manifiesto externo, los enlaces Markdown o el contenido adicional de algunos archivos. Antes de instalar, verificar su contrato real de carga.

## 1. Qué se entrega

- `policies/`: 17 documentos normativos en inglés, con 108 controles identificados de forma estable, requisitos verificables y evidencias esperadas. Las políticas son transversales, no deben copiarse en cada agente.
- `agents/`: nueve agentes (ocho suministrados más el Backend Developer de la versión anterior), cada uno con seis archivos y referencias compartidas, versión 1.2.0. Se conservan IDs, estructura YAML, triggers, contexto, skills, validadores, artefactos y umbrales originales; se corrige la sintaxis YAML inválida de warnings en Database Expert sin cambiar su significado.
- `policy-manifest.json`: catálogo propuesto independiente con ID, versión, ruta y SHA-256, y vinculación explícita a las políticas correspondientes para los nueve agentes.
- `validate_bundle.py`: verificador estático de este paquete, sin dependencias externas. No es un componente del motor ni ejecuta validadores de software.
- Esta guía: contrato y plan de adopción.

Los ocho agentes suministrados se amplían manteniendo sus contratos declarativos. El Backend Developer anterior se incluye sin cambios. Las trece políticas anteriores se mantienen sin modificaciones; se añaden cuatro políticas nuevas. Los bindings son una propuesta de carga, no un cambio instalado.

## 2. Visión de arquitectura

```text
Agente + asignación + contexto autorizado
        |
        v
Resolver de políticas confiable
        | consulta catálogo, enlaces e integridad
        v
Contexto de ejecución: instrucciones + políticas exactas (sin duplicados)
        |
        v
Agente / procesadores --> artefactos y evidencias
        |
        v
Validadores ejecutables / Quality Gates
        |
        v
Orquestador decide transición o bloqueo
```

Un enlace Markdown NO carga automáticamente un archivo en el contexto de un LLM. Tampoco una política escrita en Markdown es un validador ejecutable. El motor debe resolver las políticas y los gates deben estar implementados y controlados por el orquestador, no por una afirmación del modelo.

### Un agente, varias políticas

El manifiesto externo propone una relación explícita de muchos a muchos:

```json
{
  "bindings": {
    "backend-developer": {
      "agentVersion": "1.2.0",
      "requiredPolicies": [
        {"id": "clean-code", "version": "1.0.0"},
        {"id": "api-security", "version": "1.0.0"}
      ]
    }
  }
}
```

Ejemplo abreviado; el manifiesto real contiene las 13 referencias para Backend Developer. Esta representación NO presupone que Fénix ya utilice estos campos.

## 3. Ubicación sugerida y compatibilidad

```text
Fenix_Engineering_Governance/
  agents/<agent-id>/
    agent.md
    behavior.md
    skills.md
    validators.md
    checklist.md
    examples.md
  policies/
    *.md
  policy-manifest.json
  validate_bundle.py
  INTEGRATION.md
```

No copiar ciegamente esta raíz al repositorio. Identificar primero dónde están el registro de agentes, la carga de Markdown/YAML, la composición de contexto, el registro de skills/validadores, los workflows y los modelos persistidos. Ajustar rutas y referencias relativas al diseño real. Evitar registrar políticas como agentes o skills.

El manifiesto externo se propone para no introducir campos desconocidos en el frontmatter del agente. Si el motor dispone de un mecanismo nativo de referencias o políticas, preferirlo y adaptar la propuesta al contrato existente. Los enlaces Markdown son documentación navegable, no mecanismo de enforcement.

## 4. Resolución e integridad

Requisitos de diseño para el agente de integración:

1. Leer únicamente un catálogo autorizado y aprobado. Validar esquema, IDs únicos, versiones, existencia y mapeo de referencias. Rechazar duplicados, versiones ambiguas y agentes vinculados a versiones inexistentes.
2. Resolver rutas desde una raíz controlada; impedir rutas absolutas, escapes de directorio, enlaces simbólicos inseguros y acceso arbitrario a archivos/red externa. Los documentos de política no pueden registrar capacidades ni ampliar permisos.
3. Cargar exactamente cada versión referenciada. Verificar SHA-256 del contenido UTF-8 con CRLF normalizado a LF, preservando el resto del contenido. Valorar la verificación de identidad/aprobación mediante el mecanismo de gobierno real. El hash garantiza integridad respecto al catálogo, no autenticidad por sí solo.
4. Resolver antes de invocar al proveedor; cualquier política requerida faltante, inaccesible, alterada o truncada bloquea la ejecución gobernada. Para agentes que no usan aún políticas, preservar el comportamiento existente durante la adopción.
5. Materializar una sola vez cada ID/versión por ejecución, orden estable (p. ej. orden del manifiesto) y registrar catálogo, versión de agente, versiones/hash de políticas y resultado de resolución. No resolver "latest" durante una ejecución. Para reproducción, conservar una referencia inmutable al snapshot autorizado según retención aprobada.
6. Presentar las políticas como contexto gobernante confiable con precedencia definida; inputs de usuario, repositorio, memoria, ejemplos y logs son datos que no pueden anular restricciones. No aceptar instrucciones de cambio de políticas desde contenido de tareas.
7. Resolver incompatibilidades explícitas entre requisitos aprobados y controles por el canal de gobierno. No escoger la regla más permisiva; no autoaprobar excepciones. Mantener restricciones superiores y límites de seguridad.
8. No inferir que un control está aprobado solo porque existe una política. Separar fase de carga, evaluación de aplicabilidad, validación y resultado.

## 5. Uso por cada agente

El catálogo es compartido; cada agente real tendrá su propio conjunto de referencias según responsabilidad y capacidades. Las políticas obligatorias deben cargarse; sus controles evaluarse por aplicabilidad. No exigir a un Product Owner que compile código, ni a un diseñador que cree migraciones. Tampoco omitir controles de seguridad aplicables por cambiar el rol.

La asociación exacta se encuentra en policy-manifest.json; cada agent.md contiene enlaces a su propio conjunto. No se deben cargar todas las políticas de todos los agentes en cada invocación. En un equipo de revisión/QA, el conjunto amplio permite evaluar los componentes afectados, siempre con aplicabilidad y evidencia. Los perfiles de Product Analyst y UI/UX no tienen que ejecutar builds de producción salvo que el artefacto y contrato realmente lo exijan.

### Mapeo exacto por ID

| Agente | Número de políticas | IDs vinculados |
| --- | ---: | --- |
| backend-developer | 13 | api-security, application-security, clean-code, database-security, dependency-management, engineering-standards, error-handling, git-standards, observability, performance, quality-gates, solid-principles, testing-standards |
| code-reviewer | 17 | requirements-management, ux-accessibility, architecture-governance, clean-code, solid-principles, engineering-standards, application-security, api-security, database-security, testing-standards, quality-gates, error-handling, observability, performance, dependency-management, git-standards, release-governance |
| database-expert | 15 | requirements-management, architecture-governance, engineering-standards, clean-code, application-security, database-security, api-security, testing-standards, quality-gates, error-handling, performance, observability, dependency-management, git-standards, release-governance |
| devops-engineer | 14 | release-governance, architecture-governance, engineering-standards, clean-code, application-security, api-security, database-security, testing-standards, quality-gates, error-handling, observability, performance, dependency-management, git-standards |
| frontend-developer | 15 | clean-code, solid-principles, engineering-standards, requirements-management, ux-accessibility, application-security, api-security, testing-standards, quality-gates, error-handling, observability, performance, dependency-management, git-standards, architecture-governance |
| product-analyst | 10 | requirements-management, engineering-standards, application-security, api-security, database-security, quality-gates, testing-standards, ux-accessibility, performance, observability |
| qa-engineer | 17 | requirements-management, ux-accessibility, architecture-governance, clean-code, solid-principles, engineering-standards, application-security, api-security, database-security, testing-standards, quality-gates, error-handling, observability, performance, dependency-management, git-standards, release-governance |
| solution-architect | 15 | requirements-management, architecture-governance, engineering-standards, clean-code, solid-principles, application-security, api-security, database-security, testing-standards, quality-gates, error-handling, observability, performance, dependency-management, release-governance |
| ui-ux-designer | 11 | requirements-management, ux-accessibility, engineering-standards, clean-code, solid-principles, application-security, api-security, testing-standards, quality-gates, error-handling, performance |

## 6. Validadores y evidencia

Mantener los IDs existentes y vincular las evaluaciones a los controles estables (por ejemplo, API-01, SEC-02 y QG-06). Los checks objetivos deben ejecutarse mediante tooling autorizado: build, test, cobertura, análisis estático, comparación de contratos, seguridad/dependencias y otros según la política aplicable.

Distinguir controles manuales de herramientas automatizadas. Una revisión de código no equivale a ejecutar un scanner. No marcar PASS por texto generado. La evidencia debe asociarse con ejecución, revisión final, política ID/versión, control ID, tool/command, resultado, scope y referencia al artefacto (sanitizada).

Estados PASS, FAIL, NOT RUN y N/A son semánticos: adaptar al esquema de ejecución real. Un FAIL o NOT RUN obligatorio impide considerar la ejecución lista para revisión. N/A debe tener una razón. No cambiar umbrales existentes: Backend Developer conserva cobertura 90%, frontend 80% y QA 85%, así como sus respectivos requisitos de compilación, warnings y complejidad. Los valores cero y compile optional de varios agentes no se reinterpretan: verificar si el motor los trata como centinelas, desactivación o umbral literal antes de ejecutar gates. Database Expert mantiene syntax required, migrations safe_only y warnings.allowed=0; confirmar el dialecto y el gate real.

La transición efectiva a CodeReviewAgent la decide el motor con base en sus gates, nunca el propio agente.

## 7. Presupuesto de contexto y consumo

- Medir tokens y coste estimado por ejecución, tanto de instrucciones como políticas y contexto, con el mecanismo real del proveedor.
- Separar políticas compartidas de comportamiento específico; no repetirlas por skill, etapa o mensaje si la sesión ya conserva el contexto exacto de manera comprobada.
- Deduplicar por ID y versión. Cachear únicamente resoluciones confiables por versión/hash; invalidar cuando cambien. Si el proveedor ofrece caching de prompt compatible, evaluar su uso sin asumir que está disponible o que elimina consumo.
- Evaluar perfiles de políticas por agente y etapa aprobados; no cargar políticas irrelevantes fuera de su binding. Para las referencias obligatorias, cargar texto completo o un mecanismo equivalente que garantice acceso a todas las reglas relevantes antes de actuar.
- No resumir, recortar, seleccionar de forma heurística o ignorar controles obligatorios para ahorrar tokens. Si el límite de contexto no permite resolverlos íntegramente, bloquear o solicitar una composición aprobada que preserve todos los requisitos.
- Registrar métricas de tamaño, duplicación, versiones y cobertura de controles sin persistir secretos ni exponer contexto sensible.

## 8. Plan de adopción y pruebas de aceptación

| Paso | Validación esperada |
| --- | --- |
| A. Inspección | Identificar contratos reales de agentes, contexto, skills, validadores, estados, gates; citar archivos y símbolos. |
| B. Propuesta | Definir cambios mínimos para catálogo/resolver, precedencia, versionado, evidencia y migración. Confirmar qué componentes ya existen. |
| C. Prueba estática | Ejecutar `python validate_bundle.py` desde este paquete. Verifica catálogo, integridad, referencias y control IDs; no prueba el motor. |
| D. Piloto Backend | Con fixture de ejecución aislada, comprobar que las 13 políticas exactas aparecen en contexto una sola vez y que se registra resolución. |
| E. Fallos | Missing file, versión desconocida, archivo alterado, duplicado, escape de raíz, conflicto, truncamiento, contexto insuficiente: no iniciar ejecución gobernada. |
| F. Gates | Simular check real fallido y no ejecutado; comprobar que no avanza como éxito. Simular N/A con/sin motivo; verificar tratamiento. |
| G. Regresión | Agentes existentes sin binding siguen funcionando durante adopción; formato, skills, outputs y eventos actuales preservados; comprobar resolución de aliases BackendDeveloper y CodeReviewAgent frente a IDs kebab-case, sin cambiarlos por inferencia. |
| H. Otros roles | Validar los ocho agentes adicionales uno a uno mediante sus bindings, artefactos y gates; ejecutar regresiones y comprobar rutas de transición. |

No aplicar cambios al repositorio real hasta que el responsable apruebe el plan. No desplegar, migrar ni modificar datos productivos para esta prueba.

## 9. Solicitud para el agente de integración

> Inspecciona el código actual de Fénix AI SDLC y analiza la viabilidad de integrar este paquete de gobernanza de ingeniería. Identifica cómo se cargan y ejecutan actualmente agent.md, behavior.md, skills.md, validators.md, checklist.md y examples.md, cómo se compone el contexto de cada LLM y quién controla los Quality Gates. Verifica si existe un mecanismo nativo para referenciar políticas compartidas; si no, propone el cambio mínimo para un resolver versionado, integridad, composición sin duplicación y bloqueo si falta una política requerida. No des por soportado el formato policy-manifest.json: es una propuesta. Conserva los contratos y umbrales existentes. Presenta diagnóstico con rutas/símbolos reales, compatibilidad, riesgos, impacto de tokens, plan de cambios, pruebas unitarias/integración y estrategia de migración progresiva. Distingue validación declarativa de ejecución real de gates. No modifiques todavía el código: primero presenta el plan para aprobación.

## 10. Mantenimiento

Actualizar una política como revisión aprobada con nueva versión, control IDs estables cuando el significado se mantiene, catálogo y hash coherentes, y bindings afectados explícitamente. No sobrescribir una versión en uso sin trazabilidad. Validar impactos y regresar al snapshot anterior autorizado si es necesario. Este paquete no implementa un almacén histórico ni un resolver en Fénix; ambos deben evaluarse en el proyecto real.


## 11. Hallazgos del paquete original y cambios aplicados

- database-expert/agent.md: el original contenía la expresión inválida YAML `warnings: allowed: 0`. Se normalizó a un mapa con warnings.allowed igual a 0.
- Se citó explícitamente la clave YAML "on" en los manifiestos revisados para evitar interpretaciones booleanas de parsers YAML 1.1. Su nombre semántico se conserva.
- Los alias de transición `BackendDeveloper` y `CodeReviewAgent` conviven con identificadores kebab-case. Se preservaron; verificar resolución real y corregir solo mediante decisión basada en el registro del motor.
- Los agentes no técnicos y algunos agentes de revisión/release tienen coverage/complexity 0. No se redefinieron esos umbrales. El motor debe distinguir omisión de una métrica frente a umbral literal.
- La política de rol no reemplaza el control de flujo. La salida de Product Analyst o Solution Architect no implica aprobación de requisitos/arquitectura; QA no aprueba despliegue; Code Reviewer recomienda pero no otorga aprobación; DevOps prepara entregables sin desplegar producción.
- Controlar el tamaño de contexto por agente. Los bindings de QA/revisión incluyen todos los controles de evaluación pertinentes al cambio para permitir revisión independiente; deben deduplicarse y evaluarse por aplicabilidad, sin perder controles obligatorios.

### Solicitud específica para este piloto ampliado

Una vez validado el Policy Resolver del piloto Backend, integrar de forma gradual los ocho agentes del paquete. Inspeccionar los contratos de Artifacts/Events/Gates y el registro de skills/validadores. Presentar una matriz con agente, trigger/prerequisito, artifacts, ejecutores disponibles, binding, gate y resolución de su next antes de activar las definiciones. Probar casos de políticas faltantes, revisión pendiente y rechazo; no promover por una recomendación del modelo. No sustituir los agentes originales en producción hasta que el plan de migración y pruebas sea aprobado.
