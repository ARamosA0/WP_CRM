# Imagen única del backend con los cuatro procesos: /app/api,
# /app/receptor, /app/workers y /app/migrate. Cada servicio de compose elige
# cuál correr con `command`.
#
# Binarios estáticos (CGO_ENABLED=0): la zona horaria va embebida
# (time/tzdata en platform/config) y la imagen final no trae shell.

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/receptor ./cmd/workers ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
USER nonroot:nonroot
