package constants

import "testing"

func TestResolveChainingAndPlaceholders(t *testing.T) {
	inherited := map[string]string{
		"base": "/opt/app",
	}
	own := map[string]string{
		"full": "{sub}/bin",
		"sub":  "{base}/v1",
		"dyn":  "{http.request.uri.path}",
	}

	got := resolve(inherited, own)
	if got["full"] != "/opt/app/v1/bin" {
		t.Fatalf("full = %q, want \"/opt/app/v1/bin\"", got["full"])
	}
	if got["dyn"] != "{http.request.uri.path}" {
		t.Fatalf("dyn = %q, want \"{http.request.uri.path}\"", got["dyn"])
	}
	if _, exists := inherited["full"]; exists {
		t.Fatalf("inherited map was mutated")
	}
}

func TestResolveLeavesUnresolvedCyclesAndPreservesPlaceholders(t *testing.T) {
	own := map[string]string{
		"a": "{b}",
		"b": "{a}",
		"s": "{host}:{http.request.uri}",
	}
	got := resolve(nil, own)
	if got["s"] != "{host}:{http.request.uri}" {
		t.Fatalf("placeholders altered: got %q", got["s"])
	}
	if got["a"] == "" || got["b"] == "" {
		t.Fatalf("unexpected empty values in cycle: a=%q b=%q", got["a"], got["b"])
	}
}

func TestQuoteEscapesQuotesAndBackslashes(t *testing.T) {
	got := quote(`say "hi \ there"`)
	want := `"say \"hi \\ there\""`
	if got != want {
		t.Fatalf("quote = %q, want %q", got, want)
	}
}
