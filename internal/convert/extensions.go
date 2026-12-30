package convert

import (
	"slices"

	carve "github.com/markup-carve/carve-go"
)

// bundleExtensionKeys makes up the bundle: every name in carve.StandardExtensions
// except carve.inlineFootnotesToParentheses, which rewrites footnotes and was
// never part of the 0.1 bundle.
//
// The dot and puml fence words are added because the graphviz and plantuml
// presets claim only their own word. A carve-go that lists them itself must not
// get them twice: the engine refuses a second claim of a fence name.
var bundleExtensionKeys = func() []string {
	var keys []string
	for _, name := range append(slices.Clone(carve.StandardExtensions), "carve.fencedRender.dot", "carve.fencedRender.puml") {
		if name != "carve.inlineFootnotesToParentheses" && !slices.Contains(keys, name) {
			keys = append(keys, name)
		}
	}
	return keys
}()

// bundleRenderers selects the standard renderer of every bundled extension
// that has one. The engine refuses one for carve.tab: carve.tabs renders it.
func bundleRenderers() map[string]string {
	out := make(map[string]string, len(bundleExtensionKeys))
	for _, name := range bundleExtensionKeys {
		if name != "carve.cite" && name != "carve.tab" {
			out[name] = "standard"
		}
	}
	return out
}

// bundleExtensions returns a fresh copy, so a caller holding the slice in
// carve.Options cannot reorder or truncate the package's own list.
func bundleExtensions() []string {
	out := make([]string, len(bundleExtensionKeys))
	copy(out, bundleExtensionKeys)
	return out
}
