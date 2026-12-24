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
# nginx fills ${PORT}, ${DNS_RESOLVER} and ${API_UPSTREAM} into this template at start (envsubst only replaces
# variables that exist in the environment, so nginx's own $host, $remote_addr etc. are left alone).
ENV PORT=8080 \
    DNS_RESOLVER="auto" \
    API_UPSTREAM="http://api:8080" \
    API_HOST_HEADER="\$host"
# --chmod: the nginx entrypoint ignores .envsh files that are not executable, and git does not keep that bit on every platform.
COPY --chmod=755 apps/web/docker-entrypoint.d/15-resolver.envsh /docker-entrypoint.d/15-resolver.envsh
COPY infra/nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /src/apps/web/dist /usr/share/nginx/html
EXPOSE 8080
