# Image de production : l'interface, le programme, puis les outils photo et vidéo.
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
COPY --from=web /src/web/build web/build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /flowcloud ./cmd/flowcloud

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates tzdata ffmpeg libimage-exiftool-perl libvips-tools libheif-plugin-libde265 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /flowcloud /usr/local/bin/flowcloud
ENV HOME=/tmp FLOWCLOUD_ADDR=0.0.0.0:8090 FLOWCLOUD_DATA=/data
USER 1000:1000
EXPOSE 8090
ENTRYPOINT ["flowcloud"]
