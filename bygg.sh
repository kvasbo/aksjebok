#!/usr/bin/env bash
# Kontrollerer, tester og bygger aksjebok til ./aksjebok.
#   ./bygg.sh            bygg
#   ./bygg.sh installer  bygg og installer i $(go env GOPATH)/bin
set -euo pipefail
cd "$(dirname "$0")"

if ! command -v go >/dev/null; then
  echo "Fant ikke Go. Installer Go 1.24 eller nyere: https://go.dev/dl/" >&2
  exit 1
fi

echo "› gofmt"
ufmt=$(gofmt -l .)
if [ -n "$ufmt" ]; then
  echo "Disse filene er ikke formatert (kjør gofmt -w .):" >&2
  echo "$ufmt" >&2
  exit 1
fi
echo "› go vet"
go vet ./...
echo "› go test"
go test ./...
echo "› go build"
go build -o aksjebok ./cmd/aksjebok
echo "Bygget ./aksjebok"

if [ "${1:-}" = "installer" ]; then
  go install ./cmd/aksjebok
  echo "Installert i $(go env GOPATH)/bin/aksjebok"
fi
