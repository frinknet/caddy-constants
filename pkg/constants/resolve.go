package constants

import (
	"sort"
	"strings"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

// resolve merges inherited consts with own, resolving self-references in own to
// a fixed point so a value may chain through another const declared alongside
// it. inherited is assumed already resolved and is never mutated.
func resolve(inherited, own map[string]string) map[string]string {
	effective := make(map[string]string, len(inherited)+len(own))
	for k, v := range inherited {
		effective[k] = v
	}

	// iterate in sorted order so the result is deterministic even for a cycle,
	// where map iteration order would otherwise decide which name is left
	keys := make([]string, 0, len(own))
	for k := range own {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// iterate so `a {b}` / `b {c}` / `c x` settle regardless of map order
	for pass := 0; pass < len(own)+1; pass++ {
		changed := false
		for _, k := range keys {
			v := own[k]
			nv := substitute(v, effective)
			if nv != v {
				own[k] = nv
				changed = true
			}
			effective[k] = nv
		}
		if !changed {
			break
		}
	}
	return effective
}

// substitute replaces every {key} in s whose key is a declared const, repeating
// until the string stops changing so a value that itself contains a reference to
// another const settles. Unknown {names} are left intact so Caddy placeholders
// keep working.
func substitute(s string, vars map[string]string) string {
	for pass := 0; pass < len(vars)+1; pass++ {
		ns := substituteOnce(s, vars)
		if ns == s {
			break
		}
		s = ns
	}
	return s
}

// substituteOnce does a single {key} -> value sweep.
func substituteOnce(s string, vars map[string]string) string {
	for k, v := range vars {
		// the namespaced form is always safe: no plugin placeholder can collide
		s = strings.ReplaceAll(s, "{const."+k+"}", v)
		// the bare form is kept for convenience, but the runtime value wins:
		// never shadow a Caddy shorthand placeholder
		if reservedPlaceholders[k] {
			continue
		}
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}

// joinText renders a run of tokens as the text of a single value.
func joinText(tokens []caddyfile.Token) string {
	parts := make([]string, len(tokens))
	for i, t := range tokens {
		parts[i] = t.Text
	}
	return strings.Join(parts, " ")
}

// render turns a token stream back into Caddyfile text, grouping tokens by their
// source line. A token whose text contains whitespace (which only happens when
// it was quoted in the source) is re-quoted so the output stays valid.
func render(tokens []caddyfile.Token) []byte {
	var b strings.Builder
	line := 0
	for _, t := range tokens {
		if t.Line != line {
			if line != 0 {
				b.WriteByte('\n')
			}
			line = t.Line
		} else {
			b.WriteByte(' ')
		}
		b.WriteString(quote(t.Text))
	}
	if line != 0 {
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// quote re-quotes a token that contains whitespace, escaping any quotes and
// backslashes so the rendered line lexes back to the same single token.
func quote(s string) string {
	if !strings.ContainsAny(s, " \t\n") {
		return s
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
