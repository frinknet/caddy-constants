// Package constants resolves `const` directives in a Caddyfile before the
// native caddyfile adapter runs.
package constants

import (
	"path/filepath"
	"strings"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

// Expand resolves the const directives in a Caddyfile and returns the rewritten
// source. The input is left unmodified.
func Expand(src []byte) ([]byte, error) {
	expanded, _, err := ExpandInWithConsts(src, "")
	return expanded, err
}

// ExpandIn is Expand with a base directory for resolving relative file imports
// inside the config.
func ExpandIn(src []byte, baseDir string) ([]byte, error) {
	expanded, _, err := ExpandInWithConsts(src, baseDir)
	return expanded, err
}

// ExpandInWithConsts resolves const directives in src using baseDir for
// relative imports and returns both the expanded Caddyfile bytes and a
// read-only Consts snapshot keyed by scope.
func ExpandInWithConsts(src []byte, baseDir string) ([]byte, *Consts, error) {
	if len(src) == 0 {
		return src, NewConsts(nil), nil
	}
	tokens, err := caddyfile.Tokenize(src, "constants")
	if err != nil {
		return nil, nil, err
	}
	if len(tokens) == 0 {
		return src, NewConsts(nil), nil
	}
	tokens = inlineFileImports(tokens, baseDir)
	scopes := map[string]map[string]string{}
	out := expandRange(tokens, nil, baseDir, collectSnippets(tokens), "", scopes)
	return render(out), NewConsts(scopes), nil
}

// inlineFileImports recursively replaces literal and glob file imports with the
// tokens of the files they resolve to.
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

// expandRange resolves the consts declared at one block level and recurses
// into nested blocks while recording each scope's resolved map.
func expandRange(
	tokens []caddyfile.Token,
	inherited map[string]string,
	baseDir string,
	snippets map[string][]caddyfile.Token,
	scope string,
	scopes map[string]map[string]string,
) []caddyfile.Token {
	own, deleted := collectConsts(tokens)
	effective := resolve(inherited, own)
	if len(effective) > 0 {
		scopes[scope] = effective
	}

	// childConsts is what nested blocks inherit: the enclosing scope's consts.
	// At file scope (inherited == nil) a leading global options block also
	// contributes, so its consts apply to every top-level block.
	childConsts := effective
	if inherited == nil && len(tokens) > 0 && tokens[0].Text == "{" {
		if end := matchBrace(tokens, 0); end >= 0 {
			globalOwn, _ := collectConsts(tokens[1:end])
			childConsts = resolve(effective, globalOwn)
		}
	}

	var out []caddyfile.Token
	for i := 0; i < len(tokens); {
		t := tokens[i]

		if deleted[i] {
			i++
			continue
		}

		switch t.Text {
		case "{":
			end := matchBrace(tokens, i)
			if end < 0 {
				out = append(out, t)
				i++
				continue
			}
			childScope := scope
			if len(out) > 0 && out[len(out)-1].Line == t.Line {
				childScope = out[len(out)-1].Text
			}
			out = append(out, t)
			out = append(out, expandRange(tokens[i+1:end], childConsts, baseDir, snippets, childScope, scopes)...)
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
				if body, ok := snippets[line[1].Text]; ok {
					args := make([]string, len(line)-2)
					for k := 2; k < len(line); k++ {
						args[k-2] = line[k].Text
					}
					filled := reline(substituteArgs(body, args), t.Line*100000)
					out = append(out, expandRange(filled, effective, baseDir, snippets, scope, scopes)...)
					i = end
					continue
				}
				if sub, ok := readImport(line[1], baseDir); ok {
					sub = reline(sub, t.Line*100000)
					out = append(out, expandRange(sub, effective, filepath.Dir(line[1].File), snippets, scope, scopes)...)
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
