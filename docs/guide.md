# hugo-carve guide

## Background

A preprocessor for authoring [Hugo](https://gohugo.io) pages in the
[Carve](https://github.com/markup-carve) markup language.

## Why it is a preprocessor

Hugo has no public API for registering a third-party markup language. Its
content renderers and external helpers are fixed, so a module cannot add
`.crv` as a native page type.

`hugo-carve` runs before Hugo. It converts each Carve page to an HTML content
page, preserves TOML, YAML, or JSON frontmatter, and leaves unrelated HTML
files alone:

```text
foo.crv -> hugo-carve -> foo.html -> hugo -> public/foo/index.html
```

The [design reference](reference.md#honest-limitation-this-is-a-preprocessor-not-a-hugo-plugin)
compares this approach with render hooks, external helpers, modules, and
content adapters.

## Installation notes

`hugo-carve` is installed under `$(go env GOPATH)/bin`. Hugo itself is also
required.

## Build a site

Convert the Carve pages, then run Hugo:

```bash
hugo-carve --content content
hugo
```

Use `--out` to keep generated HTML outside the authored content tree. Other
content and page resources must then be copied or mounted into that tree.
A run also removes the page of a source that is gone, and `--clean` removes all
generated pages. Both use the list in `.hugo-carve.json` and keep every other file.
For local preview, rerun the converter when
a Carve source or include changes.

A first heading that repeats the front matter `title` is dropped, because the layout
prints the title. Its id stays, so links to it still work. See
[The title heading](reference.md#the-title-heading), also for layouts that do not print
the title (`--keep-title-heading`).

## Includes and rendering policy

Includes are off unless `--includes` is set. Paths are confined to the content
directory by default; `--include-root` selects a different containment root.
`{{ file.crv @region:name }}` takes one marked region of a file, and
`@rows` and `@cols` take records and columns of a CSV or TSV table include.
`--deps` writes the dependency graph for watch tooling. The pinned Carve 0.2
engine expands includes under that containment root (C2-N-001).

Raw HTML is escaped by default since Carve 0.2. `--raw-html` emits it verbatim;
use it only for pages the site authored itself. Profiles add construct and size
limits:

```bash
hugo-carve --content content --profile article
```

An over-limit page stops the build and produces no output file.

`--extensions` enables the bundled extension set: every Carve 0.2 standard
extension carve-go lists (`carve.StandardExtensions`, less
`carve.inlineFootnotesToParentheses`), each with its standard renderer. As in
0.1 that includes the navigation extensions: heading permalinks, heading
numbers, heading level shift, the table of contents (`carve.toc` and the
`::: toc` placement `carve.tocPlacement`), external links, autolink and the
link policy. The 0.2 lint pass reads no extensions (C2-W-109), so `--lint --extensions` lints as
`--lint` does. `--static` renders in the engine's static mode, which
flattens interactive constructs so the generated HTML has no runtime
dependency.

Symbol files and repeated `--symbol NAME=VALUE` flags configure `:name:`
shortcodes. Symbol values are trusted output and must not come from untrusted
input.

## Lint

`--lint` prints the engine's lint findings for every page on stderr, one line
each, and still converts the pages. `--lint-strict` does the same and exits 1
when any page has a finding, which suits CI:

```bash
hugo-carve --content content --lint-strict
```

```
hugo-carve: content/post.crv:3:1: unattached-block-attribute: This block attribute reaches no block: ...
```

With `--includes`, the linter also checks every included Carve file and names
the file of each finding there.

The engine's default rules include a hint for a caption-looking paragraph
next to a table or image, and `--lint-strict` fails on such hints as well.
`--caption-hints` only implies `--lint` since Carve 0.2.

### Lint rules

`--lint-rule NAME=on` switches a rule on, `--lint-rule NAME=off` switches it
off. The flag repeats, a later pair for the same rule wins, and it implies
`--lint`. Since Carve 0.2.3 the style rules are off unless you switch them on:
`block-opener-overindented`, `fence-closer-indented`,
`figure-group-single-panel`, `heading-marker-mixed`,
`list-item-block-overindented`, `plus-attach`, `slash-emphasis-across-lines`
and `table-column-arity`. The upgrade hints, such as `thematic-break-spelling`
for a `---` line where Carve writes `***`, are off too.

```bash
hugo-carve --content content --lint-strict \
  --lint-rule heading-marker-mixed=on \
  --lint-rule thematic-break-spelling=on \
  --lint-rule caption-looking-paragraph=off
```

```
hugo-carve: content/post.crv:1:1: heading-marker-mixed: ...
```

The engine checks the names and values: an unknown rule or a value other than
`on` and `off` stops the run with the engine's message, such as
`carve: option rules: unknown rule no-such-rule`.

Aligned table formatting is not exposed: hugo-carve renders HTML and does not
format Carve.

## Hugo configuration

Hugo must pass generated HTML through unchanged:

```toml
ignoreFiles = ['(?i)\.crv$']

[security]
allowContent = ['^text/html$', '^text/markdown$']
```

`ignoreFiles` keeps raw Carve sources out of `public/`, and `allowContent`
permits generated HTML content pages. The list has to name every content format
the site uses: with `'^text/html$'` alone, Hugo rejects Markdown pages. Keep `ignoreFiles` above `[security]`:
below it, TOML reads it as `security.ignoreFiles` and Hugo ignores it. Raw HTML
authored in Carve is escaped unless you run `hugo-carve --raw-html`.

Load Carve's stylesheet and wrap content with `.carve-content` when using
styled extensions. See [Styling](reference.md#styling).
