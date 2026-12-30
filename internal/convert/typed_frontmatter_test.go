package convert

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The opener `carve fmt` writes (CARVE-P11-011) and its lenient spellings
// reach Hugo as the delimiters Hugo reads (hugo-carve#55).
func TestConvert_TypedFrontMatterOpenerReachesHugo(t *testing.T) {
	cases := []struct {
		name, source, wantFM string
	}{
		{"yaml", "---yaml\ntitle: T\ndate: 2026-06-02\n---\n\n# T\n", "---\ntitle: T\ndate: 2026-06-02\n---\n"},
		{"yaml with one space", "--- yaml\ntitle: T\n---\n\n# T\n", "---\ntitle: T\n---\n"},
		{"bare", "---\ntitle: T\n---\n\n# T\n", "---\ntitle: T\n---\n"},
		{"bare with trailing tab", "---\t\ntitle: T\n---  \n\n# T\n", "---\t\ntitle: T\n---  \n"},
		{"uppercase token", "---YAML\ntitle: T\n---\n\n# T\n", "---\ntitle: T\n---\n"},
		{"toml", "---toml\ntitle = \"T\"\n---\n\n# T\n", "+++\ntitle = \"T\"\n+++\n"},
		{"json", "---json\n{\"title\": \"T\"}\n---\n\n# T\n", "{\"title\": \"T\"}"},
		{"crlf", "---yaml\r\ntitle: T\r\n---\r\n\r\n# T\r\n", "---\r\ntitle: T\r\n---\r\n"},
		{"bom", "\uFEFF---yaml\ntitle: T\n---\n\n# T\n", "\uFEFF---\ntitle: T\n---\n"},
		{"empty yaml", "---yaml\n---\n\n# T\n", "---\n---\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Convert(tc.source)
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			if res.FrontMatter != tc.wantFM {
				t.Errorf("front matter = %q, want %q", res.FrontMatter, tc.wantFM)
			}
			if !strings.HasPrefix(res.Output, tc.wantFM) {
				t.Errorf("output does not lead with the front matter:\n%s", res.Output)
			}
			if !strings.Contains(res.BodyHTML, "<h1>T</h1>") {
				t.Errorf("body lost: %q", res.BodyHTML)
			}
			again, err := Convert(res.Output)
			if err != nil || again.FrontMatter != res.FrontMatter {
				t.Errorf("second pass changed the front matter: %q, %v", again.FrontMatter, err)
			}
		})
	}
}

// Lines the grammar does not read as an opener stay body, as before.
func TestConvert_NonOpenerDashLinesAreBody(t *testing.T) {
	for _, source := range []string{
		"---  yaml\ntitle: T\n---\n\nbody\n",
		"---\tyaml\ntitle: T\n---\n\nbody\n",
		"---ya-ml\ntitle: T\n---\n\nbody\n",
		"----\ntitle: T\n---\n\nbody\n",
	} {
		res, err := Convert(source)
		if err != nil {
			t.Fatalf("Convert(%q): %v", source, err)
		}
		if res.FrontMatter != "" {
			t.Errorf("Convert(%q) took front matter %q", source, res.FrontMatter)
		}
	}
}

// A format Hugo cannot read stops the build instead of dropping the block.
func TestConvert_FrontMatterFormatHugoCannotReadIsAnError(t *testing.T) {
	for source, want := range map[string]string{
		"---neon\ntitle: T\n---\n\nbody\n":   `front matter format "neon" has no Hugo equivalent`,
		"---json\n[1, 2]\n---\n\nbody\n":     "not a JSON object",
		"---json\nnull\n---\n\nbody\n":       "not a JSON object",
		"{#a}\n---json\nnull\n---\n\nbody\n": "not a JSON object",
		"{#a}\n---neon\nt: T\n---\n\nbody\n": `format "neon"`,
	} {
		_, err := Convert(source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Convert(%q) error = %v, want %q", source, err, want)
		}
	}
}

// A `---` line after the front matter is text (C2-B-161), not a second block.
func TestConvert_DashLineAfterFrontMatterKeepsTheBody(t *testing.T) {
	for _, head := range []string{
		"---yaml\ntitle: T\n---\n", "---\ntitle: T\n---\n", "+++\ntitle = \"T\"\n+++\n", "---\r\ntitle: T\r\n---\r\n",
	} {
		res, err := Convert(head + "---\n\n# Keep me\n")
		if err != nil {
			t.Fatalf("Convert(%q): %v", head, err)
		}
		if !strings.Contains(res.BodyHTML, "<p>\u2014</p>") || !strings.Contains(res.BodyHTML, "<h1>Keep me</h1>") {
			t.Errorf("after %q the body is %q", head, res.BodyHTML)
		}
	}
}

// Attributes may precede a typed block that opens the document (C2-B-161, C2-B-233).
func TestConvert_AttributedFrontMatterReachesHugo(t *testing.T) {
	const want = "---\ntitle: T\ndraft: true\n---\n"
	for _, lead := range []string{"{#meta}\n", "{#meta}\n{.a}\n", "  {#meta} \n", "\t{#meta}\n", "\uFEFF{#meta}\n", "{#meta}\n%% note\n", "{#meta}\n%% note\n{.a}\n"} {
		source := lead + "---yaml\ntitle: T\ndraft: true\n---\n\n# Body\n"
		res, err := Convert(source)
		if err != nil {
			t.Fatalf("Convert(%q): %v", source, err)
		}
		if strings.TrimPrefix(res.FrontMatter, "\uFEFF") != want || !strings.Contains(res.BodyHTML, "<h1>Body</h1>") {
			t.Errorf("Convert(%q) = front matter %q, body %q", source, res.FrontMatter, res.BodyHTML)
		}
	}
}

func TestConvert_OtherAttributedBlocksStayInTheBody(t *testing.T) {
	for _, source := range []string{
		"\n---yaml\ntitle: T\n---\n\nbody\n",
		"%% note\n---yaml\ntitle: T\n---\n\nbody\n",
		"{#meta}\n%%%\nnote\n%%%\n---yaml\ntitle: T\n---\n\nbody\n",
		"{#meta}\n\n---yaml\ntitle: T\n---\n\nbody\n",
		"{#meta}\n---\ntitle: T\n---\n\nbody\n",
		"{{ part.crv }}\n---yaml\ntitle: T\n---\n\nbody\n",
	} {
		res, err := Convert(source)
		if err != nil {
			t.Fatalf("Convert(%q): %v", source, err)
		}
		if res.FrontMatter != "" || !strings.Contains(res.BodyHTML, "body") {
			t.Errorf("Convert(%q) = front matter %q, body %q", source, res.FrontMatter, res.BodyHTML)
		}
	}
}

func TestConvert_TypedDashLineAfterFrontMatterIsText(t *testing.T) {
	for body, want := range map[string]string{
		"---yaml\nKept.\n":              "<p>\u2014yaml\nKept.</p>",
		"---yaml\na: 1\n---\n\nKept.\n": "<p>\u2014yaml\na: 1\n\u2014</p>\n<p>Kept.</p>",
	} {
		res, err := Convert("---yaml\ntitle: T\n---\n" + body)
		if err != nil || strings.TrimSpace(res.BodyHTML) != want {
			t.Errorf("body %q = %q, %v, want %q", body, res.BodyHTML, err, want)
		}
	}
}

func TestConvert_DashLineAfterFrontMatterFitsTheProfileCap(t *testing.T) {
	body := "---\n" + strings.Repeat("a", 9_996)
	if _, err := ConvertWithOptions("---\ntitle: T\n---\n"+body, Options{Profile: "minimal"}); err != nil {
		t.Error(err)
	}
}

// The engine reads an unclosed block to the end of the file (C2-B-163), so
// converting it would publish a page without its text.
func TestConvert_UnclosedFrontMatterIsAnError(t *testing.T) {
	for source, line := range map[string]string{
		"---yaml\ntitle: T\n# Lost\n": "line 1:",
		"---\n\nLost\n":               "line 1:",
		// The engine's offsets do not fit a source with invalid bytes.
		strings.Repeat("\xff", 10) + "\n\n---yaml\n":                "front matter",
		"{#meta}\n---yaml\ntitle: T\n\nLost\n":                      "line 2:",
		"---\ntitle: T\n---\n\nKept.\n\n---yaml\nnote: x\n\nLost\n": "line 7:",
	} {
		_, err := Convert(source)
		if !errors.Is(err, ErrUnclosedFrontMatter) || !strings.HasPrefix(err.Error(), line) {
			t.Errorf("Convert(%q) error = %v, want it at %s", source, err, line)
		}
	}
}

func TestOpenerLine_SkipsTheAttributes(t *testing.T) {
	source := "---\ntitle: T\n---\n\n{#meta}\n%% note\n---yaml\nLost\n"
	attributes := strings.Index(source, "{#meta}")
	for start, want := range map[int]int{attributes: 7, strings.Index(source, "---yaml"): 7, len(source) - 5: 8, len(source): 9} {
		if got := openerLine(source, start); got != want {
			t.Errorf("openerLine at %d = %d, want %d", start, got, want)
		}
	}
}

func TestConvert_UnclosedFrontMatterInAnIncludeNamesTheFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "frag.crv"), []byte("---yaml\nx: 1\n\nLost\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := ConvertWithOptions("{{ frag.crv }}\n", Options{Includes: true, IncludeRoot: root, SourcePath: filepath.Join(root, "page.crv")})
	if !errors.Is(err, ErrUnclosedFrontMatter) || !strings.HasPrefix(err.Error(), "frag.crv: ") {
		t.Errorf("error = %v, want it to name frag.crv", err)
	}
}
