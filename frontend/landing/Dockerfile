# Landing: HTML estático servido por nginx. El contexto es la raíz del
# repositorio, porque los precios salen de catalog/plans.json:
#   docker build -f frontend/landing/Dockerfile --build-arg LANDING_APP_URL=https://… .
# Lo que entra al contexto lo dice frontend/landing/Dockerfile.dockerignore.

FROM node:26-alpine AS build
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json frontend/
COPY frontend/app/package.json frontend/app/
COPY frontend/landing/package.json frontend/landing/
RUN cd frontend && npm ci
COPY catalog/ catalog/
COPY frontend/app/src/styles/theme.css frontend/app/src/styles/
COPY frontend/landing/ frontend/landing/
# Dónde corre la app, para "Crear cuenta gratis" e "Ingresar".
ARG LANDING_APP_URL
# Distinto de 0 cuando el build se va a publicar: falla si una página sigue
# provisional o le faltan datos legales.
ARG LANDING_PUBLICAR=0
RUN cd frontend && LANDING_APP_URL="$LANDING_APP_URL" LANDING_PUBLICAR="$LANDING_PUBLICAR" npm run build -w landing

FROM nginx:1.29-alpine
COPY frontend/landing/nginx.conf /etc/nginx/conf.d/default.conf
# Solo la landing: fuera las páginas de ejemplo de la imagen (index.html, 50x.html).
RUN rm -rf /usr/share/nginx/html/*
COPY --from=build /src/frontend/landing/dist /usr/share/nginx/html
