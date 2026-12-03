# App: build de Vite y nginx, que sirve los archivos y pasa /api a la api.
# El contexto es frontend/ (el workspace de npm, con el lockfile):
#   docker build -f app/Dockerfile frontend

FROM node:26-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
COPY app/package.json app/
RUN npm ci
COPY app/ app/
RUN npm run build -w app

FROM nginx:1.29-alpine
COPY app/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/app/dist /usr/share/nginx/html
