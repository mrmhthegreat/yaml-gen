// Package modules holds the typed Go struct for every top-level section of
// the master config (m.yaml). One file per section.
//
// Every module exposes the same surface so a downstream generator can ask
// for any one in isolation:
//
//	type FooModule struct { ... }                            // typed shape
//	func (m *FooModule) Validate(cfg *config.Config) []errors.ValidationError
//
// Validate() never panics and never returns early — it accumulates ALL
// problems so the user sees the full list from one generator run.
package modules
