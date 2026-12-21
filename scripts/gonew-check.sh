#!/usr/bin/env bash
# Checks H9: a service made with gonew from this commit builds, passes its
# tests and regenerates its code with no manual fixes.
#
# gonew downloads the template through the Go module proxy, so this script
# serves the current commit from a local file proxy as version v0.0.0-ci.<time>.
#
# Usage: scripts/gonew-check.sh [new module path]   (needs Go, git, Docker)
set -euo pipefail

src=$(go list -m)
dst=${1:-example.com/acme/orders}
ver=v0.0.0-ci.$(date +%s) # unique: a cached copy of an older run is never reused
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A file-based module proxy holding this commit.
modpath=$(echo "$src" | sed -E 's/([A-Z])/!\L\1/g') # proxy paths escape upper case
dir="$work/proxy/$modpath/@v"
mkdir -p "$dir"
echo "$ver" > "$dir/list"
echo "{\"Version\":\"$ver\"}" > "$dir/$ver.info"
cp go.mod "$dir/$ver.mod"
git archive --format=zip --prefix="$src@$ver/" -o "$dir/$ver.zip" HEAD

go install golang.org/x/tools/cmd/gonew@latest
cd "$work"
GOPROXY="file://$work/proxy,https://proxy.golang.org" GONOSUMDB="$src" GOFLAGS=-mod=mod \
  "$(go env GOPATH)/bin/gonew" "$src@$ver" "$dst" svc
cd svc

# gonew rewrites imports. The only old path left is inside the protobuf
# descriptors in *.pb.go (metadata, not imports); make generate below
# refreshes it.
if grep -rn --include='*.go' --exclude='*.pb.go' "$src" .; then
  echo "gonew left the template module path in Go files" >&2
  exit 1
fi
go build ./...
go vet ./...
go test -race -count=1 ./...

# The generators must keep working under the new module path.
git init -q && git add -A && git -c user.name=ci -c user.email=ci@example.com commit -qm copy
make generate
if git status --porcelain | grep -v '^ M api/gen/.*\.pb\.go$'; then
  echo "make generate changed more than the protobuf descriptors" >&2
  exit 1
fi
if grep -rn --include='*.go' "$src" .; then
  echo "the template module path is still there after make generate" >&2
  exit 1
fi
go build ./...
go test -count=1 -short ./...
echo "gonew copy as $dst: build, tests and generate OK"
