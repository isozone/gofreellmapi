# syntax=docker/dockerfile:1
FROM node:22-alpine AS web
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN npm install
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gofreellmapi ./cmd/gofreellmapi

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/gofreellmapi /usr/local/bin/gofreellmapi
COPY --from=web /app/dist /srv/web
ENV ADDR=:8080
ENV STATIC_DIR=/srv/web
# Writable, safe default. For persistence mount a volume at a path and set
# DB_PATH (and ENCRYPTION_KEY so encrypted keys survive) to that volume.
ENV DB_PATH=/tmp/gofreellmapi.db
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/gofreellmapi"]
