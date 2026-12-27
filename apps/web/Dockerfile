FROM node:24-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
COPY apps/web/package.json apps/web/
COPY packages/api-contracts/package.json packages/api-contracts/
RUN npm ci -w @campusos/web -w @campusos/api-contracts --include-workspace-root --ignore-scripts
COPY apps/web apps/web
COPY packages/api-contracts packages/api-contracts
RUN npm run build -w @campusos/web

FROM nginxinc/nginx-unprivileged:stable-alpine
ENV PORT=8080 \
    DNS_RESOLVER="auto" \
    API_UPSTREAM="http://api:8080" \
    API_HOST_HEADER="\$host"
COPY --chmod=755 apps/web/docker-entrypoint.d/15-resolver.envsh /docker-entrypoint.d/15-resolver.envsh
COPY infra/nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /src/apps/web/dist /usr/share/nginx/html
EXPOSE 8080
