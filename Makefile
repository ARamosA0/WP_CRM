GOLANGCI_LINT_VERSION := v2.15.0
# Se puede sobrescribir con un binario instalado: make lint GOLANGCI_LINT=golangci-lint
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: ci fmt-check vet lint arch contract test-unit test-integration test-frontend e2e docker-build smoke adversarial-entrega migrate

ci: fmt-check vet lint arch contract test-unit test-integration test-frontend e2e docker-build smoke adversarial-entrega

fmt-check:
	@out="$$(gofmt -l backend)" || exit 1; \
	if [ -n "$$out" ]; then \
		echo "Archivos sin formato (ejecuta gofmt -w):"; \
		echo "$$out"; \
		exit 1; \
	fi

vet:
	cd backend && go vet ./...

lint:
	cd backend && $(GOLANGCI_LINT) run

# -count=1: la prueba lee el árbol con go list (otro proceso) y la caché de
# go test no ve esos cambios; sin esto un resultado viejo ocultaría violaciones.
arch:
	cd backend && go test -count=1 ./tests/architecture/...

# Compara backend/api/openapi.yaml con las rutas del router (no requiere Docker).
# -count=1: como arch, nunca un resultado de la caché.
contract:
	cd backend && go test -count=1 -run 'OpenAPI' ./cmd/api/

test-unit:
	cd backend && go test -short ./...

# Corre todas las pruebas, incluidas las de integración (requiere Docker).
# -count=1: siempre contra Docker real, nunca un resultado de la caché.
test-integration:
	cd backend && go test -count=1 ./...

# Frontend (app y landing): instalación limpia desde el lockfile, lint, tipos y pruebas.
test-frontend:
	cd frontend && npm ci && npm run lint -w app -w landing && npm run typecheck -w app -w landing && npm test -w app -w landing -- --run

# Extremo a extremo en celular, tablet y PC (requiere Docker y los puertos
# 8080, 4173 y 4174 libres). Ver scripts/e2e.sh.
e2e:
	./scripts/e2e.sh

# Imágenes del perfil full: backend (api, receptor, workers, migrate), app y landing.
docker-build:
	docker compose --profile full build

# Levanta el perfil full y verifica cada proceso desde afuera (requiere los
# puertos 8080, 8081, 8082, 8088 y 8089 libres). Ver scripts/smoke.sh.
smoke:
	./scripts/smoke.sh

# Pruebas adversariales que necesitan las imágenes de compose: las del Hito D
# (SIGTERM, caída de la base, nginx, contenido de las imágenes) y las del
# nginx de la landing. Las que no usan Docker ya corren en test-unit y
# test-integration.
adversarial-entrega:
	cd backend && WACRM_ADVERSARIAL_COMPOSE=1 go test -count=1 ./tests/adversarial/fase0-entrega/ ./tests/adversarial/fase1-landing/

# Aplica las migraciones con MIGRATIONS_DATABASE_URL (ver .env.example).
migrate:
	cd backend && go run ./cmd/migrate
