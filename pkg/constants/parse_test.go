package constants

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

func TestJoinTextAndRender(t *testing.T) {
	toks := []caddyfile.Token{
		{Text: "respond", Line: 1},
		{Text: "hello world", Line: 1},
		{Text: "200", Line: 1},
	}
	if got := joinText(toks[1:2]); got != "hello world" {
		t.Fatalf("joinText = %q, want \"hello world\"", got)
	}
	out := string(render(toks))
	want := "respond \"hello world\" 200\n"
	if out != want {
		t.Fatalf("render = %q, want %q", out, want)
	}
}

func TestReadImportGlobAndNoMatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.inc"), []byte("tls internal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.inc"), []byte("encode gzip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tok := caddyfile.Token{Text: filepath.Join(dir, "*.inc"), Line: 1}
	got, ok := readImport(tok, "")
	if !ok || len(got) == 0 {
		t.Fatalf("expected glob import to succeed, got (%v, %v)", got, ok)
	}

	nomatch := caddyfile.Token{Text: filepath.Join(dir, "*.nomatch"), Line: 1}
	if res, ok := readImport(nomatch, ""); ok || res != nil {
		t.Fatalf("expected unmatched glob to return false, got (%v, %v)", res, ok)
	}
}
