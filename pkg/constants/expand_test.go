package constants

import (
	"os"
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
