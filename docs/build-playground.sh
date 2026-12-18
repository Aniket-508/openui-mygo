#!/usr/bin/env bash
# Builds examples/playground for browsers into public/playground: the MyGo
# CLI, at the version go.mod requires, compiles it to WebAssembly
# (GOOS=js GOARCH=wasm), and playground.html is the page around it.
set -euo pipefail
cd "$(dirname "$0")/.."

out=docs/public/playground
version=$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT

go run "github.com/egoist/mygo/cmd/mygo@$version" build -platform web -o "$build" examples/playground
wasm=$(cd "$build/web" && echo *.wasm)
rm -rf "$out"
mkdir -p "$out"
cp "$build/web/$wasm" "$build/web/wasm_exec.js" "$out/"
sed "s|/playground/app.wasm|/playground/$wasm|" docs/playground.html > "$out/index.html"
mb() { awk '{ printf "%.1f MB", $1 / 1e6 }'; }
echo "playground: $wasm, $(wc -c < "$out/$wasm" | mb), $(gzip -9c "$out/$wasm" | wc -c | mb) gzipped"
