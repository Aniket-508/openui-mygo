// Package examples contains the local OpenUI programs used by the native demos.
package examples

import _ "embed"

// Insights charts a week of orders, filtered by a bound region Select.
//
//go:embed insights.oui
var Insights string

// Signup is a validated sign-up form.
//
//go:embed signup.oui
var Signup string

// Showcase is a launch brief that uses nearly every component family:
// charts, tabs, an accordion, a table of tags, lists, a feedback form and
// follow-up suggestions.
//
//go:embed showcase.oui
var Showcase string

// Tickets prices event passes from a $guests count the buttons change.
//
//go:embed tickets.oui
var Tickets string
