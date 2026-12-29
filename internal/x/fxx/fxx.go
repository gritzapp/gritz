// Package fxx holds fx helpers.
package fxx

import "go.uber.org/fx"

// NopLifecycle drops the hooks appended to it, for a component built outside
// an fx app and started and stopped by hand.
var NopLifecycle fx.Lifecycle = nopLifecycle{}

type nopLifecycle struct{}

func (nopLifecycle) Append(fx.Hook) {}
