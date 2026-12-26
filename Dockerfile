FROM golang:1.26-trixie AS build
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usb-tunes ./cmd/usb-tunes

FROM denoland/deno:bin AS deno

FROM debian:trixie-slim
# tini reaps the processes yt-dlp leaves behind, as the app runs as PID 1.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg ca-certificates tini curl unzip \
 # The onedir build bundles the yt-dlp-ejs challenge solver and, unlike the
 # onefile one, needs no extraction to /tmp at runtime (/tmp may be noexec).
 && cd /tmp \
 && curl -fsSLO https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux.zip \
 && curl -fsSLO https://github.com/yt-dlp/yt-dlp/releases/latest/download/SHA2-256SUMS \
 && grep ' yt-dlp_linux.zip$' SHA2-256SUMS | sha256sum -c - \
 && unzip -q yt-dlp_linux.zip -d /opt/yt-dlp \
 && rm yt-dlp_linux.zip SHA2-256SUMS \
 && ln -s /opt/yt-dlp/yt-dlp_linux /usr/local/bin/yt-dlp \
 && apt-get purge -y curl unzip && apt-get autoremove -y && rm -rf /var/lib/apt/lists/*
COPY --from=deno /deno /usr/local/bin/deno
COPY --from=build /usb-tunes /usr/local/bin/usb-tunes
ENV DENO_DIR=/tmp/deno \
    XDG_CACHE_HOME=/tmp/cache \
    WORK_DIR=/tmp/usb-tunes
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/usb-tunes"]
