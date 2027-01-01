package convert

import (
	"strings"
	"testing"
)

const titled = "---\ntitle: My Title\n---\n\n"

// The layout prints the title, so a heading that repeats it goes. Its id stays
// on the section, where every reference to the heading leads.
func TestTitleHeading_IsDroppedAndItsIDStays(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		opts   Options
		want   []string
	}{
		"unreferenced": {titled + "# My Title\n\nText.\n", Options{DropTitleHeading: true}, []string{"<section id=\"My-Title\">\n  <p>Text.</p>"}},
		"explicit id": {
			titled + "{#top .lead}\n# My Title\n\n[up](#top) </#top>\n", Options{DropTitleHeading: true},
			[]string{`<section id="top">`, `<a href="#top">up</a>`, `<a href="#top">My Title</a>`},
		},
		"heading text": {
			titled + "# My Title\n\n[My Title][] [x][My Title]\n", Options{DropTitleHeading: true},
			[]string{`<section id="My-Title">`, `<a href="#My-Title">My Title</a>`, `<a href="#My-Title">x</a>`},
		},
		"inline markup": {titled + "# /My/ *`Title`*\n\n[My Title][]\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`, `<a href="#My-Title">`}},
		"id inside the heading": {
			titled + "# [My]{#a} [Title]{.x #b}\n\n[a](#a) [b](#b)\n", Options{DropTitleHeading: true},
			[]string{"<section id=\"My-Title\">\n  <a id=\"a\"></a><a id=\"b\"></a>\n  <p>"},
		},
		"table of contents": {
			titled + "# My Title\n\n## Part\n\nText.\n", Options{DropTitleHeading: true, Extensions: true},
			[]string{`<li><a href="#My-Title">My Title</a>`, `<section id="My-Title">`, `<span class="section-number">1.1</span> Part`},
		},
		"only a heading":     {titled + "# My Title\n", Options{DropTitleHeading: true}, []string{"<section id=\"My-Title\">\n</section>"}},
		"heading on 2 lines": {titled + "# My\n  Title\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`}},
		"smart punctuation": {
			"---\ntitle: Don't \"stop\" -- now...\n---\n\n# Don't \"stop\" -- now...\n\nText.\n", Options{DropTitleHeading: true},
			[]string{`<section id="Don-t-stop-now">`},
		},
		"escaped text": {"---\ntitle: A & B < C\n---\n# A & B < C\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id="A-B-C">`}},
		"toml":         {"+++\ntitle = 'My Title' # name\n[params]\ntitle = 'x'\n+++\n# My Title\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`}},
		"json":         {"{\"title\": \"My \\u0054itle\"}\n# My Title\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`}},
		"typed yaml":   {"---yaml\nTitle: \"My Title\" # name\n---\n# My Title\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`}},
		"bom and crlf": {"\uFEFF---\r\ntitle: My Title\r\n---\r\n\r\n# My Title\r\n\r\nText.\r\n", Options{DropTitleHeading: true}, []string{`<section id="My-Title">`}},
		"number":       {"---\ntitle: 2026\n---\n# 2026\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id=`}},
		"toml number":  {"+++\ntitle = 2026\n+++\n# 2026\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id=`}},
		"json number":  {"{\"title\": 2026}\n# 2026\n\nText.\n", Options{DropTitleHeading: true}, []string{`<section id=`}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := ConvertWithOptions(tc.source, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(res.Output, "<h1") {
				t.Errorf("the title heading is still there:\n%s", res.Output)
			}
			if !strings.Contains(res.BodyHTML, "<h1") {
				t.Errorf("BodyHTML is the whole rendered body, but lacks the heading:\n%s", res.BodyHTML)
			}
			for _, want := range tc.want {
				if !strings.Contains(res.Output, want) {
					t.Errorf("output lacks %q:\n%s", want, res.Output)
				}
			}
		})
	}
}

func TestTitleHeading_StaysWhenItSaysMoreThanTheTitle(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		opts   Options
	}{
		"not asked for":             {titled + "# My Title\n", Options{}},
		"footnote":                  {titled + "# My Title[^a]\n\n[My Title][]\n\n[^a]: Note.\n", Options{DropTitleHeading: true}},
		"link":                      {titled + "# [My Title](https://example.org)\n", Options{DropTitleHeading: true}},
		"link, extensions":          {titled + "# [My Title](https://example.org)\n", Options{DropTitleHeading: true, Extensions: true}},
		"image":                     {titled + "# My Title ![logo](a.png)\n", Options{DropTitleHeading: true}},
		"abbreviation":              {titled + "# My [Title]{abbr=\"T\"}\n", Options{DropTitleHeading: true}},
		"deleted text":              {titled + "# My {-Title-}\n", Options{DropTitleHeading: true}},
		"other text":                {titled + "# My Title Too\n", Options{DropTitleHeading: true}},
		"other case":                {titled + "# My title\n", Options{DropTitleHeading: true}},
		"text before it":            {titled + "Intro.\n\n# My Title\n", Options{DropTitleHeading: true}},
		"text between two contents": {titled + "Intro.\n\n::: toc\n:::\n\n# My Title\n\n## Part\n", Options{DropTitleHeading: true, Extensions: true}},
		"other attribute":           {titled + "# My [Title]{data-example=\"user id=42\"}\n", Options{DropTitleHeading: true}},
		"id text in an attribute":   {titled + "# My `<span data-example='user id=\"42\"' id='target'>`{=html}Title`</span>`{=html}\n", Options{DropTitleHeading: true, RawHTML: true}},
		"raw id in single quotes":   {titled + "# My `<span id='part'>`{=html}Title`</span>`{=html}\n", Options{DropTitleHeading: true, RawHTML: true}},
		"block quote":               {titled + "> # My Title\n", Options{DropTitleHeading: true}},
		"second heading":            {titled + "# Other\n\n# My Title\n", Options{DropTitleHeading: true}},
		"no front matter":           {"# My Title\n", Options{DropTitleHeading: true}},
		"no title":                  {"---\ndraft: true\n---\n# My Title\n", Options{DropTitleHeading: true}},
		"empty title":               {"---\ntitle: \"\"\n---\n# My Title\n", Options{DropTitleHeading: true}},
		"title in a table":          {"+++\n[params]\ntitle = 'My Title'\n+++\n# My Title\n", Options{DropTitleHeading: true}},
		"two titles":                {"---\ntitle: My Title\nTitle: Other\n---\n# My Title\n", Options{DropTitleHeading: true}},
		"title is a list":           {"---\ntitle: [My Title]\n---\n# My Title\n", Options{DropTitleHeading: true}},
		"broken front matter":       {"---\ntitle: My Title\n\tx: [\n---\n# My Title\n", Options{DropTitleHeading: true}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := ConvertWithOptions(tc.source, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(res.BodyHTML, "<h1") || !strings.HasSuffix(res.Output, res.BodyHTML+"\n") {
				t.Errorf("the body changed:\n%s\nwant:\n%s", res.Output, res.BodyHTML)
			}
		})
	}
}
