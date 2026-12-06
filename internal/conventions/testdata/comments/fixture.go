// Package fixture has a doc comment the check must catch.
package fixture

/* A block comment the check must catch. */

//go:generate echo directives are allowed

func f() {} //nolint:unused // a nolint with a reason is allowed

// allowed by the fixture allowlist
var x = 1

var y = 2 // a trailing comment the check must catch
