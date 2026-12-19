package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Behavior that arrives with the engine after carve-rs 0.1.13.

const captionAfterTable = "|= A |\n| x |\n\nTable 1: caption\n"

// caption-looking-paragraph is on by default in Carve 0.2 (UPGRADING.md, the
// `lint --caption-hints` row; spec/0.2/data/lint-rules.json), so plain -lint
// reports it without -caption-hints.
func TestCaptionHints_OffWithoutTheFlag(t *testing.T) {
	content := lintSite(t, captionAfterTable)
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(logged, "caption-looking-paragraph") {
		t.Errorf("0.2 reports the caption hint by default: %q", logged)
	}
}

func TestCaptionHints_ReportsAndImpliesLint(t *testing.T) {
	content := lintSite(t, captionAfterTable)
	logged, err := runCapture(t, "--content", content, "--quiet", "--caption-hints")
	if err != nil {
		t.Fatalf("-caption-hints must not fail the run: %v", err)
	}
	want := filepath.Join(content, "page.crv") + ":4:1: caption-looking-paragraph: "
	if !strings.Contains(logged, want) {
		t.Errorf("expected %q in %q", want, logged)
	}
}

// heading-marker-mixed is a style rule, off by default since Carve 0.2.3:
// -lint-strict passes the page until -lint-rule switches the rule on.
func TestLintStrict_StyleRuleOffByDefault(t *testing.T) {
	content := lintSite(t, "= A\n\n# B\n")
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-strict")
	if err != nil {
		t.Fatalf("-lint-strict failed on an off-by-default style rule: %v, %q", err, logged)
	}
	if strings.Contains(logged, "heading-marker-mixed") {
		t.Errorf("heading-marker-mixed is off by default: %q", logged)
	}
}

// carve-go reports no severity, so a switched-on style rule counts like any
// other finding under -lint-strict.
func TestLintStrict_CountsSwitchedOnStyleRule(t *testing.T) {
	content := lintSite(t, "= A\n\n# B\n")
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-strict", "--lint-rule", "heading-marker-mixed=on")
	if err == nil {
		t.Fatalf("-lint-strict passed a page that mixes heading markers: %q", logged)
	}
	want := filepath.Join(content, "page.crv") + ":1:1: heading-marker-mixed: "
	if !strings.Contains(logged, want) {
		t.Errorf("expected %q in %q", want, logged)
	}
}

func TestLintRule_ImpliesLint(t *testing.T) {
	content := lintSite(t, "= A\n\n# B\n")
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-rule", "heading-marker-mixed=on")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(logged, "heading-marker-mixed") {
		t.Errorf("-lint-rule must run the lint pass: %q", logged)
	}
}

func TestLintRule_SwitchesDefaultRuleOff(t *testing.T) {
	content := lintSite(t, captionAfterTable)
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-strict", "--lint-rule", "caption-looking-paragraph=off")
	if err != nil {
		t.Fatalf("a switched-off rule still failed -lint-strict: %v, %q", err, logged)
	}
}

func TestLintRule_LaterPairWins(t *testing.T) {
	content := lintSite(t, "= A\n\n# B\n")
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-strict",
		"--lint-rule", "heading-marker-mixed=on", "--lint-rule", "heading-marker-mixed=off")
	if err != nil {
		t.Fatalf("the later pair must win: %v, %q", err, logged)
	}
}

func TestLintRule_RefusesMalformedPair(t *testing.T) {
	content := lintSite(t, "a\n")
	for _, pair := range []string{"heading-marker-mixed", "=on"} {
		if _, err := runCapture(t, "--content", content, "--quiet", "--lint-rule", pair); err == nil {
			t.Errorf("-lint-rule %q was accepted", pair)
		}
	}
}

func TestLintRule_EngineRefusesUnknownNameAndValue(t *testing.T) {
	content := lintSite(t, "a\n")
	for _, pair := range []string{"no-such-rule=on", "heading-marker-mixed=yes"} {
		_, err := runCapture(t, "--content", content, "--quiet", "--lint-rule", pair)
		if err == nil {
			t.Errorf("-lint-rule %q was accepted", pair)
			continue
		}
		t.Logf("%s: %v", pair, err)
	}
}

func TestLintRule_EngineRefusesUnknownNameWithoutPages(t *testing.T) {
	content := filepath.Join(t.TempDir(), "content")
	writeFile(t, filepath.Join(content, "notes.txt"), "not carve\n")
	if _, err := runCapture(t, "--content", content, "--quiet", "--lint-rule", "no-such-rule=on"); err == nil {
		t.Error("an unknown rule passed a tree with no Carve file")
	}
}

func TestLintStrict_CanonicalBreakIsClean(t *testing.T) {
	content := lintSite(t, "a\n\n***\n\nb\n")
	logged, err := runCapture(t, "--content", content, "--quiet", "--lint-strict")
	if err != nil {
		t.Fatalf("-lint-strict failed a page with a *** break: %v, %q", err, logged)
	}
}

func TestIncludes_TableRowsAndColumns(t *testing.T) {
	content := filepath.Join(t.TempDir(), "content")
	writeFile(t, filepath.Join(content, "data", "plans.csv"),
		"Plan,Seats,Price\nStarter,1,0\n\"Team, annual\",10,99\nEnterprise,100,999\n")
	writeFile(t, filepath.Join(content, "page.crv"),
		"{table}\n{{ data/plans.csv @code:csv @rows:2-3 @cols:\"Seats,Plan\" }}\n")
	runCLI(t, "--content", content, "--includes", "--quiet")

	got := readPage(t, filepath.Join(content, "page.html"))
	for _, want := range []string{
		`<tr><th scope="col">Seats</th><th scope="col">Plan</th></tr>`,
		`<tr><td>1</td><td>Starter</td></tr>`,
		`<tr><td>10</td><td>Team, annual</td></tr>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Enterprise", "Price", "{{"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%q should not be in:\n%s", unwanted, got)
		}
	}
}

// carve-rs 0.1.13 panics on this body (spec corpus row 674).
func TestRun_BracedOpenerBeforeTerminalBackslashConverts(t *testing.T) {
	content := filepath.Join(t.TempDir(), "content")
	writeFile(t, filepath.Join(content, "page.crv"), "{*}\\\n")
	runCLI(t, "--content", content, "--quiet")

	got := readPage(t, filepath.Join(content, "page.html"))
	if !strings.Contains(got, "<p>{*}<br>\n</p>") {
		t.Errorf("unexpected render:\n%s", got)
	}
}
