// Package constants resolves `const` directives in a Caddyfile before the
// native caddyfile adapter runs.
//
// A const is a compile-time name/value pair substituted as raw text into the
// tokens of the block that declares it and every block nested inside it. It is
// like a Caddy var, but resolved earlier: substitution happens on the token
// stream, so the values are plain strings by the time httpcaddyfile sees them
// and no runtime middleware is emitted.
//
// Two forms are accepted, at the site-block level and at any handler level:
//
//	const site example.com          // inline: key then value on one line
//	const root /srv/www/{site}
//
//	const {                         // block: one "key value" pair per line
//	    site example.com
//	    root /srv/www/{site}
//	}
//
// A value may reference an earlier const (including one inherited from an
// enclosing block) with {key}; references are resolved on the fly, so
// `root /srv/www/{site}` becomes `/srv/www/example.com`. A {name} that is not a
// declared const is left untouched, which is what keeps Caddy placeholders such
// as {query.domain} and {host} working.
//
// Consts are scoped to the block that declares them. A const declared in a
// site block is visible to that site's handlers; a const declared in a handler
// is visible only inside that handler. Sibling sites never see each other's
// consts, which is what makes per-site isolation fall out for free.
//
// The package is standalone: it depends only on Caddy's caddyfile lexer and
// imports nothing else in this project, so it can be lifted into its own module
// (github.com/frinknet/caddy-constants) unchanged.
package constants

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

// Expand resolves the const directives in a Caddyfile and returns the rewritten
// source. The input is left unmodified. A Caddyfile with no const directives is
// returned unchanged. Relative imports inside the config are resolved against
// the current process working directory; use ExpandIn to set a base directory.
func Expand(src []byte) ([]byte, error) {
	return ExpandIn(src, "")
}

// ExpandIn is Expand with a base directory for resolving relative file imports
// inside the config. An empty baseDir leaves relative imports for the native
// adapter. File imports (globs and literals) are inlined first so that snippets
// and consts defined in imported files are visible to the expansion; snippet
// imports and missing files are left untouched so native Caddy handles them
// exactly as stock Caddy would.
func ExpandIn(src []byte, baseDir string) ([]byte, error) {
	if len(src) == 0 {
		return src, nil
	}
	tokens, err := caddyfile.Tokenize(src, "constants")
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return src, nil
	}
	// inline file imports first so snippets defined in imported files are
	// collected below; this is a no-op when there are no file imports
	tokens = inlineFileImports(tokens, baseDir)
	return render(expandRange(tokens, nil, baseDir, collectSnippets(tokens))), nil
}

// inlineFileImports recursively replaces literal and glob file imports with the
// tokens of the files they resolve to, so that snippets and consts defined in
// imported files become part of the stream. Snippet imports (whose target is a
// name, not a path) and missing files are left untouched for the native
// adapter. The input slice is not mutated.
func inlineFileImports(tokens []caddyfile.Token, baseDir string) []caddyfile.Token {
	var out []caddyfile.Token
	for i := 0; i < len(tokens); {
		t := tokens[i]
		switch t.Text {
		case "{":
			end := matchBrace(tokens, i)
			if end < 0 {
				out = append(out, t)
				i++
				continue
			}
			out = append(out, t)
			out = append(out, inlineFileImports(tokens[i+1:end], baseDir)...)
			out = append(out, tokens[end])
			i = end + 1
			continue
		case "}":
			out = append(out, t)
			i++
			continue
		case "import":
			end := i + 1
			for end < len(tokens) && tokens[end].Line == t.Line && tokens[end].Text != "{" && tokens[end].Text != "}" {
				end++
			}
			// only inline imports whose path has no const placeholder; those are
			// resolved later by expandRange once the consts are known
			if end-i >= 2 && !strings.Contains(tokens[i+1].Text, "{") {
				if sub, ok := readImport(tokens[i+1], baseDir); ok {
					sub = reline(sub, t.Line*100000)
					out = append(out, inlineFileImports(sub, filepath.Dir(tokens[i+1].File))...)
					i = end
					continue
				}
			}
			out = append(out, tokens[i:end]...)
			i = end
			continue
		}
		out = append(out, t)
		i++
	}
	return out
}

// expandRange resolves the consts declared at one block level (the file, a site
// block or a handler block) and recurses into nested blocks. inherited is the
// effective const map of the enclosing block, already fully resolved. baseDir is
// the directory of the file the tokens came from, used to resolve relative
// imports.
func expandRange(tokens []caddyfile.Token, inherited map[string]string, baseDir string, snippets map[string][]caddyfile.Token) []caddyfile.Token {
	own, deleted := collectConsts(tokens)
	effective := resolve(inherited, own)

	var out []caddyfile.Token
	for i := 0; i < len(tokens); {
		t := tokens[i]

		if deleted[i] {
			i++
			continue
		}

		switch t.Text {
		case "{":
			// a nested block: find its matching close, recurse into the body
			end := matchBrace(tokens, i)
			if end < 0 {
				out = append(out, t)
				i++
				continue
			}
			out = append(out, t)
			out = append(out, expandRange(tokens[i+1:end], effective, baseDir, snippets)...)
			out = append(out, tokens[end])
			i = end + 1
			continue
		case "}":
			out = append(out, t)
			i++
			continue
		case "import":
			end := i + 1
			for end < len(tokens) && tokens[end].Line == t.Line && tokens[end].Text != "{" && tokens[end].Text != "}" {
				end++
			}
			line := make([]caddyfile.Token, end-i)
			for k := i; k < end; k++ {
				line[k-i] = tokens[k]
				line[k-i].Text = substitute(tokens[k].Text, effective)
			}
			if end-i >= 2 {
				// snippet import: inline the snippet body with its args filled in,
				// then recurse so the body's consts resolve too. File imports were
				// already inlined by inlineFileImports before expansion, except for
				// paths that contained a const placeholder, which resolve here.
				if body, ok := snippets[line[1].Text]; ok {
					args := make([]string, len(line)-2)
					for k := 2; k < len(line); k++ {
						args[k-2] = line[k].Text
					}
					filled := reline(substituteArgs(body, args), t.Line*100000)
					out = append(out, expandRange(filled, effective, baseDir, snippets)...)
					i = end
					continue
				}
				// file import whose path was a const placeholder: now that the consts
				// are resolved, read it and recurse so its tokens see the same consts
				if sub, ok := readImport(line[1], baseDir); ok {
					sub = reline(sub, t.Line*100000)
					out = append(out, expandRange(sub, effective, filepath.Dir(line[1].File), snippets)...)
					i = end
					continue
				}
			}
			out = append(out, line...)
			i = end
			continue
		}

		t.Text = substitute(t.Text, effective)
		out = append(out, t)
		i++
	}
	return out
}

// readImport loads a literal or glob file import, returning its tokens and
// true, or nil and false when the target is a snippet reference or a file that
// cannot be read. Relative paths are resolved against baseDir. A glob that
// matches no files is left for the native adapter (returns false).
func readImport(target caddyfile.Token, baseDir string) ([]caddyfile.Token, bool) {
	path := target.Text
	if !strings.Contains(path, "/") {
		return nil, false
	}
	if !filepath.IsAbs(path) && baseDir != "" {
		path = filepath.Join(baseDir, path)
	}
	var data []byte
	if strings.ContainsAny(path, "*?[") {
		matches, err := filepath.Glob(path)
		if err != nil || len(matches) == 0 {
			return nil, false
		}
		var buf bytes.Buffer
		for _, m := range matches {
			sub, err := os.ReadFile(m)
			if err != nil {
				continue
			}
			buf.Write(sub)
			buf.WriteByte('\n')
		}
		data = buf.Bytes()
	} else {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, false
		}
	}
	sub, err := caddyfile.Tokenize(data, path)
	if err != nil {
		return nil, false
	}
	return sub, true
}

// collectSnippets returns the top-level snippet definitions in a token stream,
// keyed by name (the text inside the parentheses), with the body tokens (the
// tokens between the snippet's braces).
func collectSnippets(tokens []caddyfile.Token) map[string][]caddyfile.Token {
	snippets := map[string][]caddyfile.Token{}
	depth := 0
	for i := 0; i < len(tokens); {
		t := tokens[i]
		switch t.Text {
		case "{":
			depth++
			i++
			continue
		case "}":
			depth--
			i++
			continue
		}
		if depth == 0 && strings.HasPrefix(t.Text, "(") && strings.HasSuffix(t.Text, ")") && i+1 < len(tokens) && tokens[i+1].Text == "{" {
			end := matchBrace(tokens, i+1)
			if end < 0 {
				i++
				continue
			}
			name := strings.TrimSuffix(strings.TrimPrefix(t.Text, "("), ")")
			body := make([]caddyfile.Token, end-i-2)
			copy(body, tokens[i+2:end])
			snippets[name] = body
			i = end + 1
			continue
		}
		i++
	}
	return snippets
}

// substituteArgs fills a snippet body's {args[n]} and {args[:]} placeholders
// with the import's arguments, returning a fresh token slice.
func substituteArgs(body []caddyfile.Token, args []string) []caddyfile.Token {
	out := make([]caddyfile.Token, len(body))
	for i, t := range body {
		s := t.Text
		s = strings.ReplaceAll(s, "{args[:]}", strings.Join(args, " "))
		for n, a := range args {
			s = strings.ReplaceAll(s, "{args["+strconv.Itoa(n)+"]}", a)
		}
		t.Text = s
		out[i] = t
	}
	return out
}

// reline returns a copy of tokens with a fixed offset added to every line, so
// inlined tokens keep their relative order without colliding with the host
// file's line numbers when the stream is rendered back to text.
func reline(tokens []caddyfile.Token, offset int) []caddyfile.Token {
	out := make([]caddyfile.Token, len(tokens))
	for i, t := range tokens {
		t.Line += offset
		out[i] = t
	}
	return out
}

// collectConsts scans one block level for const directives, returning the pairs
// it declares and the set of source lines they occupy (to be removed from the
// output). Const directives inside nested blocks are left for the recursion.
func collectConsts(tokens []caddyfile.Token) (map[string]string, map[int]bool) {
	own := map[string]string{}
	deleted := map[int]bool{}

	depth := 0
	for i := 0; i < len(tokens); {
		t := tokens[i]
		switch t.Text {
		case "{":
			depth++
			i++
			continue
		case "}":
			depth--
			i++
			continue
		}

		if depth == 0 && t.Text == "const" {
			startLine := t.Line
			j := i + 1
			var inline []caddyfile.Token
			for j < len(tokens) && tokens[j].Line == startLine && tokens[j].Text != "{" && tokens[j].Text != "}" {
				inline = append(inline, tokens[j])
				j++
			}

			// block form: const { ... } on the header line
			if j < len(tokens) && tokens[j].Text == "{" && tokens[j].Line == startLine {
				end := matchBrace(tokens, j)
				if end < 0 {
					i = j
					continue
				}
				for _, kv := range pairs(tokens[j+1 : end]) {
					own[kv[0]] = kv[1]
				}
				for k := i; k <= end; k++ {
					deleted[k] = true
				}
				i = end + 1
				continue
			}

			// inline form: const key value...
			if len(inline) >= 2 {
				own[inline[0].Text] = joinText(inline[1:])
				for k := i; k < j; k++ {
					deleted[k] = true
				}
			}
			i = j
			continue
		}
		i++
	}
	return own, deleted
}

// pairs groups a const block's body tokens into key/value pairs, one per line.
func pairs(tokens []caddyfile.Token) [][2]string {
	var out [][2]string
	for i := 0; i < len(tokens); {
		line := tokens[i].Line
		var kv []caddyfile.Token
		for i < len(tokens) && tokens[i].Line == line {
			kv = append(kv, tokens[i])
			i++
		}
		if len(kv) >= 2 {
			out = append(out, [2]string{kv[0].Text, joinText(kv[1:])})
		}
	}
	return out
}

// resolve merges inherited consts with own, resolving self-references in own to
// a fixed point so a value may chain through another const declared alongside
// it. inherited is assumed already resolved and is never mutated.
func resolve(inherited, own map[string]string) map[string]string {
	effective := make(map[string]string, len(inherited)+len(own))
	for k, v := range inherited {
		effective[k] = v
	}

	// iterate so `a {b}` / `b {c}` / `c x` settle regardless of map order
	for pass := 0; pass < len(own)+1; pass++ {
		changed := false
		for k, v := range own {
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

// matchBrace returns the index of the brace closing the one at open, or -1.
func matchBrace(tokens []caddyfile.Token, open int) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].Text {
		case "{":
			depth++
		case "}":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
