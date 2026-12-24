# Web app image: builds the static site and serves it with nginx, which also proxies /api/ to the API.
# Build context is the repository root:  docker build -f apps/web/Dockerfile .
FROM node:24-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
COPY apps/web/package.json apps/web/
COPY packages/api-contracts/package.json packages/api-contracts/
# apps/mobile is excluded by .dockerignore; npm ci -w installs only the workspaces named here.
RUN npm ci -w @campusos/web -w @campusos/api-contracts --include-workspace-root --ignore-scripts
COPY apps/web apps/web
COPY packages/api-contracts packages/api-contracts
RUN npm run build -w @campusos/web

FROM nginxinc/nginx-unprivileged:stable-alpine
COPY infra/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/apps/web/dist /usr/share/nginx/html
EXPOSE 8080
