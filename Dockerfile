FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION)" \
    -o /yt-sound-cutter ./cmd/yt-sound-cutter

FROM denoland/deno:bin AS deno

FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=deno /deno /usr/local/bin/deno
COPY --from=build /yt-sound-cutter /usr/local/bin/yt-sound-cutter

RUN useradd --create-home --uid 10001 app \
 && mkdir -p /data \
 && chown app:app /data
USER app
ENV DATA_DIR=/data HOST=0.0.0.0 PORT=8000
VOLUME /data
EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=5s --start-period=60s CMD ["yt-sound-cutter", "--healthcheck"]
CMD ["yt-sound-cutter", "--server"]
