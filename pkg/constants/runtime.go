package constants

import (
	"net/http"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"go.uber.org/zap"
)

func init() {
	// `consts` sets the active consts as request placeholders named
	// "const.<name>", so templates read them with {{ph "const.thing"}}. It must
	// run before templates so the vars are set by render time.
	caddy.RegisterModule(ConstsHandler{})
	httpcaddyfile.RegisterHandlerDirective("consts", parseConstsDirective)
	httpcaddyfile.RegisterDirectiveOrder("consts", httpcaddyfile.Before, "templates")
}

// ConstsHandler exposes the active consts to the request replacer as
// "const.<name>" placeholders. The values come from the read-only Active
// snapshot, so a template can read a const but never change it.
type ConstsHandler struct {
	// Scope is an optional explicit scope key to load in addition to the
	// request's own site scope and the file scope.
	Scope  string `json:"scope,omitempty"`
	logger *zap.Logger
}

// CaddyModule returns the Caddy module information.
func (ConstsHandler) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.consts",
		New: func() caddy.Module { return new(ConstsHandler) },
	}
}

// Provision implements caddy.Provisioner.
func (h *ConstsHandler) Provision(ctx caddy.Context) error {
	h.logger = ctx.Logger()
	return nil
}

// ServeHTTP implements caddyhttp.MiddlewareHandler.
func (h *ConstsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	repl, ok := r.Context().Value(caddy.ReplacerCtxKey).(*caddy.Replacer)
	if !ok {
		return next.ServeHTTP(w, r)
	}
	active := Active()
	for _, scope := range h.scopes(r) {
		for name, value := range active.Scope(scope) {
			repl.Set("const."+name, value)
		}
	}
	return next.ServeHTTP(w, r)
}

// scopes returns the scope keys to load for a request: the file scope, the
// handler's explicit scope, and the request's own site scope.
func (h *ConstsHandler) scopes(r *http.Request) []string {
	scopes := []string{""}
	if h.Scope != "" {
		scopes = append(scopes, h.Scope)
	}
	if host := r.Host; host != "" {
		scopes = append(scopes, host)
	}
	return scopes
}

// parseConstsDirective parses `consts [<scope>]`.
func parseConstsDirective(h httpcaddyfile.Helper) (caddyhttp.MiddlewareHandler, error) {
	h.Next() // consume directive name
	var handler ConstsHandler
	if h.NextArg() {
		handler.Scope = h.Val()
	}
	return &handler, nil
}
