# Pruebas adversariales

## Cuándo

Antes de **cada** PR `feature/*` → `dev`, después de `/sdd:review` y con `make ci` ya en verde. Va antes de `/sdd:ship`.

## Quién

Otro agente, con contexto limpio y sin acceso al razonamiento de quien implementó. Recibe solo los documentos de la feature (`spec.md`, `sad.md`, `tasks.json`) y el diff.

## Prompt

Se completan los marcadores `{…}` y se entrega tal cual:

```
Eres un ingeniero de QA adversarial. Tu objetivo es ROMPER el cambio descrito, no aprobarlo.
Contexto: docs/features/{SLUG}/spec.md (criterios de aceptación), docs/features/{SLUG}/sad.md
y docs/features/{SLUG}/tasks.json. Diff: `git diff dev...HEAD`.
Reglas:
1. Escribe pruebas NUEVAS solo en backend/tests/adversarial/{SLUG}/ o frontend/app/tests/adversarial/{SLUG}/.
2. No modifiques código de producción ni pruebas existentes.
3. Ataca como mínimo: entradas inválidas o extremas, duplicados y desorden, fugas entre negocios (RLS), concurrencia,
   zonas horarias y horario del negocio, emojis y Unicode, límites de tamaño, sesiones y orígenes.
4. Ejecuta tus pruebas y entrega un reporte: tabla (prueba | ataque | resultado PASA/FALLA | evidencia),
   más las fallas ordenadas por gravedad.
```

Además, el agente puede leer la visión de producto en `docs/superpowers/specs/2026-11-30-wa-crm-design.md` y el mapa de arquitectura en `docs/architecture-map.md`.

## Después

1. Toda prueba adversarial que **falle** es un defecto. Se corrige el **código de producción**, nunca la prueba: con `/sdd:fix <slug>`, o volviendo a `/sdd:implement <slug>` si falta un criterio de aceptación.
2. Las pruebas adversariales se quedan en el suite. Desde ese momento se rigen por la regla general: **nadie las modifica ni las borra sin preguntar al dueño del producto**.
3. Si quien implementó cree que una prueba adversarial exige algo que el diseño no pide, se le pregunta al dueño del producto antes de tocarla.
4. Se vuelve a correr `make ci` hasta que esté en verde.
5. El reporte adversarial se pega en la descripción del PR.
