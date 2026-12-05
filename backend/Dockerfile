# syntax=docker/dockerfile:1

FROM alpine:3.21

RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories && \
    apk add --no-cache git ca-certificates tzdata && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone

WORKDIR /app
COPY bin/devhub-server /app/devhub-server
COPY bin/devhub-cli /usr/local/bin/devhub-cli
COPY config /app/config

EXPOSE 8080
ENTRYPOINT ["/app/devhub-server"]
