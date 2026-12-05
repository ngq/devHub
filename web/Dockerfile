# syntax=docker/dockerfile:1

FROM node:22-alpine AS builder

WORKDIR /web
RUN corepack enable && corepack prepare pnpm@latest --activate

COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
COPY web/apps/web-admin/package.json ./apps/web-admin/
COPY web/packages ./packages
COPY web/internal ./internal
COPY web/scripts ./scripts

RUN pnpm install --frozen-lockfile

COPY web ./
RUN pnpm --filter @vben/web-antd build

FROM nginx:1.27-alpine

COPY --from=builder /web/apps/web-admin/dist /usr/share/nginx/html
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
