GOLANGCI_LINT_VERSION := v2.15.0
# Se puede sobrescribir con un binario instalado: make lint GOLANGCI_LINT=golangci-lint
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: ci fmt-check vet lint arch test-unit test-integration migrate

ci: fmt-check vet lint arch test-unit test-integration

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

test-unit:
	cd backend && go test -short ./...

# Corre todas las pruebas, incluidas las de integración (requiere Docker).
# -count=1: siempre contra Docker real, nunca un resultado de la caché.
test-integration:
	cd backend && go test -count=1 ./...

# Aplica las migraciones con MIGRATIONS_DATABASE_URL (ver .env.example).
migrate:
	cd backend && go run ./cmd/migrate
