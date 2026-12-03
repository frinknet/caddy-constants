#!/bin/sh
# e2e test runner for caddy-constants.
#
# The plugin registers no config adapter, so nothing hooks into `caddy run`.
# The const expansion is a library pass over the Caddyfile token stream, so e2e
# drives pkg/constants through the expand driver in test/e2e/expand, inside the
# builder container.
#
# Two kinds of check:
#   - exact bytes: test/e2e/fixtures/<name>.caddy vs <name>.expected
#   - substring:   the runtime fixture, asserting each expanded response body
set -eu

IMAGE=caddy:2.11.9-builder-alpine
WORK=$(mktemp -d)
PASS=0
FAIL=0

cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT INT TERM

expand() {
  timeout 280 docker run --rm \
    -v caddy-sf-mod:/mod \
    -v "$PWD":/src \
    -v "$WORK":/work \
    -w /src \
    -e GOMODCACHE=/mod \
    -e GOCACHE=/mod/gocache \
    -e CGO_ENABLED=0 \
    "$IMAGE" go run ./test/e2e/expand "$@"
}

check() {
  desc="$1" expected="$2" actual="$3"
  if echo "$actual" | grep -qF -- "$expected"; then
    echo "  PASS: $desc"
    PASS=$((PASS + 1))
  else
    echo "  FAIL: $desc"
    echo "    expected to contain: $expected"
    echo "    got: $actual"
    FAIL=$((FAIL + 1))
  fi
}

check_not() {
  desc="$1" forbidden="$2" actual="$3"
  if echo "$actual" | grep -qF -- "$forbidden"; then
    echo "  FAIL: $desc"
    echo "    expected NOT to contain: $forbidden"
    echo "    got: $actual"
    FAIL=$((FAIL + 1))
  else
    echo "  PASS: $desc"
    PASS=$((PASS + 1))
  fi
}

echo "=== Exact-byte fixture checks ==="
for src in test/e2e/fixtures/*.caddy; do
  [ -e "$src" ] || continue
  name=$(basename "$src" .caddy)
  exp="test/e2e/fixtures/$name.expected"
  got="$WORK/$name.out"
  [ -e "$exp" ] || continue

  if ! expand "$src" "test/e2e/fixtures" > "$got" 2>"$WORK/$name.err"; then
    echo "  FAIL: $name (expand exited non-zero)"
    cat "$WORK/$name.err"
    FAIL=$((FAIL + 1))
    continue
  fi

  if cmp -s "$got" "$exp"; then
    echo "  PASS: $name"
    PASS=$((PASS + 1))
  else
    echo "  FAIL: $name (expanded bytes differ)"
    echo "    --- expected ---"
    sed 's/^/    /' "$exp"
    echo "    --- got ---"
    sed 's/^/    /' "$got"
    FAIL=$((FAIL + 1))
  fi
done

echo "=== Default adapter adapt checks ==="
ADAPTED=$(expand test/e2e/fixtures/runtime/Caddyfile test/e2e/fixtures/runtime 2>&1 || true)
check "adapted resolves chained consts" 'leaf-2-1' "$ADAPTED"
check "adapted resolves inline const" 'inline-ok' "$ADAPTED"
check "adapted preserves runtime placeholders" '{http.request.method}' "$ADAPTED"
check_not "no raw const directive leaked" '^const' "$ADAPTED"

cat > "$WORK/neg-empty-const.Caddyfile" <<'EOF'
{
	admin off
}
:18097 {
	const
	respond "ok" 200
}
EOF
BARE=$(expand /work/neg-empty-const.Caddyfile 2>&1 || true)
if echo "$BARE" | grep -q '^const$'; then echo "  PASS: bare const is left for the native adapter to reject"; PASS=$((PASS + 1)); else echo "  FAIL: bare const was rewritten"; FAIL=$((FAIL + 1)); fi

# a reserved name is reachable only through the namespaced form; the bare
# form always resolves to the runtime value
NAMESPACED=$(expand test/e2e/fixtures/namespaced.caddy test/e2e/fixtures 2>&1 || true)
check "namespaced form reaches a reserved const" 'myhost' "$NAMESPACED"
check "bare form leaves the runtime placeholder" '{host}' "$NAMESPACED"
check "namespaced form reaches a normal const" '/srv/www' "$NAMESPACED"

echo "=== Runtime server checks (snippets, fall-through, imports) ==="
check "snippet consts and args" \
  'env=prod:chained=prod-hello world:all=prod hello world:parent=from-site' "$ADAPTED"
check "snippet inherits site consts" \
  'parent=from-site:override=base-val' "$ADAPTED"
check "chained and inline consts" \
  'chain=leaf-2-1:inline=inline-ok:shared=site-shared' "$ADAPTED"
check "nested block shadows const" \
  'override=shadowed-in-handler:handler=only-here:shared=site-shared' "$ADAPTED"
check "sibling falls through to parent const" \
  'override=base-val:handler={handler_only}:shared=site-shared' "$ADAPTED"
check "imported file sees consts and runtime vars" \
  'imp=site-shared:override=base-val:runtime={http.request.method}' "$ADAPTED"
check "runtime placeholders preserved" \
  'site-shared:{http.request.method}:{http.request.uri.path}' "$ADAPTED"
check "second site uses const root" \
  'root * site-b' "$ADAPTED"

echo ""
echo "=========================================="
echo "  PASS: $PASS   FAIL: $FAIL"
echo "=========================================="

[ "$FAIL" -eq 0 ]