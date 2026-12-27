package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The example loads no script, so the stylesheet may hide only what it can show again.
func TestStylesheetHidesNothingForGood(t *testing.T) {
	css, err := os.ReadFile(filepath.Join("..", "..", "example", "assets", "css", "carve.css"))
	if err != nil {
		t.Fatal(err)
	}
	for reason, rule := range map[string]string{
		"a static code group has no radio":  ".code-group-radio ~ .code-group-panel { display: none; }",
		"the seventh tab shows its panel":   ".code-group-radio:nth-of-type(7):checked ~ .code-group-panel:nth-of-type(7)",
		"every tab past the list shows one": ".code-group-radio:nth-of-type(n + 13):checked ~ .code-group-panel:nth-of-type(n + 13) { display: block; }",
		"a spoiler opens without a script":  "span.spoiler:is(:hover, .revealed, .spoiler-revealed) {",
		"a spoiler block opens without one": "div.spoiler:is(:hover, .revealed) > :not(:first-child) {",
	} {
		if !strings.Contains(string(css), rule) {
			t.Errorf("%s: no rule %q", reason, rule)
		}
	}
	if n := strings.Count(string(css), "display: none"); n != 2 {
		t.Errorf("display: none appears %d times, want only the panel and summary marker rules", n)
	}
}
