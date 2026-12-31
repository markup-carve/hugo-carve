# Changelog

Notable changes to `hugo-carve`.

Rendering is done by the Carve engine, which this repository never builds: it
links `carve-go`, and `carve-go` embeds a prebuilt WebAssembly module compiled
from `carve-rs`. An engine change can therefore alter output with no diff here,
so engine pin moves get an entry of their own.

## [Unreleased]

## v0.2.3 - 2026-12-30

This release stops conversions that lost content without a message, and removes
the pages of deleted sources. Pages render and lint with the Carve 0.2.4 engine
through the published carve-go v0.2.4 module (#94).

### Breaking

- One page expands at most 1,000 includes. Later directives stay in the page as
  text, and the run reports `include-budget`. Split a page that needs more (#94).
- `--lint-rule` accepts lint rules only. A name such as `include-not-found`
  stops the run, so remove it (#94).

### Fixes

- A straight quote after a colon or an equals sign closes when a space, the end
  of the text or closing punctuation follows, so `"Note:"` ends in a closing
  quote. In `ext=".crv"` the first quote now closes too; put such a value in a
  code span (#94).
- A `---` line right after the front matter stays text. It used to open a second
  block that swallowed the page (#88).
- Front matter after an attribute line, such as `{#meta}` before `---yaml`,
  reaches Hugo. A page with `draft: true` written that way was published (#88).
- The run stops with an error where it used to drop content: front matter
  without a closing `---` line, `---json` front matter that holds `null`, front
  matter after an attribute line in a form Hugo cannot read, and a `null` value
  in a symbols file (#89). The error for a missing closing line names the line
  of the opener (#95).
- A `{{% name %}}` shown in code is no longer run by Hugo (#88), also under
  `--profile minimal` (#92). The same holds for the JSON data of a chart, where
  `{{< name >}}` ran too; a chart whose data is valid JSON only after Hugo filled
  in the shortcode still runs it (#94). Pages rendered with `--raw-html`, or that use a
  symbol whose value calls a shortcode, are not escaped.
- The documented Hugo settings accept Markdown pages next to Carve pages and
  ignore `.CRV` sources. Copy both lines again: `allowContent` lists
  `'^text/markdown$'` too, and `ignoreFiles` is `'(?i)\.crv$'` (#88).
- A byte order mark no longer shifts the column of lint findings on line 1 (#88).
- `--deps` without `--includes` lists the include directives of each page under
  `unresolved` instead of writing an empty file (#88).
- A content directory given as a symbolic link is converted (#90).
- The example stylesheet shows static code groups, tabs from the seventh on, and
  spoilers on hover or tap. Copy `carve.css` again if your site uses it (#87).

### Improvements

- `--extensions` turns a table with `chart=bar`, `chart=line` or `chart=pie` into
  Chart.js data and keeps the table (#94).
- `--lint` reports the separator row of a pasted Markdown table as
  `markdown-table-separator-row`, so `--lint-strict` can fail on a page that
  passed before (#94).
- A run removes the page of a source that was deleted or renamed. The pages are
  listed in `.hugo-carve.json` in the output directory; commit that file together
  with the generated pages, or ignore both (#90). Runs that share an output
  directory update the list one after the other, except on Windows (#92).
- `--clean` removes only listed pages and keeps your own HTML files. On an
  existing site, run the converter once before `--clean` (#90).
- The guide shows the two build commands again, and the reference quotes the
  current error messages (#93).

## v0.2.2 - 2026-12-19

Hugo page rendering and lint follow the Carve 0.2.3 engine through the
published carve-go v0.2.3 module (#84).

### Fixes

- A code fence opener carries attributes: ```` ```js {.x #y} ```` puts the id and
  class on the rendered `<pre>` instead of dropping them (#84).

### Improvements

- `--lint-rule NAME=on|off` switches an engine lint rule on or off. It repeats,
  implies `--lint`, and an unknown rule or value stops the run (#84).
- The style lint rules, such as `heading-marker-mixed`, and the
  `thematic-break-spelling` hint are off by default, so `--lint-strict` no
  longer fails on them. Switch them on with `--lint-rule` (#84).

## v0.2.1 - 2026-12-12

Hugo page rendering follows the Carve 0.2.1 engine through the published
carve-go v0.2.1 module (#82).

### Fixes

- `<=>` remains text rather than becoming a double arrow. Six long-arrow
  spellings now render as arrows, including `<==>` for the double arrow (#82).

### Improvements

- README badges and a shorter license section (#80, #81).


## v0.2.0 - 2026-12-04

hugo-carve now renders Carve 0.2 through carve-go 0.2. Page HTML follows the 0.2
rules; the spec's `UPGRADING.md` lists what changes. Re-check pages whose output
you depend on.

### Breaking

- Pages render and lint through the Carve 0.2 binding of carve-go (#60, #61, #72).
- Raw HTML is escaped by default. `--raw-html` emits it verbatim; `--safe` names
  the default and is refused together with `--raw-html` (#60).
- `--static` uses the 0.2 static mode and no longer implies `--extensions` (#60).
- `caption-looking-paragraph` is on by default, so `--caption-hints` only
  implies `--lint`. Without `--includes`, lint reports each directive as
  `include-no-resolver`. Lint lines for included files drop the
  "(included at ...)" suffix (#60).
- An over-cap page under `--profile` is refused by the engine itself; the error
  names the body size, the profile and the cap (#60).

### Improvements

- `--includes` expands includes through the 0.2 engine (#62).
- `--extensions` enables the 0.2 standard extensions, including the navigation
  extensions (table of contents, heading numbers and permalinks, autolinks),
  external links, citations and references (#65, #66, #68).

### Engine

- Requires the published carve-go v0.2.0; pages render `{$name}: value`
  snippets (#72, #75).

## v0.1.7 - 2026-11-12

### Fixed

- A typed frontmatter opener (`---yaml`, the form `carve fmt` writes, and
  `---toml`, `---json`) reaches Hugo instead of being dropped, so the page keeps
  its title and params. A format Hugo cannot read is now an error (#55).
- The README quick start lists the Hugo config it needs. The guide had
  `ignoreFiles` below `[security]`, where Hugo never reads it and `.crv`
  sources get published; move it above in a copied config (#58).

## v0.1.6 - 2026-11-12

### Changed

- Require carve-go v0.1.11, which embeds carve-rs 0.1.14 (#53). Braced cell
  alignment (`|={>}`) renders aligned cells, `{table}` CSV/TSV includes take
  `@rows` and `@cols`, and an input that panicked the 0.1.13 engine renders.
  This also covers the interim carve-go v0.1.10 pin (#51).
- With `--lint-strict`, the new default findings fail the build: a `---` break
  reports `thematic-break-spelling` (write `***`) and a glued `|=>` reports
  `deprecated-cell-alignment` (write `|={>}`) (#53).

### Added

- `--caption-hints` runs the engine's opt-in `caption-looking-paragraph` lint
  rule. It implies `--lint` (#53).

## v0.1.5 - 2026-10-23

### Changed

- Require carve-go v0.1.8, which embeds carve-rs 0.1.11. `{{ file @region:name }}`
  includes take one marked region of a file (#47).
- `--safe` now turns includes off: with `--includes` too, every directive stays
  literal, no file is read, and the run says so once on stderr (#47).

### Added

- With `--includes`, `--lint` also lints every included Carve file. A finding
  there names the page, the included file and the include sites (#47).

## v0.1.4 - 2026-10-23

### Changed

- Require carve-go v0.1.7, which embeds the carve-rs 0.1.10 engine. An empty
  destination now parses as a link or image: `[x]()` renders `<a href="">`
  where it used to stay literal text (#45).

### Added

- `--lint` prints the engine's lint findings for every page, one line each,
  positioned in the file as written. `--lint-strict` also exits 1 when there is
  any finding (#45).

## v0.1.3 - 2026-10-14

### Changed

- Require carve-go v0.1.6, which embeds the carve-rs 0.1.9 engine. Tables,
  lists and included content use its current rendering rules (#44).
- Denied raw HTML blocks render as escaped code blocks under `--safe` and
  the article and comment profiles, rather than as escaped paragraphs (#44).
- Include warnings now use `include-id-rename` for a renamed id. Update build
  scripts that match the former `include-heading-id-rename` rule (#44).
- Image alt text and quoted include paths decode punctuation escapes. Double
  a backslash when it must remain literal (#44).

## v0.1.2 - 2026-10-08

### Fixed

- `--extensions` and `--static` render again. carve-go v0.1.5 selects
  extensions by registry key and refuses the name `all`, which this package
  sent, so either flag failed every page outright instead of enabling anything.
  markup-carve/hugo-carve#37

### Changed

- Requires carve-go v0.1.5, whose embedded engine moves from carve-rs 0.1.6 to
  0.1.8. Measured against the spec corpus at 0.1.8: 204 of 2223 documents
  rendered differently on the previous pin, 0 on this one. The change a page
  shows most directly is exact-case name lookup: a cross-reference whose case
  does not match its target now renders as literal text instead of linking to
  the differently-cased id. markup-carve/hugo-carve#37

## v0.1.1 - 2026-09-21

### Added

- `--includes` expands `{{ path }}` directives from disk, contained to
  `--include-root` (default: the content directory). Off by default.
  A relative `--include-root` resolves against the working directory.
  `--deps FILE` writes what each page read, for a build that needs to know when
  to run again. markup-carve/hugo-carve#27, markup-carve/hugo-carve#30

### Fixed

- A page opening with `{{ path }}` and carrying no front matter rendered to
  nothing: the JSON front-matter scan accepted any brace-balanced leading block,
  and an include directive balances. A leading block now has to parse as a JSON
  object to count as front matter.

### Changed

- Requires carve-go v0.1.3, the release exposing `RenderWithIncludes` and the
  WASI artifact rebuilt from carve-rs 0.1.6. markup-carve/hugo-carve#32

## v0.1.0 - 2026-09-09

First release.

### Added

- Hugo preprocessor for the Carve markup language. `.crv` content is converted
  to HTML for Hugo to consume, with a leading front matter block passed through
  unchanged so Hugo's own parser still reads it.
- `hugo-carve` command line entry point under `cmd/hugo-carve`. It takes flags
  only and refuses an unexpected operand: because Go's flag parsing stops at the
  first non-flag argument, `hugo-carve content --safe` would otherwise drop
  `--safe` silently and exit 0, so an operand is now a hard error. (#18)
- A symbol map, so `:name:` renders as something on a Hugo site instead of as
  its own source text. `convert.Options.Symbols`, and `--symbols FILE` /
  `--symbol NAME=VALUE` on the command line (both repeatable, merged left to
  right). Values are substituted raw, so the map is site configuration only -
  see the security note in the README. (#16)
- `--safe` / `convert.Options.Safe`, which escapes raw HTML (`=html` blocks and
  `{=html}` spans) instead of emitting it, so a site can render pages it did
  not author. Off by default. (#18)
- `--profile NAME` / `convert.Options.Profile`, forwarding the engine's
  `full|article|comment|minimal` profiles. Off by default. A body over the
  `comment` (100000 bytes) or `minimal` (10000 bytes) input cap is a hard error
  naming the cap and the actual size, instead of the engine's silent empty
  render that would publish a blank page with a green build
  (markup-carve/carve-rs#1190). (#20)

### Security

- The engine carries the Carve 0.1.3 security release, in which a list-valued
  URL attribute was only probed on its FIRST entry, so
  `srcset="safe.png 1x, javascript:alert(1) 2x"` passed sanitization on the
  second one. Nothing was ever published from this repository, so this is the
  floor the first release ships on rather than a fix to an installed version.

### Engine

- Rendering is provided by the released `carve-go` v0.1.2, which embeds the
  prebuilt Carve WebAssembly engine. (#22)
