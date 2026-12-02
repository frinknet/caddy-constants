// Package caddy_constants is the plugin entry point. Its init mirrors the sister
// plugins: it makes the registration calls that wire the layer plugin into
// Caddy. xcaddy blank-imports this package so init() runs in the build.
package caddy_constants

import (
	"github.com/caddyserver/caddy/v2/caddyconfig"
	caddyfileadapter "github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/frinknet/caddy-constants/pkg/constants"
)

func init() {
	caddyconfig.RegisterAdapter("constants", Adapter{})
}

// Adapter wraps the native Caddyfile adapter after running the
// const-expansion pass on the input.
type Adapter struct{}

func (Adapter) Adapt(body []byte, options map[string]interface{}) ([]byte, []caddyconfig.Warning, error) {
	expanded, err := constants.Expand(body)

	if err != nil {
		return nil, nil, err
	}

	return caddyfileadapter.Adapter{}.Adapt(expanded, options)
}
