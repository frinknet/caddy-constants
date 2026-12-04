package constants

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func normalize(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}

func TestExpandBasicAndScoped(t *testing.T) {
	in := `
:8080 {
	const {
		root /srv/app
		mode prod
	}
	root * {root}
	handle /health {
		const mode dev
		respond "ok-{mode}-{root}" 200
	}
	respond "main-{mode}" 200
}
`
	want := `
:8080 {
	root * /srv/app
	handle /health {
		respond ok-dev-/srv/app 200
	}
	respond main-prod 200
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

func TestExpandNestedBlockAndGlobImport(t *testing.T) {
	dir := t.TempDir()
	fragDir := dir + "/fragments"
	if err := os.MkdirAll(fragDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fragDir+"/01.conf", []byte("header X-Mode {mode}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fragDir+"/02.conf", []byte("respond \"ok-{mode}\" 200\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	in := "example.com {\n\tconst mode strict\n\timport " + fragDir + "/*.conf\n}\n"
	want := "example.com {\n\theader X-Mode strict\n\trespond ok-strict 200\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandSnippetsWithArgsAllAndNestedConst(t *testing.T) {
	in := "(svc) {\n\tconst tier {args[0]}\n\thandle /{tier} {\n\t\trespond \"{args[:]}\" 200\n\t}\n}\nexample.com {\n\timport svc edge primary backup\n}\n"
	want := "(svc) {\n\thandle /{args[0]} {\n\t\trespond {args[:]} 200\n\t}\n}\nexample.com {\n\thandle /edge {\n\t\trespond \"edge primary backup\" 200\n\t}\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandWhitespaceOnlyInput(t *testing.T) {
	in := "   \n\t\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand whitespace: %v", err)
	}
	if string(got) != in {
		t.Errorf("expected unchanged whitespace input %q, got %q", in, string(got))
	}
}

func TestExpandSigilFromInlinedFile(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.caddy")
	if err := os.WriteFile(base, []byte("(!host:site) {\n\t{args[0]} {\n\t\troot * /srv/www/{args[0]}\n\t}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "import " + base + "\n\nhost:site example.com\n"
	want := "(host:site) {\n\t{args[0]} {\n\t\troot * /srv/www/{args[0]}\n\t}\n}\nexample.com {\n\troot * /srv/www/example.com\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandSigilFromInlinedSiteFile(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.caddy")
	site := filepath.Join(dir, "example.com", "Archetype")
	if err := os.MkdirAll(filepath.Dir(site), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "(!host:site) {\n\t{args[0]} {\n\t\tconst siteroot " + dir + "/{args[0]}\n\t\timport {siteroot}/Archetype\n\t}\n}\n(!site:app) {\n\tconst app {args[0]}\n}\n"
	if err := os.WriteFile(base, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(site, []byte("site:app authors.bet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "import " + base + "\n\nhost:site example.com\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	out := string(got)
	if strings.Contains(out, "!host:site") || strings.Contains(out, "!site:app") {
		t.Errorf("sigil marks left in output:\n%s", out)
	}
	if strings.Contains(out, "site:app authors.bet") {
		t.Errorf("bare sigil reference left unexpanded:\n%s", out)
	}
	if !strings.Contains(out, "example.com {") {
		t.Errorf("host:site reference not expanded:\n%s", out)
	}
}

// The tests below pin const-path imports: a file reached through a const path
// (import {dir}/file) must contribute its snippets, sigils, and top-level
// consts to the importing scope, exactly like a literal import. They guard the
// single-pass traversal against regressing to a tree that is missing the
// const-path branches.

func TestExpandSigilDefinedBehindConstPathImport(t *testing.T) {
	dir := t.TempDir()
	defs := filepath.Join(dir, "defs.caddy")
	if err := os.WriteFile(defs, []byte("(!host:site) {\n\t{args[0]} {\n\t\troot * /srv/www/{args[0]}\n\t}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "const d " + dir + "\nimport {d}/defs.caddy\n\nhost:site example.com\n"
	want := "(host:site) {\n\t{args[0]} {\n\t\troot * /srv/www/{args[0]}\n\t}\n}\nexample.com {\n\troot * /srv/www/example.com\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandSnippetDefinedBehindConstPathImport(t *testing.T) {
	dir := t.TempDir()
	defs := filepath.Join(dir, "defs.caddy")
	if err := os.WriteFile(defs, []byte("(inner) {\n\trespond \"in-{args[0]}\" 200\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "const d " + dir + "\nimport {d}/defs.caddy\n\n:80 {\n\timport inner hi\n}\n"
	want := "(inner) {\n\trespond in-{args[0]} 200\n}\n:80 {\n\trespond in-hi 200\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandConstDefinedBehindConstPathImportVisibleToParent(t *testing.T) {
	dir := t.TempDir()
	defs := filepath.Join(dir, "defs.caddy")
	if err := os.WriteFile(defs, []byte("const shared from-imported\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "const d " + dir + "\nimport {d}/defs.caddy\n\n:80 {\n\trespond \"{shared}\" 200\n}\n"
	want := ":80 {\n\trespond from-imported 200\n}\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if normalize(string(got)) != normalize(want) {
		t.Errorf("got:\n%s\nwant:\n%s", normalize(string(got)), normalize(want))
	}
}

func TestExpandSigilDefinedInConstPathFileUsedInSiblingInlinedFile(t *testing.T) {
	dir := t.TempDir()
	defs := filepath.Join(dir, "defs.caddy")
	site := filepath.Join(dir, "site.caddy")
	if err := os.WriteFile(defs, []byte("(!site:app) {\n\troot * /srv/{args[0]}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(site, []byte("site:app authors.bet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "const d " + dir + "\nimport {d}/defs.caddy\nimport " + site + "\n"
	got, err := Expand([]byte(in))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	out := string(got)
	if strings.Contains(out, "!site:app") {
		t.Errorf("sigil mark left in output:\n%s", out)
	}
	if strings.Contains(out, "site:app authors.bet") {
		t.Errorf("bare sigil reference left unexpanded:\n%s", out)
	}
	if !strings.Contains(out, "root * /srv/authors.bet") {
		t.Errorf("site:app reference not expanded:\n%s", out)
	}
}
