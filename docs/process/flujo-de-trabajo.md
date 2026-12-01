# Flujo de trabajo: Spec-Driven Development (plugin `sdd`)

Desde el 2026-12-01 el proyecto se desarrolla con **Spec-Driven Development (SDD)**, usando el plugin `sdd`. Reemplaza al flujo anterior, que usaba planes de `writing-plans`.

En SDD cada funcionalidad pasa por etapas fijas. Cada etapa escribe un documento en `docs/features/<slug>/` que lee la siguiente. Si falta el documento previo, la etapa se niega a correr, así que no se puede saltar un paso por accidente.

## Una vez por repositorio

1. **`/sdd:config`:** crea `.claude/sdd.local.md`, que no se versiona. Ajustes del proyecto:
   - `artifact_language: es`: los documentos se escriben en español.
   - `branch_strategy: feature` e `isolation: worktree`: una rama y un worktree por feature (ver abajo).
   - `gate_lint: true`, `gate_vet: true` y `require_integration: always`: el gate de cada tarea corre lint, vet y las pruebas de integración con Docker.
   - `auto_commit: per_task`.
   - Los comandos se autodetectan desde el `Makefile`.
2. **`/sdd:survey`:** mapea el código existente y escribe `docs/architecture-map.md`. Se vuelve a correr cuando el repo se aleja del commit que registra (`reflects_commit`).
3. **`/sdd:roadmap`:** descompone el producto en pasos, dependencias y oleadas paralelas, y escribe `docs/roadmap.md`. La fuente es el diseño de producto, `docs/superpowers/specs/2026-11-30-wa-crm-design.md`. Desde ese momento, `docs/roadmap.md` es la fuente viva del orden de trabajo.
4. **`/sdd:design-system`:** se corre antes de la primera feature con interfaz. Fija la herramienta de dibujo, la postura (primero celular), los tokens y el inventario de componentes en `docs/design-system.md`.
5. **`/sdd:glossary`:** registra los términos del dominio (cliente, venta, lead, coexistencia, permiso…) en `CONTEXT.md`. Se usa cada vez que aparece un término nuevo.

## Por cada feature

Cada paso del roadmap es una feature con un **slug** en kebab-case, que se usa igual en todas las etapas.

1. **Worktree:** rama `feature/<slug>` creada desde `dev`, en `.worktrees/<slug>` (skill `using-git-worktrees`).
2. **Especificación y diseño.** Cada etapa escribe en `docs/features/<slug>/` y hace su propio commit. Entre etapas se usa `/clear`.
   1. `/sdd:specify <slug>`: produce `spec.md`, con las historias y los criterios de aceptación.
   2. `/sdd:clarify <slug>`: cierra o difiere cada ambigüedad del spec.
   3. `/sdd:ux-flows <slug>`: solo si la feature tiene interfaz.
   4. `/sdd:design <slug>`: produce `sad.md` y los ADR.
   5. `/sdd:sequences <slug>`: agrega los flujos de ejecución.
   6. `/sdd:data-model <slug>`: produce el modelo y las migraciones preparadas.
   7. `/sdd:api <slug>`: produce el contrato OpenAPI.
   8. `/sdd:screens <slug>`: solo si la feature tiene interfaz.
   9. `/sdd:tasks <slug>`: produce `tasks.json`.
   10. `/sdd:plan-tests <slug>`: relaciona cada criterio de aceptación con al menos una prueba.
3. **`/sdd:implement <slug>`:** implementa las tareas de `tasks.json`, con el gate y un commit por tarea.
4. **`/sdd:review <slug>`:** revisión independiente del cambio completo contra la especificación.
5. **`make ci` en verde.**
6. **Pruebas adversariales:** las hace otro agente, con el protocolo de `docs/process/adversarial-testing.md`. Si hay fallas, se corrige el código y se vuelve a correr `make ci`.
7. **`/sdd:ship <slug>`:** verifica que la feature funciona de verdad, escribe el changelog y abre el PR `feature/<slug>` → `dev`. El PR incluye el reporte adversarial y el resultado de `make ci`. Nunca hace merge automático.
8. **QA manual** en staging (celular, tablet y PC) antes del PR de liberación `dev` → `main`.

Utilidades que se pueden usar en cualquier momento:

- `/sdd:classify-size`: tamaño y ruta de la feature.
- `/sdd:decide-adr`: decisiones tomadas fuera de `design`.
- `/sdd:fix <slug>`: errores encontrados después.

## Reglas que no cambian

- **Nadie modifica ni borra pruebas existentes sin preguntar antes al dueño del producto.** Esto incluye a los agentes de `sdd`. Agregar pruebas nuevas sí está permitido.
- **`make ci` en verde antes de cualquier push o PR.**
- **Pruebas adversariales con otro agente antes de cada PR.**
- **Interfaces con el skill `frontend-design`** para la dirección visual, sobre el canon de `/sdd:design-system`.
- **Reglas de arquitectura R1–R8** (diseño §7.2), verificadas por `make arch`.

## Documentos anteriores

| Documento | Papel ahora |
|---|---|
| `docs/superpowers/specs/2026-11-30-wa-crm-design.md` | Visión de producto. Es la fuente de `/sdd:roadmap` y `/sdd:specify`. |
| `docs/superpowers/plans/2026-11-30-plan-maestro.md` | Lista de módulos y eventos. El orden de trabajo pasa a `docs/roadmap.md`. |
| `docs/superpowers/plans/2026-11-30-fase-0-cimientos.md` | **Archivado.** Las tareas 1 a 6 ya están hechas. Las tareas 7 a 23 no se ejecutan tal cual: sirven de insumo para las features SDD que las reemplazan. |
