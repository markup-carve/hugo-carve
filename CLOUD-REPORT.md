# Report: title heading shown twice (issue "Small open points")

Base: origin/main `faa97a2`. Branch: `cloud/b18-hugo`. Spec: carve main `1699cd0`. Hugo 0.169.0 extended, the version of the CI.

## What changed

A heading that opens the page and repeats the front matter `title` is no longer written to the page, because the layout prints the title.
Its id, explicit or generated, is on the `<section>` around it (C2-H-027) and stays there, so no extra anchor is needed for it.
An id inside the heading text stays as an empty `<a id="..."></a>`.

- `internal/convert/title.go`: the step. It changes only the written page; `Result.BodyHTML` is still the full rendered body, so the conformance results cannot change.
- `--keep-title-heading` keeps the heading, for a layout that does not print `.Title` (some home pages). Without it the title would be missing there.
- `docs/reference.md` (section "The title heading", flag list) and `docs/guide.md`.
- Two new direct dependencies read the title: `github.com/pelletier/go-toml/v2` v2.4.3 and `go.yaml.in/yaml/v3` v3.0.6. Neither adds an indirect one.

The heading stays when it holds more than the title: footnote, link, image, abbreviation, inserted or deleted text. It also stays when text stands before it, when it is not level 1, and when the front matter has no title or does not parse.

## Changelog line

- A first heading that repeats the front matter title is no longer shown a second time below the title of the layout. Its id stays, so references still work. `--keep-title-heading` keeps the heading.

## Repro

`repro/page.crv`: front matter `title: My Title`, then `# My Title`, then `See [My Title][].`

```
$ hugo-carve --quiet --content repro && cat repro/page.html      (body only)
--- base
<section id="My-Title">
  <h1>My Title</h1>
  <p>See <a href="#My-Title">My Title</a>.</p>
</section>
--- new
<section id="My-Title">
  <p>See <a href="#My-Title">My Title</a>.</p>
</section>
```

## Forms checked

| Form | Result |
| --- | --- |
| explicit id | heading dropped, `<section id="top">` stays |
| generated id | dropped, id stays |
| reference by heading text, `</#id>`, `[x](#id)` | lead to the section |
| reference from another page | leads to the section |
| inline markup | dropped; ids inside it become empty anchors |
| footnote in the heading | heading stays, title shown twice as the task asks |
| table of contents, heading numbers (`--extensions`) | entry stays and leads to the section; numbers do not change (`1.1` stays `1.1`) |
| `comment` and `minimal` profile | the engine writes headings as `<p># My Title</p>`; not touched |

## Tests and checks

The new tests were run without the fix first and failed there: 15 of 15 "dropped" cases, `TestKeepTitleHeading`, and the site test ("has 2 h1, want 1" on 4 of 5 pages, with and without `--extensions`).

- `go build ./...`, `go vet ./...`, `gofmt -l .`: clean.
- `HUGO_CARVE_E2E=1 go test ./...` with Go 1.27.5: 170 top-level tests pass (262 with subtests), 0 fail, 10 skip. With Go 1.25.0: both packages pass.
  The skips: 5 tests that main skips always, 3 that need a corpus variable (`TestConformance` ran separately, see below), and 2 about unreadable files, which cannot run as root. No existing test was changed.
- `scripts/conformance-drift.sh` (the CI job): exit 0. Pin and carve-go main: 1430 comparable entries, 3 divergent (CC-9087, CC-9088, CC-9089).
- Not run: the GitHub workflows, and the 0.1 corpus tests (`CARVE_SPEC_CORPUS`), whose corpus no longer exists on carve main.

Real sites built with Hugo, every internal link followed to its page and id:

- Test site in the suite, 5 pages, layout that prints the title, with and without `--extensions`: no dead link.
- Public theme Ananke: 11 pages, 74 links (97 with `--extensions`), 0 dead. On the base each article had its title twice, now once; the footnote page still has it twice.
- `example/`: 4 pages, 7 links, 0 dead. Its headings differ from its titles, so it looks as before.

All 1322 `.crv` and `.md` files of the spec repository, base against new, plain and with `--extensions`: 13 pages differ in each mode. Each lost exactly its `<h1>` line, because it repeats the title. No id is lost. Reports were not compared, the lint code is untouched. hugo-carve has no formatter.
The pages: docs/includes, spec-history, case-study/index, cheatsheet, examples, technical-rationale, grammar, migrate-from-markdown, nested-braced-emphasis, get-started, playground, .vitepress/examples/demo.crv, tests/fixtures/playground-upgrade/demo-0.1.crv.

Time of one conversion of 128 KB, median of 5, same process, without and with the step:

| Input | without | with | step alone |
| --- | --- | --- | --- |
| ordinary document | 111.8 ms | 110.2 ms | 0.06 ms |
| `# My Title` and a reference, repeated | 176.6 ms | 176.8 ms | 0.09 ms |
| one heading of 128 KB full of markup | 124.3 ms | 163.2 ms | 46 ms |

The time of the whole command was not fully compared: each start spends about 10 s compiling the engine, on the base too, which hides the difference. That run was stopped.

## Points that did not match

- The task says the heading is shown twice when it is the target of a reference. On the base it was shown twice on every page that opens with its title, referenced or not: nothing ever dropped it. The fix covers both, since the cause is the same.
- The two closed boxes were run again on the base and hold: with `--profile minimal`, `{{% note %}}` in a code block is written as `&#123;{% note %}}`; and two runs at the same moment into one `--out` listed 60 of 60 pages in 3 of 3 tries, and the page of a source deleted after that was removed by the next run.
- The issue comments hold no further cases.

## Open

- To decide at review: dropping is the default, and a site whose layout does not print `.Title` needs `--keep-title-heading` after the update. The switch covers the whole run, not one page.
- A page without a `title` keeps its heading. Hugo 0.169 leaves `.Title` empty for it, so nothing is shown twice.
- A heading with an abbreviation that the page defines stays, so that its expansion is not lost; the title is then shown twice.
- Attributes of a dropped heading, such as a class, go with it (documented).

DONE
