# syntax=docker/dockerfile:1
# Compila o frontend e o serve com Nginx (que também faz proxy da API).
FROM node:24-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
ARG VITE_MAP_TILE_URL
ARG VITE_MAP_ATTRIBUTION
RUN npm run build

FROM nginx:1.29-alpine
COPY --from=web /web/dist /usr/share/nginx/html
COPY deploy/nginx/app.conf /etc/nginx/snippets/app.conf
