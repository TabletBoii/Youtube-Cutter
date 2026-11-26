#!/bin/sh
set -eu
cd "$(dirname "$0")"

go_bin() {
    if [ -x .tools/go/bin/go ]; then echo "$PWD/.tools/go/bin/go"; return; fi
    if command -v go >/dev/null 2>&1; then command -v go; return; fi
    os=$(uname -s | tr '[:upper:]' '[:lower:]')
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        arm64|aarch64) arch=arm64 ;;
        *) echo "Неизвестная архитектура: $(uname -m)" >&2; exit 1 ;;
    esac
    version=$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)
    echo "Go не найден — скачиваю портативный $version в .tools/ ..." >&2
    mkdir -p .tools
    curl -fL --retry 3 "https://go.dev/dl/$version.$os-$arch.tar.gz" | tar -xz -C .tools
    echo "$PWD/.tools/go/bin/go"
}

GO=$(go_bin)
if [ "$GO" = "$PWD/.tools/go/bin/go" ]; then
    export GOPATH="$PWD/.tools/gopath" GOCACHE="$PWD/.tools/gocache"
fi
"$GO" version

case "${1:-}" in
    test)
        "$GO" vet ./...
        exec "$GO" test ./...
        ;;
    run)
        mkdir -p dist/dev
        "$GO" build -o dist/dev/yt-sound-cutter ./cmd/yt-sound-cutter
        exec ./dist/dev/yt-sound-cutter
        ;;
    *)
        exec "$GO" run ./tools/package "$@"
        ;;
esac
