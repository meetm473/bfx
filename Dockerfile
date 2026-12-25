# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /bfx .

FROM alpine:3.21
RUN addgroup -S bfx \
    && adduser -S bfx -G bfx -h /home/bfx \
    && mkdir -p /home/bfx/bfx/data \
    && chown -R bfx:bfx /home/bfx
ENV HOME=/home/bfx
WORKDIR /home/bfx
COPY --from=build /bfx /usr/local/bin/bfx
USER bfx
VOLUME ["/home/bfx/bfx/data"]
EXPOSE 6173
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:6173/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/bfx"]
