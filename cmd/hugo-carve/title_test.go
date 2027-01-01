package main

import (
	"html"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDropTitleHeading(t *testing.T) {
	content := t.TempDir()
	writeFile(t, filepath.Join(content, "page.crv"), "---\ntitle: Page\n---\n# Page\n\nText.\n")
	for _, tc := range []struct {
		args []string
		want bool
	}{{nil, true}, {[]string{"--drop-title-heading"}, false}} {
		if err := run(append([]string{"--quiet", "--content", content}, tc.args...), os.Stdout, os.Stderr); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(filepath.Join(content, "page.html"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(page), "<h1>Page</h1>"); got != tc.want {
			t.Errorf("%v: heading in the page = %v, want %v:\n%s", tc.args, got, tc.want, page)
		}
	}
}

// TestTitleHeading_EveryLinkOfTheSiteLeads builds a site whose layout prints
// the title and follows each link to its page and id.
func TestTitleHeading_EveryLinkOfTheSiteLeads(t *testing.T) {
	hugo, err := exec.LookPath("hugo")
	if err != nil {
		if os.Getenv("HUGO_CARVE_E2E") != "" {
			t.Fatal("HUGO_CARVE_E2E is set but hugo is not on PATH")
		}
		t.Skip("hugo not on PATH")
	}
	site := t.TempDir()
	writeFile(t, filepath.Join(site, "hugo.toml"), "baseURL = 'https://example.org/'\nignoreFiles = ['(?i)\\.crv$']\ndisableKinds = ['taxonomy', 'term', 'rss', 'sitemap', '404']\n[security]\nallowContent = ['^text/html$', '^text/markdown$']\n")
	layout := "<!doctype html><title>{{ .Title }}</title>\n<h1>{{ .Title }}</h1>\n{{ .Content }}\n"
	writeFile(t, filepath.Join(site, "layouts", "single.html"), layout)
	writeFile(t, filepath.Join(site, "layouts", "list.html"), layout+"{{ range .Site.RegularPages }}<a href=\"{{ .RelPermalink }}\">{{ .Title }}</a>\n{{ end }}")
	for name, source := range map[string]string{
		"_index":    "+++\ntitle = 'Home'\n+++\n# Home\n\n[a](/generated/#Generated-Id) [b](/explicit/#top) [c](/footnote/#Footnote) [d](/inner/#in) [Home][]\n",
		"generated": "---\ntitle: Generated Id\n---\n# Generated Id\n\n[Generated Id][] </#Generated-Id> [own](#Generated-Id)\n\n## Part\n\n[Part][]\n",
		"explicit":  "---yaml\ntitle: Explicit\n---\n{#top}\n# Explicit\n\n[Explicit][] </#top>\n",
		"inner":     "{\"title\": \"Inner Markup\"}\n# *Inner* [Markup]{#in}\n\n[Inner Markup][] [in](#in)\n",
		"footnote":  "---\ntitle: Footnote\n---\n# Footnote[^n]\n\n[Footnote][]\n\n[^n]: Note.\n",
	} {
		writeFile(t, filepath.Join(site, "content", name+".crv"), source)
	}
	for _, args := range [][]string{{"--drop-title-heading"}, {"--drop-title-heading", "--extensions"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if err := run(append([]string{"--quiet", "--content", filepath.Join(site, "content")}, args...), os.Stdout, os.Stderr); err != nil {
				t.Fatal(err)
			}
			hugoRun(t, site, hugo)
			pages := builtPages(t, filepath.Join(site, "public"))
			if len(pages) != 5 {
				t.Fatalf("hugo built %d pages, want 5", len(pages))
			}
			for at, page := range pages {
				want := 1
				if at == "/footnote/" {
					want = 2
				}
				if got := strings.Count(page, "<h1"); got != want {
					t.Errorf("%s has %d h1, want %d:\n%s", at, got, want, page)
				}
			}
			checkLinks(t, pages)
		})
	}
}

func builtPages(t *testing.T, public string) map[string]string {
	t.Helper()
	pages := map[string]string{}
	err := filepath.WalkDir(public, func(file string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Base(file) != "index.html" {
			return err
		}
		page, err := os.ReadFile(file)
		rel, _ := filepath.Rel(public, filepath.Dir(file))
		at := path.Join("/", filepath.ToSlash(rel))
		pages[strings.TrimSuffix(at, "/")+"/"] = string(page)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return pages
}

func checkLinks(t *testing.T, pages map[string]string) {
	t.Helper()
	links := 0
	for at, page := range pages {
		for _, m := range regexp.MustCompile(`<a [^>]*?href="([^"]*)"`).FindAllStringSubmatch(page, -1) {
			link, err := url.Parse(html.UnescapeString(m[1]))
			if err != nil {
				t.Errorf("%s: %v", at, err)
				continue
			}
			links++
			target := (&url.URL{Path: at}).ResolveReference(link)
			to, ok := pages[target.Path]
			if !ok || target.Fragment != "" && !strings.Contains(to, ` id="`+html.EscapeString(target.Fragment)+`"`) {
				t.Errorf("%s: %s leads nowhere", at, m[1])
			}
		}
	}
	if links < 15 {
		t.Errorf("only %d links on the site", links)
	}
}
