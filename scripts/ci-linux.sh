#!/usr/bin/env bash
# Run from a fresh checkout. The two packages using control need separate data directories.
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOWORK=off GOTOOLCHAIN=local
[[ $(go env GOOS)/$(go env GOARCH) == linux/amd64 ]]
out=${1:?Pass an absolute temporary build directory}
[[ $out == /* ]]
mkdir "$out/image"
bash deploy/linux/assets.sh "$out/assets"
go mod download
go mod verify
go generate main.go
git diff --exit-code -- go.mod go.sum

for pkg in internal/aicommands internal/localadmin; do
  mkdir "$pkg/data"
  cp -R "$out/assets/." "$pkg/data/"
done
go test -mod=readonly -count=1 -timeout=3m ./internal/...
go vet -mod=readonly ./internal/...
go build -mod=readonly -trimpath -buildvcs=false -tags timetzdata -ldflags='-s -w' -o "$out/image/zerobot" .
cp LICENSE "$out/image/"
sha256sum "$out/image/zerobot"
git diff --exit-code -- go.mod go.sum
