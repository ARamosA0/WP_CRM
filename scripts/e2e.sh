#!/usr/bin/env bash
# Prueba extremo a extremo (Tarea 19): levanta db y mailpit con docker
# compose, aplica las migraciones, arranca la api (:8080), la app con
# `vite preview` (:4173, con proxy de /api a la api) y la landing estática
# (:4174), y corre Playwright en celular, tablet y PC. Al terminar apaga lo
# que levantó, también si falla.
#
#   scripts/e2e.sh                 # todas las pruebas
#   scripts/e2e.sh --project=pc    # los argumentos van a `playwright test`
#
# Los datos quedan en la base local de desarrollo: cada corrida usa correos
# nuevos, así que no choca con lo que ya haya.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

api_port=8080
app_port=4173
landing_port=4174
work="$(mktemp -d)"
started=()
pids=()

cleanup() {
  local status=$?
  for pid in "${pids[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
  for pid in "${pids[@]}"; do
    wait "$pid" 2>/dev/null || true
  done
  # Solo se apagan los servicios que este script levantó: si db ya corría
  # para desarrollo, sigue corriendo.
  if ((${#started[@]})); then
    docker compose stop "${started[@]}" >/dev/null 2>&1 || true
  fi
  if ((status != 0)) && [[ -f "$work/api.log" ]]; then
    echo "--- últimas líneas de la api ---" >&2
    tail -n 40 "$work/api.log" >&2 || true
  fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT INT TERM

fail() {
  echo "e2e: $*" >&2
  exit 1
}

port_busy() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

wait_for() {
  local url=$1 name=$2
  for _ in $(seq 1 120); do
    if curl -fsS -o /dev/null "$url" 2>/dev/null; then
      return 0
    fi
    sleep 0.5
  done
  fail "$name no respondió en $url"
}

for port in "$api_port" "$app_port" "$landing_port"; do
  port_busy "$port" && fail "el puerto $port está ocupado; detén lo que lo usa y vuelve a intentar"
done

# 1. db y mailpit.
for svc in db mailpit; do
  if [[ -z "$(docker compose ps --status running -q "$svc")" ]]; then
    started+=("$svc")
  fi
done
docker compose up -d --wait db mailpit >/dev/null

# 2. Configuración de la api para la app servida en :4173 por http.
export ENV=development
export HTTP_ADDR=":$api_port"
export DATABASE_URL="postgres://app_login:app_login@localhost:5432/wacrm?sslmode=disable"
export MIGRATIONS_DATABASE_URL="postgres://wacrm:wacrm@localhost:5432/wacrm?sslmode=disable"
export PUBLIC_ORIGIN="http://localhost:$app_port"
export COOKIE_SECURE=false
export SMTP_ADDR=localhost:1025
export MAIL_FROM=no-responder@localhost

# 3. Migraciones y api.
(cd backend && go run ./cmd/migrate)
(cd backend && go build -o "$work/api" ./cmd/api)
"$work/api" >"$work/api.log" 2>&1 &
pids+=($!)

# 4. App: build y vite preview (con proxy de /api).
if [[ ! -d frontend/node_modules ]]; then
  (cd frontend && npm ci)
fi
(cd frontend && npm run build -w app >/dev/null)
(cd frontend/app && exec npx vite preview --port "$app_port" --strictPort) >"$work/preview.log" 2>&1 &
pids+=($!)

# 5. Landing: HTML estático; "Crear cuenta gratis" lleva a la app de :4173.
(cd frontend && LANDING_APP_URL="http://localhost:$app_port" npm run build -w landing >/dev/null)
(cd frontend/landing && exec npx vite preview --port "$landing_port" --strictPort) >"$work/landing.log" 2>&1 &
pids+=($!)

wait_for "http://localhost:$api_port/healthz" "la api"
wait_for "http://localhost:$app_port/" "la app"
wait_for "http://localhost:$landing_port/" "la landing"

# 6. Playwright (el navegador se descarga una sola vez).
cd frontend/app
npx playwright install chromium >/dev/null
E2E_BASE_URL="http://localhost:$app_port" E2E_LANDING_URL="http://localhost:$landing_port" npx playwright test "$@"
