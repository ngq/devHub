# syntax=docker/dockerfile:1

FROM nginx:alpine

COPY web/apps/web-admin/dist /usr/share/nginx/html
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
