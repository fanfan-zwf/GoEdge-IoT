#\!/bin/bash
set -e
cd "$(dirname "$0")/.."
export GOCACHE="$PWD/.gotmp/gocache"
export GOTMPDIR="$PWD/.gotmp"
for pkg in $(GOCACHE="$GOCACHE" GOTMPDIR="$GOTMPDIR" go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...); do
  out="$PWD/.gotmp/$(echo "$pkg" | tr '/' '_').test"
  GOCACHE="$GOCACHE" GOTMPDIR="$GOTMPDIR" go test -c -o "$out" "$pkg"
  echo "==> $pkg"
  "$out"
done
