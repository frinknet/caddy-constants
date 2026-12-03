# caddy-constants

A Caddy v2 plugin that resolves `const` directives in a Caddyfile before the
Caddyfile is adapted. A const is a compile-time name/value pair substituted as
raw text into the token stream, so the values are plain strings by the time
Caddy parses the config and no runtime middleware is emitted.

The plugin registers no config adapter and takes over no default name: the
expansion is a library pass over the Caddyfile tokens, applied by whatever
binary links this module.

## Syntax

Two forms are accepted, at the site-block level and at any handler level:

    const site example.com          # inline: key then value on one line
    const root /srv/www/{site}

    const {                         # block: one "key value" pair per line
        site example.com
        root /srv/www/{site}
    }

A value may reference an earlier const, including one inherited from an
enclosing block, with `{key}`. References resolve on the fly, so
`root /srv/www/{site}` becomes `/srv/www/example.com`. A `{name}` that is not a
declared const is left untouched, which is what keeps Caddy placeholders such as
`{host}` and `{query.domain}` working.

## Runtime placeholders win

## Two forms

A const can be read either way:

    const root /srv/www
    root * {root}            # bare
    root * {const.root}      # namespaced

The namespaced form is always safe: no plugin placeholder, present or future,
can collide with it. The bare form is the shorthand, and it loses to the
runtime: Caddy's own shorthand names (`host`, `path`, `method`, `dir`, `file`,
`query`, `header`, `cookie`, `vars`, `labels`, `re`, `err`, `tls_version`, ...)
are reserved, so a const with one of those names is reachable only as
`{const.name}` while `{name}` stays the runtime value. This is the same
convention `vars` and `map` use: the runtime value is the direct one.

The reserved list is not hardcoded: `pkg/constants/reserved.go` is generated
from Caddy's own shorthand table by `go generate ./pkg/constants`, so it tracks
the Caddy version in `go.mod`.

## Scope

Consts declared in a leading global options block apply to the whole config.
Consts are otherwise scoped to the block that declares them: a const in a site
block is visible to that site's handlers, a const in a handler is visible only
inside that handler, and sibling blocks never see each other's consts. A nested
block may shadow an inherited const. A const declared in a snippet is visible
only inside that snippet, so a block const used by a snippet stays readable in
the block after the snippet is imported.

## API

    expand, err := constants.Expand(body)            // no file imports
    expand, err := constants.ExpandIn(body, baseDir) // resolve relative imports

`ExpandInWithConsts` also returns a read-only `*Consts` snapshot of the resolved
values keyed by scope.

File imports (literal and glob) are inlined first so that snippets and consts
defined in imported files are visible to the expansion. Snippet imports and
missing files are left untouched, so native Caddy handles them exactly as stock
Caddy would. A Caddyfile with no const directives is returned unchanged.

## Layout

- `constants.go` — the plugin entry point; the package is otherwise empty.
- `pkg/constants/` — the expansion:
  - `expand.go` — the token walk and scope recursion;
  - `parse.go` — const collection, imports, and snippet handling;
  - `resolve.go` — chaining and placeholder preservation;
  - `reserved.go` — the reserved runtime placeholder names;
  - `persist.go` — the read-only `Consts` snapshot.
- `test/` — `unit.sh` and `e2e.sh`.
- `www/` — the shipped demo site and Caddyfile.

## Build

The image is built by `./build.sh`. The builder image is
`caddy:2.11.9-builder-alpine`; the `go` directive tracks the image's Go version.

## Test

Both layers run inside the builder container; no host Go toolchain is used.

    sh test/unit.sh
    sh test/e2e.sh

`test/e2e.sh` drives `pkg/constants` through the `test/e2e/expand` command
against the fixture pairs in `test/e2e/fixtures/`, comparing exact bytes:

    test/e2e/fixtures/<name>.caddy     input Caddyfile
    test/e2e/fixtures/<name>.expected  expected expanded bytes

## License

MIT-T. See `LICENSE` and `NOTICE`.
