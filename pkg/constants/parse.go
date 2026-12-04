package constants

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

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
			name := strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(t.Text, "("), ")"), Sigil)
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
// it declares and the indices of tokens to remove from the output. Const
// directives inside nested blocks are left for the recursion.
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
