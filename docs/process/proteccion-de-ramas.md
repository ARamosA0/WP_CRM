# Protección de ramas

`main` y `dev` se protegen igual:

- **PR obligatorio:** no se puede hacer push directo, tampoco el administrador (`enforce_admins`).
- **Checks en verde:** `backend`, `frontend`, `e2e` y `docker`, los jobs de `.github/workflows/ci.yml`. La rama del PR debe estar al día con su base (`strict`).
- **Sin force-push y sin borrar la rama.**
- **Sin aprobaciones obligatorias:** hoy hay un solo desarrollador, y GitHub no deja aprobar el propio PR. Cuando haya más personas, se sube `required_approving_review_count` a 1.

El repositorio es público, así que la protección de ramas está disponible sin plan pago.

## Aplicar

Lo aplica el dueño del producto, con una sesión de `gh` que tenga permiso de administración sobre el repositorio (`gh auth status`). Corre una vez por rama:

```bash
for rama in main dev; do
  gh api -X PUT "repos/ARamosA0/WP_CRM/branches/$rama/protection" \
    -H "Accept: application/vnd.github+json" \
    --input - <<'JSON'
{
  "required_status_checks": {
    "strict": true,
    "checks": [
      { "context": "backend" },
      { "context": "frontend" },
      { "context": "e2e" },
      { "context": "docker" }
    ]
  },
  "enforce_admins": true,
  "required_pull_request_reviews": {
    "dismiss_stale_reviews": true,
    "required_approving_review_count": 0
  },
  "restrictions": null,
  "required_linear_history": false,
  "allow_force_pushes": false,
  "allow_deletions": false,
  "required_conversation_resolution": true
}
JSON
done
```

Los checks deben haber corrido al menos una vez en el repositorio para que GitHub los ofrezca. Ya corren en cualquier PR hacia `dev` o `main`.

## Verificar

```bash
gh api repos/ARamosA0/WP_CRM/branches/dev/protection \
  --jq '{checks: [.required_status_checks.checks[].context], admins: .enforce_admins.enabled, force_push: .allow_force_pushes.enabled}'
```

Debe mostrar los cuatro checks, `admins: true` y `force_push: false`.

## Quitar (solo en una emergencia)

```bash
gh api -X DELETE repos/ARamosA0/WP_CRM/branches/<rama>/protection
```

Después se vuelve a aplicar con el comando de arriba.
