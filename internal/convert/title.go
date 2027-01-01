package convert

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

var (
	// The id of the heading is on its section.
	openingHeading = regexp.MustCompile(`(?s)\A<section id="[^"]*">\n(  <h1(?: [^>]*)?>(.*?)</h1>\n?)`)
	// What the extensions add to a heading.
	headingExtra = regexp.MustCompile(`\A<span class="section-number">[^<]*</span> | <a href="[^"]*" class="permalink"[^>]*>[^<]*</a>\z`)
	// Tags that carry nothing a plain title would lose. A link, an image or a
	// footnote reference does, so it keeps the heading.
	plainTag   = regexp.MustCompile(`</?(?:strong|em|code|span|mark|sub|sup|kbd)(?: [^>]*)?>`)
	idOfTag    = regexp.MustCompile(` id="[^"]*"`)
	anyID      = regexp.MustCompile(`(?i)\sid\s*=`)
	plainGlyph = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "–", "--", "—", "---", "…", "...")
)

// dropTitleHeading removes the heading that opens the page when it repeats the
// front matter title, because the layout prints that. An id inside the heading
// stays as an empty anchor.
func dropTitleHeading(page, frontMatter string) string {
	// Only a table of contents may stand before the heading.
	start := 0
	for strings.HasPrefix(page[start:], `<nav class="toc"`) {
		end := strings.Index(page[start:], "</nav>\n")
		if end < 0 {
			return page
		}
		start += end + len("</nav>\n")
	}
	before, page := page[:start], page[start:]
	m := openingHeading.FindStringSubmatchIndex(page)
	if m == nil {
		return before + page
	}
	content := headingExtra.ReplaceAllString(page[m[4]:m[5]], "")
	text := plainTag.ReplaceAllString(content, "")
	if strings.Contains(text, "<") {
		return before + page
	}
	title := titleKey(pageTitle(frontMatter))
	if title == "" || titleKey(html.UnescapeString(text)) != title {
		return before + page
	}
	anchors := ""
	for _, tag := range plainTag.FindAllString(content, -1) {
		if id := idOfTag.FindString(tag); id != "" {
			anchors += "<a" + id + "></a>"
		} else if anyID.MatchString(tag) {
			// Raw HTML may quote an id in another way.
			return before + page
		}
	}
	if anchors != "" {
		anchors = "  " + anchors + "\n"
	}

	return before + page[:m[2]] + anchors + page[m[3]:]
}

// titleKey is the form in which a title and a heading are compared: without
// Carve's smart punctuation and with single spaces.
func titleKey(text string) string {
	return strings.Join(strings.Fields(plainGlyph.Replace(text)), " ")
}

// pageTitle reads the title from a front matter block in Hugo's form. Front
// matter that does not parse has none here: Hugo reports the error.
func pageTitle(block string) string {
	block = strings.TrimSpace(strings.TrimPrefix(block, "\uFEFF"))
	var (
		params map[string]any
		err    error
	)
	switch {
	case strings.HasPrefix(block, "+++"):
		err = toml.Unmarshal([]byte(strings.Trim(block, "+")), &params)
	case strings.HasPrefix(block, "---"):
		err = yaml.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(block, "---"), "---")), &params)
	case strings.HasPrefix(block, "{"):
		err = json.Unmarshal([]byte(block), &params)
	}
	if err != nil {
		return ""
	}
	var found []any
	for key, value := range params {
		// Hugo reads keys without regard to case.
		if strings.EqualFold(key, "title") {
			found = append(found, value)
		}
	}
	// With `title` and `Title` it is open which one Hugo prints.
	if len(found) != 1 {
		return ""
	}
	switch title := found[0].(type) {
	case string:
		return title
	case int, int64, uint64:
		return fmt.Sprint(title)
	case float64:
		return strconv.FormatFloat(title, 'f', -1, 64)
	}

	return ""
}
