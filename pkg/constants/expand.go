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
	scopes := map[string]map[string]string{}
	// one traversal: consts are substituted at each import line before the
	// file is read, and snippets and sigils are collected as the walk
	// descends, so there is no tree that is missing the const-path branches
	out, _ := expandRange(tokens, nil, baseDir, map[string][]caddyfile.Token{}, map[string]bool{}, "", scopes)
	return render(out), NewConsts(scopes), nil
}

// expandRange resolves the consts declared at one block level and recurses
// into nested blocks while recording each scope's resolved map. It returns the
// rewritten tokens and the consts declared at this level (resolved), so a file
// inlined by the caller can hand its top-level consts back to the importing
// scope.
func expandRange(
	tokens []caddyfile.Token,
	inherited map[string]string,
	baseDir string,
	snippets map[string][]caddyfile.Token,
	sigils map[string]bool,
	scope string,
	scopes map[string]map[string]string,
) ([]caddyfile.Token, map[string]string) {
	own, deleted := collectConsts(tokens)
	effective := resolve(inherited, own)
	for name, body := range collectSnippets(tokens) {
		if _, ok := snippets[name]; !ok {
			snippets[name] = body
		}
	}

	// A leading global options block contributes its consts to every top-level
	// block at file scope. It is only special at the root (inherited == nil).
	var globalOwn map[string]string
	if inherited == nil && len(tokens) > 0 && tokens[0].Text == "{" {
		if end := matchBrace(tokens, 0); end >= 0 {
			globalOwn, _ = collectConsts(tokens[1:end])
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
			childConsts := effective
			if len(globalOwn) > 0 {
				childConsts = resolve(effective, globalOwn)
			}
			out = append(out, t)
			markSigil(out, sigils)
			sub, _ := expandRange(tokens[i+1:end], childConsts, baseDir, snippets, sigils, childScope, scopes)
			out = append(out, sub...)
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
			if end-i >= 2 {
				if sub, imported, ok := expandImport(tokens[i+1:end], effective, baseDir, snippets, sigils, scope, scopes); ok {
					out = append(out, sub...)
					if len(imported) > 0 {
						effective = resolve(effective, imported)
					}
					i = end
					continue
				}
			}
			out = append(out, tokens[i:end]...)
			i = end
			continue
		}

		// a line that starts with a marked name pulls in that snippet; the
		// mark was stripped where the definition was emitted, so this works
		// for a file inlined at any depth
		if (i == 0 || tokens[i-1].Line != t.Line) && sigils[t.Text] {
			end := i
			opens := false
			for end < len(tokens) && tokens[end].Line == t.Line {
				if tokens[end].Text == "{" {
					opens = true
				}
				end++
			}
			if !opens {
				if sub, imported, ok := expandImport(tokens[i:end], effective, baseDir, snippets, sigils, scope, scopes); ok {
					out = append(out, sub...)
					if len(imported) > 0 {
						effective = resolve(effective, imported)
					}
					i = end
					continue
				}
			}
		}

		t.Text = substitute(t.Text, effective)
		out = append(out, t)
		i++
	}
	if len(effective) > 0 {
		scopes[scope] = effective
	}
	return out, own
}

// expandImport resolves the tokens of an import line, with the "import" keyword
// left out, to what the line stands for: a snippet filled with the line's
// arguments, or a file inlined. It reports false when the line names neither,
// which is what leaves a missing import for the native adapter to complain
// about. For a file it also returns the file's top-level consts so the caller
// can merge them into its own scope; a snippet's consts stay in the snippet.
func expandImport(
	line []caddyfile.Token,
	effective map[string]string,
	baseDir string,
	snippets map[string][]caddyfile.Token,
	sigils map[string]bool,
	scope string,
	scopes map[string]map[string]string,
) ([]caddyfile.Token, map[string]string, bool) {
	if len(line) == 0 {
		return nil, nil, false
	}
	name := substitute(line[0].Text, effective)
	if body, ok := snippets[name]; ok {
		args := make([]string, len(line)-1)
		for k := 1; k < len(line); k++ {
			args[k-1] = substitute(line[k].Text, effective)
		}
		filled := reline(substituteArgs(body, args), line[0].Line*100000)
		sub, _ := expandRange(filled, effective, baseDir, snippets, sigils, scope, scopes)
		return sub, nil, true
	}
	target := line[0]
	target.Text = name
	if sub, ok := readImport(target, baseDir); ok {
		sub = reline(sub, line[0].Line*100000)
		out, own := expandRange(sub, effective, filepath.Dir(target.File), snippets, sigils, scope, scopes)
		return out, own, true
	}
	return nil, nil, false
}

// Sigil marks a snippet definition as promotable: the mark is stripped where
// the definition is emitted and the bare name becomes an import of it.
const Sigil = "!"

// markSigil records the name of a snippet definition marked with the sigil and
// strips the mark from the header, so the name is usable bare from that point
// on and Caddy never sees the mark.
func markSigil(out []caddyfile.Token, sigils map[string]bool) {
	if len(out) < 2 || out[len(out)-1].Text != "{" {
		return
	}
	header := out[len(out)-2].Text
	if !strings.HasPrefix(header, "("+Sigil) || !strings.HasSuffix(header, ")") {
		return
	}
	name := strings.TrimSuffix(strings.TrimPrefix(header, "("+Sigil), ")")
	if name == "" {
		return
	}
	sigils[name] = true
	out[len(out)-2].Text = "(" + name + ")"
}
