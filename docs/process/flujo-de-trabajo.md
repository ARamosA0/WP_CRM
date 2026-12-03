# Flujo de trabajo obligatorio por hito

Copiado de `docs/superpowers/plans/2026-11-30-plan-maestro.md` §3. Si cambia allá, se actualiza aquí.

1. **Crear el worktree** desde `dev` con el skill `using-git-worktrees`: `.worktrees/<nombre>` en la rama `feature/<nombre>`.
2. **TDD por tarea** (skill `test-driven-development`): prueba que falla → código mínimo → prueba que pasa → commit.
3. **No modificar ni borrar pruebas existentes** sin preguntar al dueño del producto. Si una parece incorrecta, se detiene el trabajo y se pregunta.
4. **Interfaces** con el skill `frontend-design`.
5. **`make ci` en verde** localmente.
6. **Pruebas adversariales:** se lanza otro agente con el protocolo de `docs/process/adversarial-testing.md`. Si encuentra fallas, se corrigen con TDD (la prueba adversarial roja es la prueba que falla) y se vuelve a correr `make ci`.
7. **Push y PR** `feature/*` → `dev`, con el reporte adversarial y el resultado de `make ci` en la descripción. GitHub Actions vuelve a correr el pipeline.
8. **QA manual** de la fase en staging (celular, tablet y PC) antes del PR de liberación `dev` → `main`.
