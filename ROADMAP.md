# 🗺️ Fénix AI SDLC - Roadmap

> Plan de implementación por fases

## 📊 Visión General

Fénix es un sistema complejo con múltiples capas interdependientes. Este roadmap divide la implementación en fases lógicas, comenzando por el Kernel (fundación) y construyendo hacia arriba.

**Estrategia:** Bottom-up - Del Kernel hacia las capas superiores

```text
Fase 1: Kernel (SPEC-000) → Fase 2: Language System (SPEC-300) → 
Fase 3: Engineering Runtime (SPEC-100) → Fase 4: Compiler Host (SPEC-400) →
Fase 5: Integración & CLI
```

## 🎯 Fase 1: Kernel Foundation (SPEC-000) ✅ COMPLETADO

**Objetivo:** Establecer el núcleo del sistema operativo de ingeniería.

### Fase 1.1: Core Data Structures ✅ COMPLETADO
- [x] Implementar `ExecutionPackage` (PCB inmutable)
- [x] Implementar `ExecutionHandle` (estado mutable)
- [x] Implementar `PackageMetadata`
- [x] Implementar `TaskDescriptor`
- [x] Implementar `ExecutorDescriptor`
- [x] Implementar `ExecutionSnapshot`
- [x] Implementar `ExecutionPolicies`
- [x] Implementar `ResourceAllocation`
- [x] Implementar `Contracts`

**Archivos:** `core/pkg/contracts/execution.go`, `core/pkg/contracts/execution_handle.go`, `core/pkg/contracts/execution_test.go`

**Especificaciones:** [SPEC-001](fenix-docs/spec/series-000/001-execution-package.md)

### Fase 1.2: Kernel API Contracts ✅ COMPLETADO
- [x] Implementar interfaz `Kernel`
- [x] Implementar `MemoryManager`
- [x] Implementar `ExecutionManager`
- [x] Implementar `StateMachine`
- [x] Implementar `ContextModel`

**Archivos:** `core/pkg/contracts/kernel.go`

**Especificaciones:** [SPEC-003](fenix-docs/spec/series-000/003-kernel-api-contracts.md)

### Fase 1.3: Kernel State Machine ✅ COMPLETADO
- [x] Implementar estados del Kernel
- [x] Implementar transiciones de estado
- [x] Implementar validación de invariantes
- [x] Implementar recuperación de fallos

**Archivos:** `core/internal/kernel/state_machine.go`

**Especificaciones:** [SPEC-004](fenix-docs/spec/series-000/004-kernel-state-machine.md)

### Fase 1.4: Testing del Kernel ✅ COMPLETADO
- [x] Unit tests para todas las estructuras
- [x] Integration tests para state machine
- [x] Tests de inmutabilidad
- [x] Tests de concurrencia (race detector)

**Archivos:** `core/internal/kernel/kernel_test.go`, `core/internal/kernel/execution_manager_test.go`, `core/internal/kernel/concurrency_test.go`

**Hitos:**
- ✅ Kernel puede crear y validar ExecutionPackages
- ✅ Kernel puede gestionar ciclos de vida
- ✅ Kernel puede detectar invariant violations
- ✅ Kernel maneja concurrencia correctamente

### Fase 1.5: Implementaciones del Kernel ✅ COMPLETADO
- [x] Implementar `FenixKernel` (Kernel principal)
- [x] Implementar `ExecutionManagerImpl` (gestión de handles)
- [x] Implementar `MemoryManagerImpl` (gestión de cache L0)
- [x] Implementar `StateMachineImpl` (máquina de estados)
- [x] Implementar `Scheduler` (planificador de tareas)

**Archivos:** `core/internal/kernel/kernel.go`, `core/internal/kernel/execution_manager.go`, `core/internal/kernel/memory_manager.go`, `core/internal/kernel/state_machine.go`, `core/internal/kernel/scheduler.go`

### Fase 1.6: Integración con Providers ✅ COMPLETADO (BONUS)
- [x] Implementar `ClaudeAdapter` (Anthropic Claude)
- [x] Implementar `AntigravityAdapter` (Antigravity platform)
- [x] Implementar `OllamaAdapter` (local LLMs)
- [x] Implementar `ProviderFactory` (factory de providers)
- [x] Documentación de integración

**Archivos:** `core/internal/kernel/claude_adapter.go`, `core/internal/kernel/antigravity_adapter.go`, `core/internal/kernel/ollama_adapter.go`, `core/internal/kernel/provider_factory.go`, `fenix-docs/INTEGRATION.md`

### Fase 1.7: CLI Básica ✅ COMPLETADO
- [x] Implementar CLI `fenix init`
- [x] Implementar CLI `fenix execute` (ejecución de demo; pendiente conectar `Scheduler` + `AIProvider` reales en Fase 3)
- [x] Implementar CLI `fenix status`
- [x] Implementar CLI `fenix validate <paths...>` (validación sintáctica y semántica de `.fdl`, `.wdl`, `.pmf`)
- [x] Exponer fachadas públicas `core/pkg/kernel` y `core/pkg/parser` para consumo desde `cmd/fenix`

**Archivos:** `cmd/fenix/main.go`, `core/pkg/kernel/kernel.go`, `core/pkg/parser/parser.go`

---

## 🔤 Fase 2: Language System (SPEC-300) 🟡 EN PROGRESO

**Objetivo:** Implementar el pipeline de compilación para FDL/WDL/PMF.

### Fase 2.1: Lexical System ✅ COMPLETADO
- [x] Implementar `Lexer` sensible a indentación (`NEWLINE`, `INDENT`, `DEDENT`)
- [x] Implementar `Token` types y soporte UTF-8 con tracking de línea/columna/offset
- [x] Implementar manejo de comentarios `#` y slicing exacto de fuente (`Lexer.Slice`)
- [x] Implementar tokenización para FDL
- [x] Implementar tokenización para WDL
- [x] Implementar tokenización para PMF
- [ ] Preservar `Trivia` (comentarios/espacios) adjunta a cada token para formateo/LSP

**Archivos:** `core/internal/parser/lexer/token.go`, `core/internal/parser/lexer/lexer.go`

**Especificaciones:** [SPEC-302](fenix-docs/spec/series-300/302-lexical-system.md)

### Fase 2.2: Parser Engine ✅ COMPLETADO
- [x] Implementar `ParserEngine` genérico (`LL(1)`)
- [x] Implementar `Grammar` interface y helpers en `ParserContext`
- [x] Implementar `FDLGrammar` (soporta `product`, `vision`, `users`, `constraints`, `feature`, `story`, `requirement`, `acceptance`, `architecture`, `tests`, `implementation`, `release`)
- [x] Implementar `WDLGrammar` (soporta `workflow`, `on`, `pipeline`, `stage`, `depends`, `processor`, `policy`, `retry`, `resources`, `fanout`, `gate`)
- [x] Implementar `PMFGrammar` (soporta `processor_manifest` y formato SPEC-105 `processor`, `capabilities`, `contracts`, `inference`)
- [x] Implementar error recovery básico (salto de línea/bloque y acumulación de errores)

**Archivos:** `core/internal/parser/parser.go`, `core/internal/parser/grammar/*.go`

**Especificaciones:** [SPEC-304](fenix-docs/spec/series-300/304-parser-engine.md)

### Fase 2.3: CST/AST (Green/Red Trees) 🟡 PARCIAL
- [x] Prototipo de `GreenNode` (inmutable) y `RedNode` (facade) con `NodePool`
- [ ] Conectar el Parser para construir `SyntaxTree` (CST) real
- [ ] Implementar `SyntaxCanonicalizer`
- [ ] Implementar conversión CST → AST canónico

**Archivos:** `core/internal/parser/cst/cst.go`

**Especificaciones:** [SPEC-303](fenix-docs/spec/series-300/303-green-red-trees.md), [SPEC-305](fenix-docs/spec/series-300/305-syntax-canonicalizer.md)

### Fase 2.4: Symbol System & Binder ✅ COMPLETADO (BASE)
- [x] Implementar `Symbol` types (`core/internal/parser/binder/binder.go`)
- [x] Implementar `SymbolTable` con detección de duplicados entre archivos
- [x] Implementar `Binder` y `Binding` (WDL triggers → pipelines, stages → depends, stages → PMF manifests)
- [x] Implementar resolución de referencias entre archivos (`ValidateWorkspace`)

**Archivos:** `core/internal/parser/binder/binder.go`, `core/pkg/parser/workspace.go`

**Especificaciones:** [SPEC-306](fenix-docs/spec/series-300/306-symbol-system.md), [SPEC-307](fenix-docs/spec/series-300/307-binder.md)

### Fase 2.5: Semantic Analyzer ✅ COMPLETADO (BASE)
- [x] Implementar validación semántica base (`Validate`) para FDL, WDL y PMF
- [x] Detectar duplicados (features, stories, pipelines, stages), stories sin requirements, triggers/depends inválidos y **ciclos en el DAG de WDL**
- [x] Implementar validación estática de contratos `consumes`/`produces` (PMF ↔ WDL) a lo largo del DAG
- [ ] Implementar diagnóstico avanzado con sugerencias/quick-fixes

**Archivos:** `core/internal/parser/validate.go`

**Especificaciones:** [SPEC-308](fenix-docs/spec/series-300/308-semantic-analyzer.md)

### Fase 2.6: Language IR
- [ ] Implementar `CanonicalLanguageIR`
- [ ] Implementar conversión AST → IR
- [ ] Implementar validación de IR

**Especificaciones:** [SPEC-311](fenix-docs/spec/series-300/311-language-ir.md)

### Fase 2.7: Testing del Language System 🟡 PARCIAL
- [x] Tests de lexer y parser para FDL/WDL/PMF
- [x] Golden tests sobre todos los ejemplos reales en `fenix-examples/` (`todo-app.fdl`, `booking-system.fdl`, `feature-development.wdl`, `standard-saas-development.wdl`)
- [x] Tests negativos de errores sintácticos y semánticos (story huérfana, ciclos en WDL)
- [ ] Tests de conversión AST → IR

**Archivos:** `core/internal/parser/parser_test.go`

**Hitos:**
- ✅ FDL puede ser parseado a AST (incluidos ejemplos completos)
- ✅ WDL puede ser parseado a AST (incluidos ejemplos completos)
- ✅ PMF puede ser parseado a AST (incluyendo SPEC-105)
- ✅ Validación semántica base detecta errores y ciclos DAG
- ⬜ AST puede convertirse a Language IR

---

## ⚙️ Fase 3: Engineering Runtime (SPEC-100) 🟡 EN PROGRESO

**Objetivo:** Implementar el pipeline de IRs y los Engineering Processors.

### Fase 3.1: Engineering Runtime IR ✅ COMPLETADO (BASE)
- [x] Implementar interfaz `Processor` (`core/pkg/runtime/processor.go`)
- [x] Implementar `ProcessorRegistry` con fallback genérico (`core/pkg/runtime/registry.go`)

**Especificaciones:** [SPEC-100](fenix-docs/spec/series-100/100-engineering-runtime-ir.md)

### Fase 3.2: Engineering IR Builder ✅ COMPLETADO
- [x] Implementar `EngineeringIR` y `BuildEngineeringIR` (`core/pkg/ir/engineering_ir.go`)
- [x] Implementar normalización JSON determinista y aristas de dependencia
- [x] Implementar hash SHA-256 determinista para invalidación de cache

**Especificaciones:** [SPEC-102](fenix-docs/spec/series-100/102-engineering-ir.md)

### Fase 3.3: Core Processors ✅ COMPLETADO
- [x] Implementar `ProductDiscoveryProcessor` (`DiscoveryProcessor` → `ProductIR`)
- [x] Implementar `RequirementsProcessor` (`RequirementsIR`)
- [x] Implementar `ArchitectureProcessor` (`ArchitectureIR`, conectado a `FenixKernel` + `AIProvider`)
- [x] Implementar `DevelopmentProcessor` (`DevelopmentIR`)

**Archivos:** `core/pkg/runtime/core_processors.go`, `core/pkg/runtime/processor.go`

**Especificaciones:** [SPEC-100](fenix-docs/spec/series-100/100-engineering-runtime-ir.md)

### Fase 3.4: Pipeline Engine ✅ COMPLETADO
- [x] Implementar Vertical Slice `RunBuild` y `RunPipeline` (`core/pkg/runtime/pipeline.go`)
- [x] Implementar `WDLEngine` para grafos WDL con ordenamiento topológico por `depends` y encadenamiento de artefactos (`depends_on`)
- [x] Implementar `fanout` paralelo (`wait-all`, `wait-first`, `quorum`), `retry` y `gate` (suspensión/aprobación)
- [x] Persistir snapshot de ejecución (`workflow-run.json`) y exponer `fenix run <file.wdl>`
- [x] Implementar reanudación persistente de workflows suspendidos en gates (`ResumeWDL` + `fenix approve` / `fenix resume`)

**Especificaciones:** [SPEC-103](fenix-docs/spec/series-100/103-runtime-pipeline-engine.md)

### Fase 3.5: Engineering Artifact Model ✅ COMPLETADO (BASE)
- [x] Implementar `EngineeringArtifact` (SPEC-110 ABI: metadata, relations, hash SHA-256)
- [x] Implementar persistencia JSON en `_fenix/artifacts/`
- [ ] Implementar migraciones de schema y versionado histórico

**Especificaciones:** [SPEC-110](fenix-docs/spec/series-100/110-engineering-artifact-model.md)

### Fase 3.6: Testing del Engineering Runtime ✅ COMPLETADO (BASE)
- [x] Tests deterministas de `EngineeringIR` y hashing (`core/pkg/ir/ir_test.go`)
- [x] Tests E2E del Vertical Slice con `DryRunProvider`, `mockAIProvider` y manejo de fallos (`core/pkg/runtime/runtime_test.go`)
- [x] Tests de pipeline DAG multi-stage WDL (`feature-development.wdl`, `standard-saas-development.wdl`, `quorum`, `wait-first`, `gate`, `retry`) (`core/pkg/runtime/wdl_engine_test.go`)

**Hitos:**
- ✅ FDL puede compilarse a `EngineeringIR` (SPEC-102/110)
- ✅ `ArchitectureProcessor` ejecuta vía `FenixKernel` + `AIProvider` generando `ArchitectureIR` y blueprint Markdown
- ✅ Pipeline DAG completo de WDL ejecutando múltiples Processors en paralelo (`fanout`) y respetando `gates`

---

## 🏠 Fase 4: Compiler Host (SPEC-400) 🟡 EN PROGRESO

**Objetivo:** Implementar el host que orquesta todo el sistema.

### Fase 4.1: Workspace Model ✅ COMPLETADO (BASE)
- [x] Implementar `Workspace` con descubrimiento automático de `.fdl`/`.wdl`/`.pmf` (`core/pkg/host/workspace.go`)
- [x] Implementar `VersionToken` determinista por SHA-256 del contenido del workspace
- [x] Indexar triggers WDL (`TriggerBinding`) y exponer `fenix workspace [dir]`
- [ ] Implementar `Project`, `Module` y grafo de dependencias multi-proyecto

**Especificaciones:** [SPEC-401](fenix-docs/spec/series-400/401-workspace-model.md)

### Fase 4.2: Snapshot Manager
- [ ] Implementar `SnapshotManager`
- [ ] Implementar `WorkspaceSnapshot`
- [ ] Implementar `SnapshotLease`
- [ ] Implementar Copy-on-Write
- [ ] Implementar GC de snapshots

**Especificaciones:** [SPEC-402](fenix-docs/spec/series-400/402-workspace-snapshot-manager.md)

### Fase 4.3: Scheduler
- [ ] Implementar `Scheduler`
- [ ] Implementar `ExecutionPolicy`
- [ ] Implementar `ExecutionPlan`
- [ ] Implementar admission control
- [ ] Implementar dependency resolution

**Especificaciones:** [SPEC-403](fenix-docs/spec/series-400/403-scheduler-architecture.md)

### Fase 4.4: Task Execution Engine
- [ ] Implementar `TaskExecutionEngine`
- [ ] Implementar `WorkerPool`
- [ ] Implementar `ExecutionSession`
- [ ] Implementar `ExecutionAttempt`
- [ ] Implementar fault isolation

**Especificaciones:** [SPEC-404](fenix-docs/spec/series-400/404-task-execution-engine.md)

### Fase 4.5: Event Bus ✅ COMPLETADO (BASE)
- [x] Implementar `EventBus` thread-safe con pub/sub, topic routing y wildcard `"*"` (`core/pkg/host/eventbus.go`)
- [x] Implementar `EventJournal` en memoria (`History()`) y disparo automático de WDL (`CompilerHost.Emit` + `fenix emit`)
- [ ] Implementar políticas QoS persistentes y dead-letter queue

**Especificaciones:** [SPEC-405](fenix-docs/spec/series-400/405-event-bus.md)

### Fase 4.6: Background Services
- [ ] Implementar `BackgroundServicesOrchestrator`
- [ ] Implementar Daemon lifecycle
- [ ] Implementar throttling
- [ ] Implementar core daemons

**Especificaciones:** [SPEC-406](fenix-docs/spec/series-400/406-background-services.md)

### Fase 4.7: VFS & Cache
- [ ] Implementar `VFS` (Virtual File System)
- [ ] Implementar `CacheManager`
- [ ] Implementar estratos de cache
- [ ] Implementar persistencia

**Especificaciones:** [SPEC-408](fenix-docs/spec/series-400/408-file-system-abstraction.md), [SPEC-409](fenix-docs/spec/series-400/409-cache-manager.md)

### Fase 4.8: Supporting Services
- [ ] Implementar `DiagnosticsPipeline`
- [ ] Implementar `NotificationSystem`
- [ ] Implementar `ResourceManager`
- [ ] Implementar `LifecycleManager`
- [ ] Implementar `SessionModel`
- [ ] Implementar `Telemetry`

**Especificaciones:** SPEC-410 a SPEC-416

### Fase 4.9: Testing del Compiler Host
- [ ] Tests de workspace loading
- [ ] Tests de snapshot lifecycle
- [ ] Tests de scheduling
- [ ] Tests de event bus
- [ ] Tests de background services
- [ ] Integration tests completos

**Hitos:**
- ✅ Workspace puede cargar proyectos
- ✅ Snapshots pueden crearse y gestionarse
- ✅ Tasks pueden ser scheduladas
- ✅ Eventos pueden publicarse/suscribirse
- ✅ Sistema puede manejar concurrencia masiva

---

## 🔌 Fase 5: Integración & CLI

**Objetivo:** Crear interfaces de usuario y conectores externos.

### Fase 5.1: CLI ✅ COMPLETADO
- [x] Implementar comandos básicos CLI (`init`, `execute`, `status`)
- [x] Implementar `fenix validate` (soporta archivos y directorios `.fdl`, `.wdl`, `.pmf` + contratos WDL↔PMF)
- [x] Implementar `fenix build` (compila FDL a `EngineeringIR` JSON)
- [x] Implementar `fenix run` y `fenix approve` (ejecuta Vertical Slice FDL o DAG WDL con gates)
- [x] Implementar `fenix new` (wizard interactivo para crear proyecto, `product.fdl`, `workflow.wdl`, `fenix.json` y código inicial desde una idea)
- [x] Implementar `fenix generate` (generación de código real con preview y `--apply` seguro contra path traversal)
- [x] Implementar `fenix workspace`, `fenix emit`, `fenix agents`, `fenix providers`, `fenix lsp` y `fenix ui` (Dashboard Web local en vivo con SSE — [ADR-0019](fenix-docs/adr/0019-web-dashboard-mission-control.md))

### Fase 5.2: AI Adapters & Suscripciones ✅ COMPLETADO
- [x] Implementar `CLIBridgeAdapter` para suscripciones vía CLIs oficiales (`codex-cli`, `claude-cli`, `gemini-cli`, `custom-cli`) — [ADR-0018](fenix-docs/adr/0018-provider-auth-and-subscriptions.md)
- [x] Implementar configuración persistente (`./fenix.json`, `~/.fenix/config.json`) y comando `fenix providers [use ...]`
- [x] Implementar `ClaudeAdapter` (Chat + SSE Streaming)
- [x] Implementar `AntigravityAdapter` (Chat + SSE Streaming)
- [x] Implementar `OllamaAdapter` (local LLMs)
- [x] Implementar `OpenAIAdapter` (Chat + SSE Streaming)
- [x] Implementar `GeminiAdapter` (Chat + SSE Streaming)
- [x] Implementar interfaz `AIProvider` genérica (`core/pkg/contracts/provider.go`) y tests HTTP/CLI (`httptest.Server` + subprocess)

**Especificaciones:** Ver `core/pkg/contracts/provider.go`

### Fase 5.3: LSP Server ✅ COMPLETADO (BASE)
- [x] Implementar LSP server básico sobre stdio (`core/pkg/lsp/` + `fenix lsp`)
- [x] Implementar `textDocument/completion` (FDL, WDL, PMF)
- [x] Implementar `textDocument/hover` (documentación Markdown por keyword)
- [x] Implementar `textDocument/publishDiagnostics` en vivo (`didOpen`/`didChange`/`didSave`)
- [ ] Implementar `textDocument/definition` (go-to-definition entre archivos usando el `Binder`)

### Fase 5.4: Examples & Templates
- [ ] Crear ejemplos completos de FDL
- [ ] Crear ejemplos completos de WDL
- [ ] Crear templates de proyectos
- [ ] Crear documentación de ejemplos

### Fase 5.5: Testing de Integración
- [ ] E2E tests del CLI
- [ ] Tests de adapters
- [ ] Tests de LSP
- [ ] Tests con ejemplos reales

**Hitos:**
- ✅ CLI puede ejecutar comandos básicos
- ✅ AI adapters pueden conectar con providers
- ✅ LSP server puede servir IDE
- ✅ Ejemplos funcionan end-to-end

---

## 🎯 Fase 6: Polish & Production Readiness

**Objetivo:** Optimizar, documentar y preparar para producción.

### Fase 6.1: Performance
- [ ] Benchmarking de componentes críticos
- [ ] Optimización de memory footprint
- [ ] Optimización de latencia
- [ ] Profile-guided optimization

### Fase 6.2: Security
- [ ] Security audit
- [ ] Validación de inputs
- [ ] Sanitización de outputs
- [ ] Rate limiting

### Fase 6.3: Documentation
- [ ] Completar documentación de API
- [ ] Crear tutoriales
- [ ] Crear videos demo
- [ ] Crear sitio web

### Fase 6.4: CI/CD
- [x] Configurar GitHub Actions (`.github/workflows/ci.yml`)
- [x] Automatizar tests (`go vet`, `go test -race`, `fenix validate fenix-examples`)
- [x] Automatizar builds (`cmd/fenix`)
- [ ] Automatizar releases

### Fase 6.5: Monitoring
- [ ] Implementar metrics collection
- [ ] Implementar logging estructurado
- [ ] Implementar tracing
- [ ] Implementar alerting

**Hitos:**
- ✅ Sistema es performante
- ✅ Sistema es seguro
- ✅ Documentación es completa
- ✅ CI/CD automatizado
- ✅ Monitoring operativo

---

## 📈 Progreso Actual

| Fase | Estado | Progreso |
|------|--------|----------|
| **Fase 1: Kernel** | 🟢 Completada (incluye ejecución real con `TaskExecutor`) | 95% |
| **Fase 2: Language System** | 🟢 Lexer + Gramáticas + Binder + Contratos WDL↔PMF + Golden tests | 85% |
| **Fase 3: Engineering Runtime** | 🟢 Completada (4 Core Processors + `WDLEngine` DAG/fanout/gates/resume + Cache SHA-256) | 95% |
| **Fase 4: Compiler Host** | 🟡 `Workspace` + `VersionToken` + `EventBus` + `CompilerHost.Emit` | 30% |
| **Fase 5: Integración & CLI** | 🟢 CLI completo + 10 Providers (Suscripciones/Local/API) + Servidor LSP | 95% |
| **Fase 6: Polish** | 🟡 CI con GitHub Actions configurado | 15% |

**Estado General:** 🟡 **Vertical Slice End-to-End operativo (`fenix validate` / `build` / `run`); listo para WDL Pipeline Engine (DAG + fan-out) y cache por hash**

---

## 🤝 Cómo Contribuir

1. Revisa las fases anteriores y elige una tarea
2. Lee las especificaciones relevantes (SPEC-XXX)
3. Crea una rama: `git checkout -b feat/implementation-task`
4. Implementa siguiendo [DEVELOPER_GUIDE.md](DEVELOPER_GUIDE.md)
5. Crea un PR con referencia a este roadmap

## 📅 Timeline Estimado

**Nota:** Estos son estimados aproximados. El timeline depende de recursos disponibles.

- **Fase 1:** 4-6 semanas
- **Fase 2:** 6-8 semanas
- **Fase 3:** 4-6 semanas
- **Fase 4:** 8-10 semanas
- **Fase 5:** 4-6 semanas
- **Fase 6:** 4-6 semanas

**Total estimado:** 30-42 semanas (7-10 meses)

## 🚀 Hitos Principales

| Hito | Descripción | Fecha Estimada |
|------|-------------|----------------|
| **M1: Kernel MVP** | Kernel funcional con ExecutionPackage | Semana 6 |
| **M2: FDL Parser** | FDL puede parsearse a AST | Semana 14 |
| **M3: IR Pipeline** | Pipeline de IRs funcional | Semana 20 |
| **M4: Host MVP** | Compiler Host básico funcional | Semana 30 |
| **M5: CLI MVP** | CLI puede ejecutar workflows | Semana 36 |
| **M6: v1.0** | Primer release estable | Semana 42 |

---

¿Listo para contribuir? Revisa [DEVELOPER_GUIDE.md](DEVELOPER_GUIDE.md) y elige una tarea pendiente de Fase 2 o Fase 3 🚀
