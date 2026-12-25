# Image de production : l'interface, le programme, puis les outils des vignettes.
FROM node:24-trixie-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/*.go web/
COPY web/src/locales web/src/locales
COPY --from=web /src/web/build web/build
# Le commit installé et sa date, pour afficher la version et signaler les mises à jour (vide si le code ne vient pas de git).
RUN --mount=type=bind,target=/context \
    revision=$(git -c safe.directory=/context -C /context rev-parse HEAD 2>/dev/null || true) \
    && released=$(git -c safe.directory=/context -C /context log -1 --format=%cI 2>/dev/null || true) \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.revision=$revision -X main.released=$released" -o /flowcloud ./cmd/flowcloud

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates tzdata ffmpeg libvips-tools libheif-plugin-libde265 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /flowcloud /usr/local/bin/flowcloud
ENV HOME=/tmp FLOWCLOUD_ADDR=0.0.0.0:8090 FLOWCLOUD_DATA=/data
USER 1000:1000
EXPOSE 8090
ENTRYPOINT ["flowcloud"]
