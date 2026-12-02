package constants

import (
	"os"
	"strings"
	"testing"
)

// normalize collapses runs of spaces/tabs and trims each line so assertions do
// not depend on the exact spacing the renderer chose.
func normalize(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func TestExpand(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "no const is returned unchanged",
			in:   "example.com {\n\troot * /srv/www\n}\n",
			want: "example.com {\n\troot * /srv/www\n}\n",
		},
		{
			name: "inline const at site level",
			in:   "example.com {\n\tconst site example.com\n\troot * /srv/www/{site}\n}\n",
			want: "example.com {\n\troot * /srv/www/example.com\n}\n",
		},
		{
			name: "block const at site level with self reference",
			in: "example.com {\n\tconst {\n\t\tsite example.com\n\t\troot /srv/www/{site}\n\t}\n\troot * {root}\n}\n",
			want: "example.com {\n\troot * /srv/www/example.com\n}\n",
		},
		{
			name: "const is visible to nested handler",
			in:   "example.com {\n\tconst root /srv/www/{site}\n\thandle {\n\t\troot * {root}\n\t}\n}\n",
			want: "example.com {\n\thandle {\n\t\troot * /srv/www/{site}\n\t}\n}\n",
		},
		{
			name: "handler const does not leak to sibling handler",
			in:   "example.com {\n\thandle {\n\t\tconst a 1\n\t\trespond {a}\n\t}\n\thandle {\n\t\trespond {a}\n\t}\n}\n",
			want: "example.com {\n\thandle {\n\t\trespond 1\n\t}\n\thandle {\n\t\trespond {a}\n\t}\n}\n",
		},
		{
			name: "sibling sites are isolated",
			in:   "a.com {\n\tconst site a.com\n\troot * /srv/{site}\n}\nb.com {\n\troot * /srv/{site}\n}\n",
			want: "a.com {\n\troot * /srv/a.com\n}\nb.com {\n\troot * /srv/{site}\n}\n",
		},
		{
			name: "unknown placeholder is left intact",
			in:   "example.com {\n\tconst site example.com\n\treverse_proxy {host}:{port}\n\troot * /srv/{site}\n}\n",
			want: "example.com {\n\treverse_proxy {host}:{port}\n\troot * /srv/example.com\n}\n",
		},
		{
			name: "chained consts resolve regardless of order",
			in:   "example.com {\n\tconst {\n\t\troot /srv/{site}\n\t\tsite example.com\n\t}\n\troot * {root}\n}\n",
			want: "example.com {\n\troot * /srv/example.com\n}\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Expand([]byte(tc.in))
			if err != nil {
				t.Fatalf("Expand: %v", err)
			}
			if normalize(string(got)) != normalize(tc.want) {
				t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(tc.want))
			}
		})
	}
}

func TestExpandDoesNotMutateInput(t *testing.T) {
	in := []byte("example.com {\n\tconst site example.com\n\troot * /srv/{site}\n}\n")
	orig := string(in)
	if _, err := Expand(in); err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if string(in) != orig {
		t.Errorf("input mutated:\n got %q\nwant %q", string(in), orig)
	}
}

func TestExpandEmpty(t *testing.T) {
	got, err := Expand(nil)
	if err != nil {
		t.Fatalf("Expand(nil): %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty output, got %q", string(got))
	}
}

func TestExpandQuotedValueWithSpaces(t *testing.T) {
	in := "example.com {\n\tconst {\n\t\tmsg hello world\n\t}\n\trespond {msg}\n}\n"
	want := "example.com {\n\trespond \"hello world\"\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandSnippetImport(t *testing.T) {
	in := `(site) {
	{args[0]} {
		const site {args[0]}
		const root /srv/www/{site}
		root * {root}
	}
}

import site domain.com
`
	want := `(site) {
	{args[0]} {
		root * /srv/www/{args[0]}
	}
}
domain.com {
	root * /srv/www/domain.com
}
`
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandPropagatesConstsIntoImportedFile(t *testing.T) {
	dir := t.TempDir()
	site := dir + "/www/domain.com"
	if err := os.MkdirAll(site, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(site+"/Archetype", []byte("root * {root}\nfile_server\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	in := `(site) {
	{args[0]} {
		const site {args[0]}
		const root ` + dir + `/www/{site}
		import {root}/Archetype
	}
}

import site domain.com
`
	want := `(site) {
	{args[0]} {
		import ` + dir + `/www/{args[0]}/Archetype
	}
}
domain.com {
	root * ` + dir + `/www/domain.com
	file_server
}
`
	got, err := ExpandIn([]byte(in), dir)
	if err != nil {
		t.Fatalf("ExpandIn: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandLeavesGlobAndMissingImports(t *testing.T) {
	in := "example.com {\n\tconst root /nonexistent-root-xyz\n\timport {root}/*/Archetype\n\timport {root}/missing/Archetype\n}\n"
	want := "example.com {\n\timport /nonexistent-root-xyz/*/Archetype\n\timport /nonexistent-root-xyz/missing/Archetype\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}