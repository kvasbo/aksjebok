#!/usr/bin/env bash
# Bygger og starter webgrensesnittet, og åpner det i nettleseren.
#   ./web.sh                  bruker data/aksjebok.json (eller $AKSJEBOK_FIL)
#   ./web.sh sti/til/bok.json
#   PORT=9000 ./web.sh
# Mappen data/ er utelatt fra git, så aksjeboken ikke havner i repoet ved et uhell.
set -euo pipefail
cd "$(dirname "$0")"

fil="${1:-${AKSJEBOK_FIL:-data/aksjebok.json}}"
port="${PORT:-8080}"
adresse="127.0.0.1:$port"

mkdir -p "$(dirname "$fil")"
go build -o aksjebok ./cmd/aksjebok

url="http://$adresse/"
(
  # Åpne nettleseren når serveren svarer.
  for _ in $(seq 1 50); do
    if curl -s -o /dev/null "$url" 2>/dev/null; then
      if command -v open >/dev/null; then open "$url"
      elif command -v xdg-open >/dev/null; then xdg-open "$url" >/dev/null 2>&1
      fi
      exit 0
    fi
    sleep 0.1
  done
) &

exec ./aksjebok -f "$fil" web --adresse "$adresse"
