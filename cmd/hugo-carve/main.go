// Command hugo-carve is a preprocessor that converts Carve content files
// (*.crv) into Hugo-consumable HTML content pages.
//
// Hugo exposes no public plugin API for registering a third-party markup
// language, so hugo-carve runs BEFORE `hugo`: it renders each Carve file's
// body to HTML (via carve-go) while preserving the file's front matter, and
// writes a `.html` page that Hugo serves as passthrough content. The typical
// workflow is:
//
//	hugo-carve --content content   # produces content/*.html from *.crv
//	hugo                           # builds the site as usual
//
// The tool is idempotent: re-running it reconverts from the Carve sources and
// rewrites the HTML outputs, and it removes the page of a source that is gone.
// It lists its pages in .hugo-carve.json; other HTML files are never removed.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	carve "github.com/markup-carve/carve-go"
	"github.com/markup-carve/hugo-carve/internal/convert"
)

// repeatable collects a flag that may be given more than once, in the order
// the flags were written. The order is load-bearing for the symbol sources:
// they merge left to right.
type repeatable []string

func (r *repeatable) String() string { return strings.Join(*r, ",") }

func (r *repeatable) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "hugo-carve:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr *os.File) error {
	fs := flag.NewFlagSet("hugo-carve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	contentDir := fs.String("content", "content", "content directory to scan for Carve files")
	outDir := fs.String("out", "", "output directory (default: in place, next to the source)")
	clean := fs.Bool("clean", false, "remove the pages earlier runs wrote instead of building them; a page that changed since stays")
	quiet := fs.Bool("quiet", false, "suppress per-file log output")
	extensions := fs.Bool("extensions", false, "enable the bundled extensions (diagram presets, details, spoiler, code-callouts, math, heading permalinks and numbers, the table of contents, autolink and the other 0.2 standard extensions)")
	static := fs.Bool("static", false, "self-contained static HTML: render in the engine's static mode, which flattens interactive constructs")
	safe := fs.Bool("safe", false, "escape raw HTML (=html blocks and {=html} spans); this is the default since Carve 0.2 and contradicts -raw-html")
	rawHTML := fs.Bool("raw-html", false, "emit raw HTML (=html blocks and {=html} spans) verbatim; only for pages the site authored itself")
	profile := fs.String("profile", "", "engine profile restricting what a document may contain and how large it may be: `full|article|comment|minimal` (default: off, the engine's full behavior). comment and minimal also cap the body; an over-cap page is an error, never a blank page")
	keepTitle := fs.Bool("keep-title-heading", false, "keep a first heading that repeats the front matter title; for a layout that does not print the title")
	includes := fs.Bool("includes", false, "expand `{{ path }}` includes from disk, contained to -include-root")
	includeRoot := fs.String("include-root", "", "containment root for includes (default: the content `directory`). A relative value resolves against the working directory")
	depsFile := fs.String("deps", "", "write the include dependencies of every page to this JSON `file`")
	lint := fs.Bool("lint", false, "report the engine's lint findings for every page on stderr, one line each; pages are still converted")
	lintStrict := fs.Bool("lint-strict", false, "like -lint, and exit 1 when any page has a finding (implies -lint)")
	captionHints := fs.Bool("caption-hints", false, "implies -lint; the caption-looking-paragraph rule it enabled in 0.1 is on by default since Carve 0.2")
	var lintRulePairs repeatable
	fs.Var(&lintRulePairs, "lint-rule", "switch one lint rule as `NAME=on|off` (repeatable; implies -lint). The style rules, such as heading-marker-mixed, are off unless switched on")
	var symbolFiles repeatable
	fs.Var(&symbolFiles, "symbols", "path to a JSON `file` mapping a symbol name to what :name: renders as (repeatable; merged left to right)")
	var symbolPairs repeatable
	fs.Var(&symbolPairs, "symbol", "one symbol as `NAME=VALUE` (repeatable; applied after -symbols, so it overrides a file)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: hugo-carve [flags]\n\n")
		fmt.Fprintf(stderr, "Converts *.crv files into Hugo HTML content pages.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	// This command takes flags and nothing else, so an operand is always a
	// mistake - and a silent one, because Go's flag package STOPS parsing at
	// the first non-flag argument. `hugo-carve content --safe` would otherwise
	// read "content" as a stray operand, never apply --safe, and exit 0 having
	// passed raw HTML straight through. A security switch that a typo can
	// disable without a word is worse than no switch, so say so instead.
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q: hugo-carve takes flags only (did you mean --content %s?); any flag after it was ignored", fs.Arg(0), fs.Arg(0))
	}

	symbols, err := symbolMap(symbolFiles, symbolPairs)
	if err != nil {
		return err
	}

	lintRules, err := lintRuleMap(lintRulePairs)
	if err != nil {
		return err
	}
	// Check the rules once up front, so a typo fails the run even when the
	// tree holds no Carve file for the engine to see it on.
	if lintRules != nil && !*clean {
		if _, err := convert.Lint("", convert.Options{LintRules: lintRules}); err != nil {
			return fmt.Errorf("-lint-rule: %w", err)
		}
	}

	// A root typed on the command line means the current directory, as it does
	// for any shell tool. convert.Options stays strict: it refuses a relative
	// root, which is what keeps a configured one off the working directory.
	root := *includeRoot
	if *includes {
		if root == "" {
			root = *contentDir
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return fmt.Errorf("include root %q: %w", root, err)
		}
		root = abs
	}

	if *safe && *rawHTML {
		return fmt.Errorf("-safe and -raw-html contradict each other: -safe is the default, drop it")
	}

	c := &converter{
		contentDir:   *contentDir,
		outDir:       *outDir,
		clean:        *clean,
		quiet:        *quiet,
		extensions:   *extensions,
		static:       *static,
		safe:         *safe,
		rawHTML:      *rawHTML,
		profile:      *profile,
		symbols:      symbols,
		keepTitle:    *keepTitle,
		includes:     *includes,
		includeRoot:  root,
		depsFile:     *depsFile,
		lint:         *lint || *lintStrict || *captionHints || lintRules != nil,
		lintRules:    lintRules,
		captionHints: *captionHints,
		log:          stdout,
		warn:         stderr,
	}
	err = c.convertAll(*lintStrict)
	if c.outputs != nil && !c.clean {
		err = errors.Join(err, c.finishOutputs(err != nil))
	}
	return err
}

func (c *converter) convertAll(lintStrict bool) error {
	if err := c.walk(); err != nil {
		return err
	}
	if err := c.writeDeps(); err != nil {
		return err
	}
	if lintStrict && c.findings > 0 {
		return fmt.Errorf("%d lint finding(s) with -lint-strict", c.findings)
	}
	return nil
}

type converter struct {
	contentDir   string
	outDir       string
	clean        bool
	quiet        bool
	extensions   bool
	static       bool
	safe         bool
	rawHTML      bool
	profile      string
	symbols      map[string]string
	keepTitle    bool
	includes     bool
	includeRoot  string
	depsFile     string
	lint         bool
	lintRules    map[string]string
	captionHints bool
	findings     int
	log          *os.File
	warn         *os.File
	deps         []pageDeps
	outputs      *outputs
}

// pageDeps is one page's entry in the -deps manifest.
//
// Hugo runs in a separate process and exposes no plugin API, so there is no
// dependency tracker to call: this preprocessor writes what it read and leaves
// the watching to whatever drives it.
type pageDeps struct {
	Page string `json:"page"`
	// Targets are the host paths that were READ, which is the half of spec
	// I11 this manifest can state completely.
	Targets []string `json:"targets"`
	// Unresolved holds the directives that did not resolve, as written. No
	// host path was ever established for one, so it cannot be watched.
	Unresolved []string `json:"unresolved,omitempty"`
	// Incomplete says the engine's warning cap was reached, so Unresolved is a
	// sample. A consumer seeing it rebuilds unconditionally rather than
	// trusting this entry (markup-carve/carve-rs#1676).
	Incomplete bool `json:"incomplete,omitempty"`
}

// symbolMap merges the symbol sources into the single map handed to the
// engine: every -symbols file in the order given, then every -symbol pair, so
// a generated map can carry a handful of site-specific overrides.
//
// With no sources at all it returns nil rather than an empty map, so the
// default path hands the engine exactly what it handed it before this flag
// existed.
//
// Only the shape of the SOURCE is checked here - a file has to be a JSON
// object of strings, and a pair has to contain "=" so a name and a value can
// be told apart at all. What a name and a value may CONTAIN is the engine's
// contract, and carve-go refuses an entry it cannot pass through intact with
// its own message; re-stating those rules here would only give a site author
// two chances to read a different one.
func symbolMap(files, pairs []string) (map[string]string, error) {
	if len(files) == 0 && len(pairs) == 0 {
		return nil, nil
	}
	symbols := map[string]string{}
	for _, path := range files {
		loaded, err := loadSymbolFile(path)
		if err != nil {
			return nil, err
		}
		for name, value := range loaded {
			symbols[name] = value
		}
	}
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("-symbol %q: expected NAME=VALUE", pair)
		}
		symbols[name] = value
	}
	return symbols, nil
}

// lintRuleMap turns the -lint-rule pairs into the engine's rules map, later
// pairs overriding earlier ones. Rule names and values are the engine's
// contract and are checked there. Nil when no pair is given, so the engine
// keeps its defaults.
func lintRuleMap(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	rules := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("-lint-rule %q: expected NAME=on or NAME=off", pair)
		}
		rules[name] = value
	}
	return rules, nil
}

// loadSymbolFile reads one JSON object of name -> string.
func loadSymbolFile(path string) (map[string]string, error) {
	blob, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read symbols file: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(blob, &raw); err != nil {
		return nil, fmt.Errorf("symbols file %q: expected a JSON object mapping a name to a string: %w", path, err)
	}
	// A bare `null` unmarshals into a nil map WITHOUT an error, so it would
	// otherwise be accepted as an empty map and the site would build with no
	// symbols and no complaint. That is the worst outcome a misconfigured file
	// can have: everything succeeds and every shortcode silently stays literal.
	if raw == nil {
		return nil, fmt.Errorf("symbols file %q: expected a JSON object mapping a name to a string, got null", path)
	}
	symbols := make(map[string]string, len(raw))
	for name, encoded := range raw {
		var value *string
		if err := json.Unmarshal(encoded, &value); err != nil || value == nil {
			return nil, fmt.Errorf("symbols file %q: value for symbol %q must be a string", path, name)
		}
		symbols[name] = *value
	}
	return symbols, nil
}

// carveExts are the recognized Carve file extensions.
var carveExts = []string{".crv"}

func isCarve(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range carveExts {
		if ext == e {
			return true
		}
	}
	return false
}

func (c *converter) walk() error {
	info, err := os.Stat(c.contentDir)
	if err != nil {
		return fmt.Errorf("content directory %q: %w", c.contentDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("content path %q is not a directory", c.contentDir)
	}

	sources, err := c.sources()
	if err != nil {
		return err
	}

	c.outputs, err = openOutputs(c.contentDir, c.outDir, len(sources) > 0 && !c.clean)
	if err != nil {
		return err
	}
	if c.clean {
		return c.cleanOutputs(sources)
	}
	for _, src := range sources {
		if err := c.convertFile(src); err != nil {
			return err
		}
	}
	c.logf("hugo-carve: converted %d Carve file(s)\n", len(sources))
	return nil
}

// sources lists the Carve files below the content directory.
func (c *converter) sources() ([]string, error) {
	var sources []string
	// The separator makes the walk enter a content directory that is a link.
	err := filepath.WalkDir(c.contentDir+string(filepath.Separator), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && isCarve(d.Name()) {
			sources = append(sources, path)
		}
		return nil
	})

	return sources, err
}

func (c *converter) convertFile(src string) error {
	page, err := c.pageOf(src)
	if err != nil {
		return err
	}
	out := c.shownPath(page)

	srcBytes, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read %q: %w", src, err)
	}

	opts := convert.Options{
		Extensions:   c.extensions,
		Static:       c.static,
		Safe:         c.safe,
		RawHTML:      c.rawHTML,
		Profile:      c.profile,
		Symbols:      c.symbols,
		Includes:     c.includes,
		CaptionHints: c.captionHints,
		LintRules:    c.lintRules,

		KeepTitleHeading: c.keepTitle,
	}
	if c.includes {
		absolute, err := filepath.Abs(src)
		if err != nil {
			return fmt.Errorf("resolve %q: %w", src, err)
		}
		opts.IncludeRoot = c.includeRoot
		opts.SourcePath = absolute
	}

	if c.lint {
		if err := c.lintFile(src, string(srcBytes), opts); err != nil {
			return err
		}
	}

	res, err := convert.ConvertWithOptions(string(srcBytes), opts)
	if err != nil {
		return fmt.Errorf("convert %q: %w", src, err)
	}
	c.recordIncludes(src, res)
	if c.depsFile != "" && !c.includes {
		unread, err := convert.UnexpandedIncludes(string(srcBytes), filepath.ToSlash(src))
		if err != nil {
			return fmt.Errorf("dependencies of %q: %w", src, err)
		}
		c.recordDeps(src, unread, false)
	}

	if dir := filepath.Dir(out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %q: %w", dir, err)
		}
	}
	if c.outputs.overwritesForeign(page, res.Output) {
		fmt.Fprintf(c.warn, "hugo-carve: overwriting %s: its content is not what hugo-carve wrote there\n", out)
	}
	if err := os.WriteFile(out, []byte(res.Output), 0o644); err != nil {
		return fmt.Errorf("write %q: %w", out, err)
	}
	c.outputs.add(page, res.Output)
	c.logf("  - %s -> %s\n", src, out)
	return nil
}

// lintFile prints one line per finding, positioned in the file it arose in.
func (c *converter) lintFile(src, source string, opts convert.Options) error {
	findings, err := convert.Lint(source, opts)
	if err != nil {
		return fmt.Errorf("lint %q: %w", src, err)
	}
	for _, f := range findings {
		c.findings++
		// The render reports an include it could not expand; do not print it
		// twice, but it still counts for -lint-strict.
		if c.includes && strings.HasPrefix(f.Rule, "include-") {
			continue
		}
		if f.File == "" {
			fmt.Fprintf(c.warn, "hugo-carve: %s:%d:%d: %s: %s\n", src, f.Line, f.Column, f.Rule, f.Message)
			continue
		}
		fmt.Fprintf(c.warn, "hugo-carve: %s: %s:%d:%d: %s: %s\n", src, f.File, f.Line, f.Column, f.Rule, f.Message)
	}
	return nil
}

// recordIncludes reports what expansion degraded and remembers what it read.
//
// The warning is the engine's, unchanged: a refusal and a missing file both
// report include-unresolved so a rendered page cannot report the difference
// (spec I7).
func (c *converter) recordIncludes(src string, res convert.Result) {
	if !c.includes {
		return
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(c.warn, "hugo-carve: %s: %s: %s\n", src, w.Rule, w.Message)
	}
	if res.SuppressedWarnings > 0 {
		fmt.Fprintf(c.warn, "hugo-carve: %s: %d further include warnings suppressed; rebuild unconditionally\n",
			src, res.SuppressedWarnings)
	}
	c.recordDeps(src, res.Dependencies, res.SuppressedWarnings > 0)
}

func (c *converter) recordDeps(src string, deps []carve.IncludeDependency, incomplete bool) {
	entry := pageDeps{Page: src, Targets: []string{}, Incomplete: incomplete}
	for _, d := range deps {
		if d.Resolved {
			entry.Targets = append(entry.Targets, d.HostPath)
			continue
		}
		entry.Unresolved = append(entry.Unresolved, d.Path)
	}
	c.deps = append(c.deps, entry)
}

// writeDeps writes the manifest, when one was asked for.
func (c *converter) writeDeps() error {
	if c.depsFile == "" {
		return nil
	}
	pages := c.deps
	if pages == nil {
		pages = []pageDeps{}
	}
	encoded, err := json.MarshalIndent(pages, "", "  ")
	if err != nil {
		return fmt.Errorf("encode dependencies: %w", err)
	}
	if err := os.WriteFile(c.depsFile, append(encoded, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %q: %w", c.depsFile, err)
	}
	return nil
}
