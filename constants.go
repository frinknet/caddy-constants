// Package caddy_constants is the plugin entry point. The const expansion and
// the consts runtime handler live in pkg/constants, whose init registrations
// run because this package blank-imports it.
package caddy_constants

import _ "github.com/frinknet/caddy-constants/pkg/constants"
