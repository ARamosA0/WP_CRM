#!/usr/bin/env bash
# Prueba de humo de los contenedores (Tarea 21): construye las imágenes,
# levanta el perfil `full` de docker compose (db, mailpit, migrate, api,
# receptor, workers, app y landing) y verifica desde el host:
#
#   - migrate termina con código 0.
#   - :8080, :8081 y :8082 /healthz (api, receptor, workers) → 200 {"status":"ok"}.
#   - :8088/ y :8088/hoy (nginx y el fallback de la SPA) → 200 con <div id="root">.
#   - :8088/api/auth/me → 401 auth.required: nginx pasa /api a la api.
#   - :8089/ y sus páginas legales → 200 sin <script>; una ruta que no
#     existe → 404 (la landing es HTML estático, no una SPA).
#
# Las imágenes son distroless (sin curl ni shell), así que no se usan los
# healthchecks de compose: se consulta desde el host hasta que respondan.
#
# Al terminar, también si falla, borra los contenedores del perfil full que
# levantó y detiene db y mailpit solo si los levantó él. Los volúmenes (los
# datos de la base) se conservan.
#
#   scripts/smoke.sh
#   SMOKE_TIMEOUT=180 scripts/smoke.sh   # segundos por verificación (90 por defecto)
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

timeout_s="${SMOKE_TIMEOUT:-90}"
full_services=(migrate api receptor workers app landing)
base_services=(db mailpit)
# Puertos que publica el perfil full: deben estar libres.
full_ports=(8080 8081 8082 8088 8089)
# Puertos de db y mailpit: solo importan si este script los levanta.
declare -A base_ports=([db]="5432" [mailpit]="1025 8025")

work="$(mktemp -d)"
started_full=()
started_base=()

compose() {
  docker compose --profile full "$@"
}

cleanup() {
  local status=$?
  trap - EXIT
  if ((${#started_full[@]})); then
    echo "smoke: borrando ${started_full[*]}" >&2
    compose rm --force --stop "${started_full[@]}" >/dev/null 2>&1 || true
  fi
  # Si db o mailpit ya corrían para desarrollo, siguen corriendo.
  if ((${#started_base[@]})); then
    echo "smoke: deteniendo ${started_base[*]}" >&2
    compose stop "${started_base[@]}" >/dev/null 2>&1 || true
  fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# fail MENSAJE [SERVICIO...]: dice qué falló, muestra las últimas 50 líneas
# del log de cada servicio indicado (antes de que cleanup borre los
# contenedores) y termina con 1.
fail() {
  local msg=$1 svc
  shift
  echo "smoke: FALLÓ: $msg" >&2
  for svc in "$@"; do
    echo "--- últimas 50 líneas de $svc (docker compose --profile full logs) ---" >&2
    compose logs --no-color --tail 50 "$svc" >&2 || true
  done
  exit 1
}

port_busy() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

# has NOMBRE LISTA: LISTA tiene NOMBRE en una línea.
has() {
  grep -qxF -- "$1" <<<"$2"
}

# body_ok MODO ESPERADO ARCHIVO: MODO es exact (igual, con o sin salto de
# línea final) o contains.
body_ok() {
  local mode=$1 want=$2 file=$3
  case $mode in
    exact) cmp -s "$file" <(printf '%s' "$want") || cmp -s "$file" <(printf '%s\n' "$want") ;;
    contains) grep -qF -- "$want" "$file" ;;
    *) fail "body_ok: modo desconocido $mode" ;;
  esac
}

# check NOMBRE "SERVICIOS" URL ESTADO MODO ESPERADO: consulta URL hasta que
# responda ESTADO con el cuerpo esperado o pasen timeout_s segundos.
check() {
  local name=$1 services=$2 url=$3 want_status=$4 mode=$5 want=$6
  local deadline=$((SECONDS + timeout_s)) status="" body="$work/body"
  while :; do
    : >"$body"
    status="$(curl -sS -o "$body" -w '%{http_code}' --max-time 5 "$url" 2>"$work/curl.err")" || status="000"
    if [[ $status == "$want_status" ]] && body_ok "$mode" "$want" "$body"; then
      echo "smoke: ok    $name"
      return 0
    fi
    if ((SECONDS >= deadline)); then
      local detail
      if [[ $status == 000 ]]; then
        detail="sin respuesta ($(tr -d '\n' <"$work/curl.err"))"
      else
        detail="respondió $status con cuerpo: $(head -c 300 "$body")"
      fi
      # shellcheck disable=SC2086 # services es una lista separada por espacios.
      fail "$name: GET $url debía responder $want_status ($mode '$want') en ${timeout_s}s; $detail" $services
    fi
    sleep 1
  done
}

wait_migrate() {
  local deadline=$((SECONDS + timeout_s)) state="" code=""
  while :; do
    read -r state code < <(compose ps -a --format '{{.State}} {{.ExitCode}}' migrate) || true
    if [[ $state == exited ]]; then
      [[ $code == 0 ]] && { echo "smoke: ok    migrate terminó con 0"; return 0; }
      fail "migrate terminó con código $code" migrate
    fi
    ((SECONDS < deadline)) || fail "migrate no terminó en ${timeout_s}s (estado: ${state:-sin contenedor})" migrate
    sleep 1
  done
}

# 0. Herramientas y Docker.
command -v curl >/dev/null || fail "falta curl"
docker info >/dev/null 2>&1 || fail "Docker no responde: inícialo y vuelve a intentar"

# 1. compose define el perfil full, y sus servicios no arrancan sin él (el
#    `docker compose up` de desarrollo solo levanta db y mailpit).
full_list="$(compose config --services)" || fail "docker compose --profile full config falló"
dev_list="$(docker compose config --services)" || fail "docker compose config falló"
for svc in "${full_services[@]}"; do
  has "$svc" "$full_list" || fail "docker-compose.yml no define el servicio '$svc' del perfil full"
  if has "$svc" "$dev_list"; then
    fail "el servicio '$svc' debe ir solo en el perfil full: \`docker compose up\` de desarrollo no debe levantarlo"
  fi
done

# 2. Puertos libres.
for port in "${full_ports[@]}"; do
  if port_busy "$port"; then
    fail "el puerto $port está ocupado; detén lo que lo usa y vuelve a intentar"
  fi
done
running="$(compose ps --status running --services)"
to_start_base=()
for svc in "${base_services[@]}"; do
  has "$svc" "$running" && continue
  for port in ${base_ports[$svc]}; do
    if port_busy "$port"; then
      fail "el puerto $port (de $svc) está ocupado por otro proceso, quizá otra copia del proyecto con docker compose; detenlo y vuelve a intentar"
    fi
  done
  to_start_base+=("$svc")
done
to_start_full=()
for svc in "${full_services[@]}"; do
  has "$svc" "$running" || to_start_full+=("$svc")
done

# 3. Construir y levantar. Desde aquí cleanup apaga lo que no corría antes.
started_base=("${to_start_base[@]}")
started_full=("${to_start_full[@]}")
echo "smoke: construyendo y levantando el perfil full…"
if ! compose up -d --build; then
  fail "docker compose --profile full up -d --build falló" "${full_services[@]}"
fi

# 4. Verificaciones desde el host.
wait_migrate
check "api /healthz" api http://localhost:8080/healthz 200 exact '{"status":"ok"}'
check "receptor /healthz" receptor http://localhost:8081/healthz 200 exact '{"status":"ok"}'
check "workers /healthz" workers http://localhost:8082/healthz 200 exact '{"status":"ok"}'
check "app /" app http://localhost:8088/ 200 contains '<div id="root">'
check "app /hoy (fallback de la SPA)" app http://localhost:8088/hoy 200 contains '<div id="root">'
check "app /api/auth/me (proxy a la api)" "app api" http://localhost:8088/api/auth/me 401 contains '"auth.required"'
check "landing /" landing http://localhost:8089/ 200 contains 'Crear cuenta gratis'
check "landing /privacidad" landing http://localhost:8089/privacidad 200 contains 'Política de privacidad'
check "landing /terminos" landing http://localhost:8089/terminos 200 contains 'Términos y condiciones'
check "landing /eliminacion-de-datos" landing http://localhost:8089/eliminacion-de-datos 200 contains 'Eliminación de datos'
check "landing /no-existe (sin fallback)" landing http://localhost:8089/no-existe 404 contains ''
for path in / /privacidad /terminos /eliminacion-de-datos; do
  curl -sS --max-time 5 -o "$work/page" "http://localhost:8089$path" || fail "landing $path no respondió" landing
  if grep -qi '<script' "$work/page"; then
    fail "landing $path tiene <script>: la landing no lleva JavaScript" landing
  fi
done
echo "smoke: ok    landing sin JavaScript"

echo "smoke: todo bien"
