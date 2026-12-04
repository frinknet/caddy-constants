package constants

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
)

func requestWithReplacer(host string) (*http.Request, *caddy.Replacer) {
	repl := caddy.NewReplacer()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = host
	r = r.WithContext(context.WithValue(r.Context(), caddy.ReplacerCtxKey, repl))
	return r, repl
}

func TestConstsHandlerSetsPlaceholders(t *testing.T) {
	SetActive(NewConsts(map[string]map[string]string{
		"": {"thing": "authors.bet"},
	}))
	defer SetActive(nil)

	r, repl := requestWithReplacer("example.com")
	var called bool
	h := &ConstsHandler{}
	err := h.ServeHTTP(httptest.NewRecorder(), r, caddyhttp.HandlerFunc(func(http.ResponseWriter, *http.Request) error {
		called = true
		return nil
	}))
	if err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if !called {
		t.Fatal("next handler was not called")
	}
	if got, ok := repl.GetString("const.thing"); !ok || got != "authors.bet" {
		t.Errorf("const.thing = %q, %v; want authors.bet, true", got, ok)
	}
}

func TestConstsHandlerLoadsRequestScope(t *testing.T) {
	SetActive(NewConsts(map[string]map[string]string{
		"example.com": {"root": "/srv/example"},
		"other.com":   {"root": "/srv/other"},
	}))
	defer SetActive(nil)

	r, repl := requestWithReplacer("example.com")
	h := &ConstsHandler{}
	if err := h.ServeHTTP(httptest.NewRecorder(), r, caddyhttp.HandlerFunc(func(http.ResponseWriter, *http.Request) error { return nil })); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if got, _ := repl.GetString("const.root"); got != "/srv/example" {
		t.Errorf("const.root = %q; want /srv/example", got)
	}
}

func TestConstsHandlerExplicitScope(t *testing.T) {
	SetActive(NewConsts(map[string]map[string]string{
		"global": {"region": "eu"},
	}))
	defer SetActive(nil)

	r, repl := requestWithReplacer("example.com")
	h := &ConstsHandler{Scope: "global"}
	if err := h.ServeHTTP(httptest.NewRecorder(), r, caddyhttp.HandlerFunc(func(http.ResponseWriter, *http.Request) error { return nil })); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if got, _ := repl.GetString("const.region"); got != "eu" {
		t.Errorf("const.region = %q; want eu", got)
	}
}

func TestConstsDirectiveAdapts(t *testing.T) {
	adapter := caddyconfig.GetAdapter("caddyfile")
	if adapter == nil {
		t.Fatal("caddyfile adapter is not registered")
	}
	body := []byte(":80 {\n\tconsts\n\trespond \"ok\" 200\n}\n")
	out, _, err := adapter.Adapt(body, nil)
	if err != nil {
		t.Fatalf("Adapt: %v", err)
	}
	if !strings.Contains(string(out), `"handler":"consts"`) {
		t.Errorf("adapted config does not contain the consts handler:\n%s", out)
	}
}
