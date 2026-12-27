package convert

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	carve "github.com/markup-carve/carve-go"
)

// Finding is one lint finding, positioned in the file it arose in.
type Finding struct {
	// File is the included file the finding arose in, relative to the include
	// root and slash-separated. Empty for the page's own findings.
	File    string
	Line    int
	Column  int
	Rule    string
	Message string
}

// Lint runs the engine's lint pass over a content file's Carve body.
//
// Front matter is split off first, the same way ConvertWithOptions does, since
// TOML and JSON front matter are not Carve. The engine reports UTF-8 byte
// ranges; they become 1-based lines and codepoint columns in the file.
//
// With Includes on, the pass also lints every included Carve file.
func Lint(source string, opts Options) ([]Finding, error) {
	fm, body := splitFrontMatter(source)
	body = bodyForEngine(fm, body)

	// 0.2 lint reads no extensions (C2-W-109), so opts.Extensions does not apply.
	lintOpts := carve.LintOptions{Rules: opts.LintRules}
	page := ""
	if opts.Includes {
		lintOpts.Include = &carve.Include{Root: opts.IncludeRoot, SourcePath: opts.SourcePath}
		rel, err := filepath.Rel(opts.IncludeRoot, opts.SourcePath)
		if err != nil {
			return nil, fmt.Errorf("source path %q: %w", opts.SourcePath, err)
		}
		page = filepath.ToSlash(rel)
	}

	found, err := carve.Lint(context.Background(), body, lintOpts)
	if err != nil {
		return nil, err
	}
	findings := make([]Finding, 0, len(found))
	own := newLineIndex(source)
	included := map[string]*lineIndex{}
	for _, d := range found {
		finding := Finding{File: d.File, Rule: d.Code, Message: d.Message}
		lines, prefix := own, len(source)-len(body)
		if d.File != "" && d.File != page {
			if included[d.File] == nil {
				blob, err := os.ReadFile(filepath.Join(opts.IncludeRoot, filepath.FromSlash(d.File)))
				if err != nil {
					return nil, fmt.Errorf("read included file %q: %w", d.File, err)
				}
				included[d.File] = newLineIndex(string(blob))
			}
			lines, prefix = included[d.File], 0
		} else {
			finding.File = ""
		}
		if d.Range != nil {
			finding.Line, finding.Column = lines.position(prefix + d.Range.StartOffset)
		}
		findings = append(findings, finding)
	}
	return findings, nil
}

// lineIndex holds the byte offset at which each line of a text starts.
type lineIndex struct {
	text   string
	starts []int
}

func newLineIndex(text string) *lineIndex {
	starts := []int{0}
	for i := range len(text) {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}

	return &lineIndex{text: text, starts: starts}
}

// position turns a byte offset into a 1-based line and codepoint column. A
// leading BOM takes no column.
func (l *lineIndex) position(offset int) (int, int) {
	offset = min(max(offset, 0), len(l.text))
	line, found := slices.BinarySearch(l.starts, offset)
	if !found {
		line--
	}
	before := l.text[l.starts[line]:offset]
	if line == 0 {
		before = strings.TrimPrefix(before, "\uFEFF")
	}

	return line + 1, utf8.RuneCountInString(before) + 1
}
