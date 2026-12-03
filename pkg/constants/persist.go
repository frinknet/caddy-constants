package constants

import (
	"maps"
	"sync"
)

// Consts holds a read-only snapshot of resolved constants keyed by scope
// (for example, "" for root/global, a site block header, or a scoped path).
type Consts struct {
	scopes map[string]map[string]string
}

// NewConsts returns an immutable Consts view from collected scope maps.
func NewConsts(scopes map[string]map[string]string) *Consts {
	if len(scopes) == 0 {
		return &Consts{}
	}
	copied := make(map[string]map[string]string, len(scopes))
	for scope, kv := range scopes {
		if len(kv) == 0 {
			continue
		}
		inner := make(map[string]string, len(kv))
		maps.Copy(inner, kv)
		copied[scope] = inner
	}
	return &Consts{scopes: copied}
}

// Get returns the constant value for key within scope and whether it exists.
func (c *Consts) Get(scope, key string) (string, bool) {
	if c == nil || len(c.scopes) == 0 {
		return "", false
	}
	kv, ok := c.scopes[scope]
	if !ok {
		return "", false
	}
	val, ok := kv[key]
	return val, ok
}

// Scope returns a fresh copy of all constants in the given scope.
func (c *Consts) Scope(scope string) map[string]string {
	if c == nil || len(c.scopes) == 0 {
		return nil
	}
	kv, ok := c.scopes[scope]
	if !ok || len(kv) == 0 {
		return nil
	}
	out := make(map[string]string, len(kv))
	maps.Copy(out, kv)
	return out
}

// Len reports how many scopes are stored.
func (c *Consts) Len() int {
	if c == nil {
		return 0
	}
	return len(c.scopes)
}

var (
	activeMu     sync.RWMutex
	activeConsts *Consts
)

// SetActive records the latest read-only Consts snapshot produced during adaptation.
func SetActive(c *Consts) {
	activeMu.Lock()
	defer activeMu.Unlock()
	if c == nil {
		activeConsts = &Consts{}
		return
	}
	activeConsts = NewConsts(c.scopes)
}

// Active returns the current read-only Consts snapshot for runtime/template lookups.
func Active() *Consts {
	activeMu.RLock()
	defer activeMu.RUnlock()
	if activeConsts == nil {
		return &Consts{}
	}
	return activeConsts
}
