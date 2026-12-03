package constants

import "testing"

func TestConstsGetScopeAndLen(t *testing.T) {
	c := NewConsts(map[string]map[string]string{
		"example.com": {
			"env":  "prod",
			"port": "8080",
		},
	})

	if v, ok := c.Get("example.com", "env"); !ok || v != "prod" {
		t.Fatalf("Get(env) = (%q, %v), want (\"prod\", true)", v, ok)
	}
	if _, ok := c.Get("example.com", "nope"); ok {
		t.Fatalf("expected false for unknown key")
	}
	if got := c.Scope("example.com"); got["port"] != "8080" {
		t.Fatalf("Scope() = %v, want port=8080", got)
	}
	if c.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", c.Len())
	}
}

func TestConstsNilAndMissingLookups(t *testing.T) {
	var nilConsts *Consts
	if _, ok := nilConsts.Get("example.com", "root"); ok {
		t.Fatalf("expected false on nil *Consts.Get")
	}
	if got := nilConsts.Scope("example.com"); got != nil {
		t.Fatalf("expected nil on nil *Consts.Scope, got %v", got)
	}
	if nilConsts.Len() != 0 {
		t.Fatalf("expected 0 on nil *Consts.Len, got %d", nilConsts.Len())
	}

	c := NewConsts(map[string]map[string]string{
		"a.com": {"k": "v"},
	})
	if _, ok := c.Get("missing.com", "k"); ok {
		t.Fatalf("expected false for missing scope")
	}
	if _, ok := c.Get("a.com", "missing"); ok {
		t.Fatalf("expected false for missing key")
	}
	if c.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", c.Len())
	}
}
