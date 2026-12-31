// Package convert splits a Carve source file into its front matter and body,
// renders the Carve body to HTML via carve-go, and reassembles a Hugo-readable
// HTML content page (front matter kept, body replaced with HTML).
//
// Hugo has no public API to register a new markup language for a custom file
// extension, so hugo-carve is a preprocessor: it produces `.html` content
// files that Hugo serves as passthrough page content while still reading the
// front matter for title and other params.
package convert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	carve "github.com/markup-carve/carve-go"
)

// Result is the outcome of converting one Carve document.
type Result struct {
	// FrontMatter is the front matter block (including its delimiters) in the
	// form Hugo reads, or the empty string when the source had none. A typed
	// Carve opener is rewritten to that form; every other block is verbatim.
	FrontMatter string
	// BodyHTML is the rendered HTML of the Carve body.
	BodyHTML string
	// Output is the full file content to write: front matter (if any),
	// a blank line, then the rendered HTML with shortcodes in code escaped and
	// without a first heading that repeats the title.
	Output string
	// Warnings are the include degradations the engine reported. Empty
	// whenever expansion was off.
	Warnings []carve.IncludeWarning
	// Dependencies are the include targets touched (spec I11), for a build
	// that wants to know when to run again.
	Dependencies []carve.IncludeDependency
	// SuppressedWarnings counts the warnings the engine raised past its own
	// cap. Non-zero means Dependencies is a sample of its refused half, so a
	// host watching it has to rebuild unconditionally instead.
	SuppressedWarnings int
}

// Convert renders a Carve source document to a Hugo HTML content page.
//
// It detects and preserves a leading TOML (+++), Carve (---, ---yaml, ---toml,
// ---json), or JSON front matter block, renders only the body through carve-go, and returns the
// reassembled output. It is pure: feeding the produced HTML body back in is a
// no-op for the front matter and never re-renders HTML as Carve, which keeps
// the CLI idempotent when run against already-converted trees.
func Convert(source string) (Result, error) {
	return ConvertWithOptions(source, Options{})
}

// Options configures a conversion. The zero value renders core Carve (no
// bundled extensions), matching Convert.
type Options struct {
	// Extensions enables the engine's standard extensions (diagram presets,
	// details, spoiler, code callouts, math and the rest), each with its
	// standard renderer.
	Extensions bool

	// Static renders in the 0.2 "static" mode: self-contained HTML with
	// interactive constructs flattened. Unlike 0.1 it does not imply
	// Extensions, because static output is a core render mode in 0.2.
	Static bool

	// RawHTML lets `=html` blocks and `{=html}` spans through verbatim. The
	// Carve 0.2 default escapes them and applies the engine's URL policy, so
	// leave it off for any tree whose pages can come from outside the site's
	// own authors. It does NOT constrain Symbols: see the note there.
	RawHTML bool

	// Safe is the secure default of Carve 0.2 and is kept so existing
	// configuration still reads. Setting it together with RawHTML is refused.
	Safe bool

	// Profile restricts what a document may contain and how large it may be.
	// It maps to the engine's --profile flag and takes one of the engine's own
	// names: "full" (the default behavior), "article", "comment" or "minimal".
	// The empty string leaves the option off entirely, which is what this
	// package has always done.
	//
	// The name is forwarded verbatim and is NOT re-validated here: an unknown
	// or wrongly-cased name comes back as the engine's own message
	// (`carve: unknown profile: nope (expected full|article|comment|minimal)`),
	// and a second list here could only disagree with it.
	//
	// CAPS. "comment" and "minimal" also cap the input, and the cap applies to
	// the BODY handed to the engine - front matter is split off first and does
	// not count toward it. The engine refuses an over-cap body with an error,
	// so it never becomes a blank page.
	Profile string

	// LintRules switches lint catalog rules "on" or "off" by name, on top of
	// the engine's defaults. The style rules (heading-marker-mixed and the
	// others) are off by default since Carve 0.2.3 and only run when switched
	// on here. Names and values are validated by the engine, not here.
	LintRules map[string]string

	// CaptionHints was the 0.1 opt-in for the caption-looking-paragraph rule.
	// That rule is on by default in Carve 0.2, so the field has no effect.
	CaptionHints bool

	// Symbols maps a shortcode name to the text `:NAME:` renders as. Carve
	// parses `:name:` in its core - no extension needed - but what a name
	// renders as is a render option, so with no map a shortcode renders as
	// its own source text. A name the map does not carry is left alone, and
	// the engine's word-boundary rule is untouched by a populated map:
	// `a:NAME:b` and `3:NAME:4` stay literal however the map is filled.
	//
	// The map is forwarded to the engine verbatim and not re-validated here:
	// the engine refuses an entry it cannot accept with its own message, which
	// surfaces through Convert rather than silently dropping the entry.
	//
	// SECURITY: values are substituted RAW, exactly as written, and are NOT
	// escaped - that is what lets a symbol expand to markup such as an <img>
	// tag, and it is deliberate across every Carve engine. The map is trusted
	// processor configuration, on the same footing as the code calling this
	// package. Populate it from the site's own configuration and never from
	// page content, front matter, or anything else a document author
	// supplies.
	Symbols map[string]string

	// DropTitleHeading leaves out a first heading that repeats the front matter
	// title, for a layout that prints the title itself.
	DropTitleHeading bool

	// Includes expands `{{ path }}` directives from disk (spec PART 9 section
	// 19). Off by default, which leaves a directive literal - the behavior
	// every entry point in this package has always had.
	//
	// It needs IncludeRoot and SourcePath; without either, ConvertWithOptions
	// refuses rather than expanding against a root nobody chose.
	Includes bool

	// IncludeRoot is the containment root, an ABSOLUTE host directory. No
	// include resolves outside it.
	//
	// It reaches carve-go as written. A relative root is refused there rather
	// than absolutized, because section 19 forbids containment defaulting to
	// the process working directory and every canonicalizer resolves a
	// relative path against exactly that. Absolutizing it here would mean the
	// refusal never fires.
	IncludeRoot string

	// SourcePath is the document's own path: absolute, inside IncludeRoot, and
	// pointing at the file the source was read from. Relative directives
	// resolve against its directory.
	//
	// The file on disk holds Carve WITH its front matter, while the body
	// handed to the engine has had that split off. The engine reads the body
	// it is given for this one path and the real tree for everything else, so
	// relative includes still resolve from where the page actually lives.
	//
	SourcePath string
}

// engineOptions maps this package's options to the 0.2 option set.
func engineOptions(opts Options) (carve.Options, error) {
	if opts.Safe && opts.RawHTML {
		return carve.Options{}, errors.New("Safe and RawHTML contradict each other: Safe is the default, set RawHTML only for trusted pages")
	}
	out := carve.Options{RawHTML: opts.RawHTML, Profile: opts.Profile, Symbols: opts.Symbols}
	if opts.Extensions {
		out.Extensions = bundleExtensions()
		out.Renderers = bundleRenderers()
	}
	if opts.Static {
		out.Mode = "static"
	}
	return out, nil
}

// ConvertWithOptions is Convert with explicit engine options.
func ConvertWithOptions(source string, opts Options) (Result, error) {
	carveOpts, err := engineOptions(opts)
	if err != nil {
		return Result{}, err
	}
	return convertWithEngineOptions(source, opts, carveOpts)
}

// convertWithEngineOptions is the product path after the option mapping. The
// 0.2 conformance test enters here to pass engine options Options has no field
// for (roundtrip, urlPolicy, headingIds).
func convertWithEngineOptions(source string, opts Options, carveOpts carve.Options) (Result, error) {
	fm, body := splitFrontMatter(source)
	fm, err := hugoFrontMatter(fm)
	if err != nil {
		return Result{}, err
	}
	engineBody := bodyForEngine(fm, body)

	var (
		html        string
		diagnostics []carve.Diagnostic
		included    carve.IncludeResult
	)
	if opts.Includes {
		// carve-go refuses an empty or relative IncludeRoot or SourcePath.
		included, err = carve.RenderWithIncludes(engineBody, carve.OutputHTML, carveOpts, carve.Include{
			Root:       opts.IncludeRoot,
			SourcePath: opts.SourcePath,
		})
		html, diagnostics = included.Output, included.Diagnostics
	} else {
		var rendered carve.RenderResult
		rendered, err = carve.RenderWithDiagnostics(context.Background(), engineBody, carveOpts)
		html, diagnostics = rendered.HTML, rendered.Diagnostics
	}
	if err != nil {
		// The engine reports the cap it enforced but not always which
		// profile set it, so name the profile the caller chose.
		if opts.Profile != "" {
			return Result{}, fmt.Errorf("render %d-byte carve body under profile %q: %w", len(body), opts.Profile, err)
		}

		return Result{}, fmt.Errorf("render carve body: %w", err)
	}
	if err := unclosedFrontMatter(diagnostics, source, len(source)-len(engineBody)); err != nil {
		return Result{}, err
	}
	html = strings.TrimRight(html, "\n")

	var b strings.Builder
	if fm != "" {
		b.WriteString(fm)
		// Ensure exactly one blank line between front matter and body so
		// Hugo's parser cleanly separates them.
		if !strings.HasSuffix(fm, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	page := escapeShortcodes(html, body, opts)
	if opts.DropTitleHeading {
		page = dropTitleHeading(page, fm)
	}
	b.WriteString(page)
	b.WriteString("\n")

	return Result{
		FrontMatter:        fm,
		BodyHTML:           html,
		Output:             b.String(),
		Warnings:           included.Warnings,
		Dependencies:       included.Dependencies,
		SuppressedWarnings: included.SuppressedWarnings,
	}, nil
}

// ErrUnclosedFrontMatter reports a front matter block without a closing line.
// The engine reads such a block to the end of the file and renders none of it.
var ErrUnclosedFrontMatter = errors.New("front matter has no closing `---` line, so everything after it would be lost")

// unclosedFrontMatter turns the engine's diagnostic into an error. shift is
// what an engine offset lacks to be an offset in source.
func unclosedFrontMatter(diagnostics []carve.Diagnostic, source string, shift int) error {
	for _, d := range diagnostics {
		if d.Code != "unclosed-frontmatter" {
			continue
		}
		if d.File != "" {
			return fmt.Errorf("%s: %w", d.File, ErrUnclosedFrontMatter)
		}
		// The engine counts an invalid byte as the three bytes of U+FFFD.
		if d.Range != nil && shift+d.Range.StartOffset <= len(source) && utf8.ValidString(source) {
			return fmt.Errorf("line %d: %w", openerLine(source, shift+d.Range.StartOffset), ErrUnclosedFrontMatter)
		}

		return ErrUnclosedFrontMatter
	}

	return nil
}

// openerLine is the line of the first front matter opener at or after start.
// Since Carve 0.2.4 the engine starts the block at the attributes before it.
func openerLine(source string, start int) int {
	first := strings.Count(source[:start], "\n") + 1
	line := first
	for text := range strings.Lines(source[start:]) {
		if isCarveOpener(text) {
			return line
		}
		line++
	}

	return first
}

// bodyForEngine keeps a leading `---` or `---yaml` line of the body as text. It
// follows the front matter without a blank line, so it opens no block (C2-B-232),
// but the split moved it to line one. The em dash is what the dashes render as,
// and its three bytes keep offsets and the size a profile caps.
func bodyForEngine(frontMatter, body string) string {
	first, _, _ := strings.Cut(body, "\n")
	if frontMatter != "" && (isCarveCloser(first) || isCarveOpener(first)) {
		return "\u2014" + body[len("---"):]
	}

	return body
}

var codeElement = regexp.MustCompile(`(?s)<pre[ >].*?</pre>|<code[ >].*?</code>`)

var (
	jsonScript = regexp.MustCompile(`(?s)(<script type="application/json">)(.*?)(</script>)`)
	jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	chartLabel = regexp.MustCompile(` aria-label="[^"]*"><script type="application/json">`)
)

// textRun is text outside a tag; an attribute, such as a link title, is not code.
var textRun = regexp.MustCompile(`(?:^|>)[^<>]+`)

// escapeShortcodes keeps Hugo from running a `{{%` that a page shows as code.
// The engine already writes `{{<` as `{{&lt;`, except in the JSON script of a chart.
//
// Raw HTML and symbol values may call a shortcode on purpose, and the output
// does not tell their code from rendered code, so with either nothing changes.
func escapeShortcodes(html, body string, opts Options) string {
	// These profiles show some code as a paragraph and let no raw HTML or symbol through.
	if opts.Profile == "minimal" || opts.Profile == "comment" {
		return textRun.ReplaceAllStringFunc(html, escapeCode)
	}
	// The other profiles do not let raw HTML through.
	raw := opts.RawHTML && (opts.Profile == "" || opts.Profile == "full")
	if raw || !strings.Contains(html, "{{") {
		return html
	}
	percent := symbolCalls("{{%", html, body, opts)
	if !percent && !symbolCalls("{{<", html, body, opts) {
		html = escapeJSONStrings(html, func(text string) string {
			return escapePercent(strings.ReplaceAll(text, "{{<", `\u007b{<`), `\u007b{%`)
		})
	}
	if percent || !strings.Contains(html, "{{%") {
		return html
	}
	html = chartLabel.ReplaceAllStringFunc(html, escapeCode)

	// The data of a chart can hold a `<pre>` that is no element.
	var b strings.Builder
	from := 0
	for _, script := range jsonScript.FindAllStringIndex(html, -1) {
		b.WriteString(codeElement.ReplaceAllStringFunc(html[from:script[0]], escapeCode))
		b.WriteString(html[script[0]:script[1]])
		from = script[1]
	}
	b.WriteString(codeElement.ReplaceAllStringFunc(html[from:], escapeCode))

	return b.String()
}

// escapeJSONStrings applies escape to each string in the JSON scripts. A script
// that is no valid JSON yet needs its shortcodes to run, so it stays as it is.
func escapeJSONStrings(html string, escape func(string) string) string {
	return jsonScript.ReplaceAllStringFunc(html, func(script string) string {
		parts := jsonScript.FindStringSubmatch(script)
		if !json.Valid([]byte(parts[2])) {
			return script
		}

		return parts[1] + jsonString.ReplaceAllStringFunc(parts[2], escape) + parts[3]
	})
}

// symbolCalls reports whether the page uses a symbol whose value holds opener.
func symbolCalls(opener, html, body string, opts Options) bool {
	for name, value := range opts.Symbols {
		if !strings.Contains(value, opener) || !strings.Contains(html, value) {
			continue
		}
		// An included file can use the symbol too, and its source is not at hand here.
		if opts.Includes || strings.Contains(body, ":"+name+":") {
			return true
		}
	}

	return false
}

func escapeCode(code string) string {
	return escapePercent(code, "&#123;{%")
}

// escapePercent writes `{{%` as escaped. It leaves Hugo's own escape,
// `{{%/* x */%}}`, for Hugo to undo.
func escapePercent(code, escaped string) string {
	var b strings.Builder
	closed := true
	for {
		start := strings.Index(code, "{{%")
		if start < 0 {
			b.WriteString(code)
			return b.String()
		}
		b.WriteString(code[:start])
		code = code[start:]
		if rest, ok := strings.CutPrefix(code, "{{%/*"); closed && ok {
			if inner, after, found := strings.Cut(rest, "*/%}}"); found {
				b.WriteString("{{%/*" + inner + "*/%}}")
				code = after
				continue
			}
			closed = false
		}
		b.WriteString(escaped)
		code = code[len("{{%"):]
	}
}

// splitFrontMatter separates a leading front matter block from the body.
// It returns the front matter block verbatim (with delimiters) and the
// remaining body. When no front matter is present, the front matter is empty
// and the whole input is the body.
func splitFrontMatter(source string) (frontMatter, body string) {
	// Hugo accepts a leading UTF-8 BOM; tolerate it without consuming it into
	// the front matter block.
	const bom = "\uFEFF"
	trimmed := strings.TrimPrefix(source, bom)
	lead := len(source) - len(trimmed)
	prefix := source[:lead]

	// Fenced front matter: Hugo's TOML (+++) or Carve's (---, optionally typed).
	if block, rest, ok := splitFenced(trimmed, isHugoTOMLDelim, isHugoTOMLDelim); ok {
		return prefix + block, rest
	}
	if block, rest, ok := splitFenced(trimmed, isCarveOpener, isCarveCloser); ok {
		return prefix + block, rest
	}

	// JSON front matter: a leading brace-balanced object.
	if block, rest, ok := splitJSON(trimmed); ok {
		return prefix + block, rest
	}

	if block, rest, ok := splitAttributed(trimmed); ok {
		return prefix + block, rest
	}

	return "", source
}

// splitAttributed handles a typed block that follows attribute lines, which is
// document front matter too. Hugo has no form for the attributes, so they are
// dropped. hugoFrontMatter rejects a block that Hugo cannot read.
func splitAttributed(s string) (block, rest string, ok bool) {
	if !strings.HasPrefix(strings.TrimLeft(s, " \t"), "{") {
		return "", "", false
	}
	start := 0
	for line := range strings.Lines(s) {
		if strings.TrimSpace(line) == "" {
			return "", "", false
		}
		if isCarveOpener(line) {
			break
		}
		start += len(line)
	}
	// A bare opener counts only on line one.
	opener, _, _ := strings.Cut(s[start:], "\n")
	if opener == "" || isCarveCloser(opener) || !opensFrontMatter(s[:start]) {
		return "", "", false
	}

	return splitFenced(s[start:], isCarveOpener, isCarveCloser)
}

// opensFrontMatter asks the engine whether lead holds only attributes and line
// comments, so that a typed block right after it is the front matter of the
// document. The engine then starts the block at the attributes, on line one.
func opensFrontMatter(lead string) bool {
	parsed, err := carve.Parse(context.Background(), lead+"---yaml\n---\n", carve.Options{})
	if err != nil {
		return false
	}
	var tree struct {
		Children []struct {
			Type string `json:"type"`
			Pos  struct {
				StartLine int `json:"startLine"`
			} `json:"pos"`
		} `json:"children"`
	}
	if json.Unmarshal(parsed.Tree, &tree) != nil || len(tree.Children) == 0 {
		return false
	}
	last := tree.Children[len(tree.Children)-1]

	return last.Type == "frontmatter" && last.Pos.StartLine == 1
}

// UnexpandedIncludes returns the include directives of a page that is
// converted without expansion. None of them was read.
func UnexpandedIncludes(source, file string) ([]carve.IncludeDependency, error) {
	fm, body := splitFrontMatter(source)
	parsed, err := carve.Parse(context.Background(), bodyForEngine(fm, body), carve.Options{})
	if err != nil {
		return nil, err
	}

	return carve.IncludeDependencies(context.Background(), parsed.Tree, file)
}

// splitFenced handles delimited front matter. The opening delimiter must be
// the very first line. Everything up to and including the closing delimiter
// line is the front matter block.
func splitFenced(s string, isOpen, isClose func(string) bool) (block, rest string, ok bool) {
	lines := strings.SplitAfter(s, "\n")
	if !isOpen(lines[0]) {
		return "", "", false
	}
	for i := 1; i < len(lines); i++ {
		if isClose(lines[i]) {
			block = strings.Join(lines[:i+1], "")
			rest = strings.Join(lines[i+1:], "")
			return block, rest, true
		}
	}
	return "", "", false
}

func isHugoTOMLDelim(line string) bool {
	return strings.TrimRight(line, "\r\n") == "+++"
}

func isCarveOpener(line string) bool {
	_, ok := carveOpenerFormat(line)
	return ok
}

// isCarveCloser accepts trailing spaces and tabs, which Carve drops (PART 2).
func isCarveCloser(line string) bool {
	return strings.TrimRight(line, " \t\r\n") == "---"
}

// carveOpenerFormat reads Carve's frontmatter_open: `---`, at most one space,
// an optional letters-and-digits format token. A bare opener is yaml. Trailing
// spaces and tabs are dropped first, so `---<TAB>yaml` and `---  yaml` stay
// non-openers, as the grammar says.
func carveOpenerFormat(line string) (format string, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimRight(line, " \t\r\n"), "---")
	if !found {
		return "", false
	}
	rest = strings.TrimPrefix(rest, " ")
	if rest == "" {
		return "yaml", true
	}
	for _, c := range rest {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9') {
			return "", false
		}
	}
	return strings.ToLower(rest), true
}

// hugoFrontMatter rewrites a Carve frontmatter block into the delimiters Hugo
// reads for its format. Hugo only knows a bare `---` opener, so a typed one
// left as is would reach the page as text.
func hugoFrontMatter(block string) (string, error) {
	const bom = "\uFEFF"
	body := strings.TrimPrefix(block, bom)
	prefix := block[:len(block)-len(body)]
	lines := strings.SplitAfter(body, "\n")
	format, ok := carveOpenerFormat(lines[0])
	// Hugo reads a bare opener itself, trailing whitespace included.
	if !ok || strings.TrimRight(lines[0], " \t\r\n") == "---" {
		return block, nil
	}
	closer := len(lines) - 1
	for lines[closer] == "" {
		closer--
	}
	content := strings.Join(lines[1:closer], "")
	eol := lineEnding(lines[0])

	switch format {
	case "yaml":
		return prefix + "---" + eol + content + "---" + lineEnding(lines[closer]), nil
	case "toml":
		return prefix + "+++" + eol + content + "+++" + lineEnding(lines[closer]), nil
	case "json":
		object := strings.TrimSpace(content)
		var probe map[string]json.RawMessage
		if json.Unmarshal([]byte(object), &probe) != nil || probe == nil {
			return "", fmt.Errorf("---json front matter is not a JSON object, which is the only JSON front matter Hugo reads")
		}

		return prefix + object, nil
	}

	return "", fmt.Errorf("front matter format %q has no Hugo equivalent: use yaml, toml or json", format)
}

func lineEnding(line string) string {
	switch {
	case strings.HasSuffix(line, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(line, "\n"):
		return "\n"
	}

	return ""
}

// splitJSON handles brace-delimited JSON front matter at the start of the
// document. The very first byte must be '{' (Hugo only recognizes JSON front
// matter when it leads the file; leading whitespace before a brace block means
// it is body content, not front matter). The block ends at the matching
// closing brace (string-literal aware so braces in values do not confuse the
// scan).
func splitJSON(s string) (block, rest string, ok bool) {
	if len(s) == 0 || s[0] != '{' {
		return "", "", false
	}
	depth := 0
	inStr := false
	esc := false
	for j := 0; j < len(s); j++ {
		c := s[j]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				candidate := s[:j+1]
				// Brace-balanced is not the same as JSON. `{{ path }}` balances
				// and is an include directive, so a page opening with one and
				// carrying no front matter lost its whole body to this scan.
				// Hugo reads JSON front matter as an object, so anything that
				// is not one is body content.
				var object map[string]json.RawMessage
				if json.Unmarshal([]byte(candidate), &object) != nil {
					return "", "", false
				}

				return candidate, s[j+1:], true
			}
		}
	}
	return "", "", false
}
