# syntax=docker/dockerfile:1

FROM golang:alpine AS builder

WORKDIR /src
ENV GOTOOLCHAIN=auto \
    CGO_ENABLED=0 \
    GOOS=linux

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/devhub-server ./cmd/app && \
    go build -trimpath -ldflags="-s -w" -o /out/devhub-cli ./cmd/devhub-cli

FROM alpine:3.21

RUN apk add --no-cache git ca-certificates tzdata && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone

WORKDIR /app
COPY --from=builder /out/devhub-server /app/devhub-server
COPY --from=builder /out/devhub-cli /usr/local/bin/devhub-cli
COPY config /app/config

EXPOSE 8080
ENTRYPOINT ["/app/devhub-server"]
