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

## Snippets and sigils

A snippet is a named block that `import` expands in place, with the import's
arguments filling `{args[n]}` and `{args[:]}`:

    (site) {
        {args[0]} {
            root * /srv/www/{args[0]}
        }
    }

    import site example.com

A snippet definition is marked promotable with a leading `!` in its name,
`(!site)`. The mark is stripped where the definition is emitted, so Caddy
never sees it, and from that point on the bare name is itself an import of the
snippet. A shared file can therefore define a snippet once and have any file
that is inlined use it by name:

    # base.caddy
    (!host:site) {
        {args[0]} {
            root * /srv/www/{args[0]}
        }
    }

    # Caddyfile
    import base.caddy
    host:site example.com

Sigils resolve in the same pass that inlines imports, so a definition reached
through a const path (`import {dir}/file`) is just as usable as one in a
literal import.

## API

    expand, err := constants.Expand(body)            // no file imports
    expand, err := constants.ExpandIn(body, baseDir) // resolve relative imports

`ExpandInWithConsts` also returns a read-only `*Consts` snapshot of the resolved
values keyed by scope.

## How imports are handled

The plugin is a preprocessor: it rewrites the Caddyfile text before Caddy's own
adapter parses it. Caddy has no `const`, so the plugin must delete `const` lines
and substitute `{name}` in the text itself. That is why it inlines file imports
instead of leaving them for Caddy: a const defined in an imported file is only
visible to the substitution once the plugin has read that file. Deferring the
import would inline it too late, after the const pass, and `{name}` would
survive as a runtime placeholder.

An import is treated as a file when its substituted path contains a `/` (or a
glob); anything else is a bare-name snippet reference. The three cases split by
who owns them:

- **File import** (`import dir/file`, `import {dir}/file`, globs): inlined by
  the plugin, in the same pass that resolves consts, so its snippets, sigils,
  and top-level consts join the importing scope.
- **Snippet import** (`import name args`): expanded by the plugin when it knows
  the snippet; otherwise emitted untouched for Caddy, which resolves it or
  raises its usual error.
- **Sigil** (`(!name)` plus a bare `name` use): plugin-only surface, always
  fully expanded. Caddy cannot parse the mark or a bare name, so a sigil is
  never deferred.

## Runtime placeholders for templates

The same consts are also available at request time. Add the `consts` directive
to a site (or handler) and every const in scope is set as a request placeholder
named `const.<name>`, which a template reads with Caddy's `ph`:

```caddyfile
example.com {
    const thing authors.bet
    consts
    templates
}
```

```html
{{ph "const.thing"}}
```

`consts` loads the file scope, the scope named by its optional argument, and the
request's own site scope. The values come from the read-only snapshot, so a
template can read a const but never change it. The snapshot is filled by the
binary that links this module: call `constants.SetActive` with the `*Consts`
returned by `ExpandInWithConsts` at config load.

## Layout

- `constants.go` — the plugin entry point; blank-imports pkg/constants so the `consts` directive registers.
- `pkg/constants/` — the expansion:
  - `expand.go` — the single-pass token walk, import inlining, and scope recursion;
  - `parse.go` — const collection, imports, and snippet handling;
  - `resolve.go` — chaining and placeholder preservation;
  - `reserved.go` — the reserved runtime placeholder names;
  - `persist.go` — the read-only `Consts` snapshot.
  - `runtime.go` — the `consts` HTTP handler and Caddyfile directive.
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
