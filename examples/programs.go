// Package examples contains the local OpenUI programs used by the native demos.
package examples

import _ "embed"

//go:embed insights.oui
var Insights string

//go:embed signup.oui
var Signup string

//go:embed tickets.oui
var Tickets string
