#!/bin/sh
set -eu

timeout 280 docker run --rm \
  -v caddy-sf-mod:/mod \
  -v "$PWD":/src \
  -w /src \
  -e GOMODCACHE=/mod \
  -e GOCACHE=/mod/gocache \
  -e CGO_ENABLED=0 caddy:2.11.9-builder-alpine \
  sh -eu -c '
    pass=0
    fail=0

    step() {
      name="$1"
      shift
      printf "[STEP] %s\n" "$name"
      if "$@"; then
        printf "[PASS] %s\n" "$name"
        pass=$((pass + 1))
      else
        printf "[FAIL] %s\n" "$name" >&2
        fail=$((fail + 1))
        return 1
      fi
    }

    check_fmt() {
      unfmt="$(gofmt -l .)"
      if [ -n "$unfmt" ]; then
        printf "Unformatted files:\n%s\n" "$unfmt" >&2
        return 1
      fi
    }

    step "gofmt check" check_fmt
    step "go vet" go vet ./...
    step "go test -v" go test -v -timeout=120s ./...

    printf "\nUNIT SUMMARY: %d passed, %d failed\n" "$pass" "$fail"
  '
