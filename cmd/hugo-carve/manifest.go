package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode"
)

// manifestFile lists the pages the runs of each content directory wrote, with a
// hash of their content, in the root of the output directory. Hugo ignores a
// name that starts with a dot.
const manifestFile = ".hugo-carve.json"

const manifestVersion = 1

var contentHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// manifest maps a content directory, relative to the output directory, to its
// pages and their hashes.
type manifest struct {
	Version int                          `json:"version"`
	Inputs  map[string]map[string]string `json:"inputs"`
}

// outputs tracks the pages of one run and removes the ones an earlier run of the
// same content directory left behind.
type outputs struct {
	root    string // the output directory, with links resolved
	input   string // the content directory, with links resolved
	key     string // the content directory, relative to root
	stored  manifest
	valid   bool                // whether the run found a usable manifest
	byHash  map[string][]string // the pages listed when the run began
	written map[string]string
}

func hashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func resolved(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return abs, nil
	}

	return real, err
}

func openOutputs(contentDir, outDir string, create bool) (*outputs, error) {
	if outDir == "" {
		outDir = contentDir
	}
	if create {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return nil, fmt.Errorf("create %q: %w", outDir, err)
		}
	}
	root, err := resolved(outDir)
	if err != nil {
		return nil, fmt.Errorf("output directory %q: %w", outDir, err)
	}
	input, err := resolved(contentDir)
	if err != nil {
		return nil, fmt.Errorf("content directory %q: %w", contentDir, err)
	}
	// Relative, so that both can move together. Two Windows drives have no relative path.
	key, err := filepath.Rel(root, input)
	if err != nil {
		key = input
	}

	stored, valid := readManifest(root)

	byHash := map[string][]string{}
	for _, pages := range stored.Inputs {
		for page, hash := range pages {
			byHash[hash] = append(byHash[hash], page)
		}
	}

	return &outputs{
		root: root, input: input, key: filepath.ToSlash(key),
		stored: stored, valid: valid, byHash: byHash, written: map[string]string{},
	}, nil
}

// readManifest lists nothing, so that nothing is removed, when the file is
// missing, damaged in any place or of another version.
func readManifest(root string) (m manifest, valid bool) {
	empty := manifest{Version: manifestVersion, Inputs: map[string]map[string]string{}}
	path := filepath.Join(root, manifestFile)
	if !isPlainFile(path) {
		return empty, false
	}
	blob, err := os.ReadFile(path)
	if err != nil {
		return empty, false
	}
	if json.Unmarshal(blob, &m) != nil || m.Version != manifestVersion || m.Inputs == nil {
		return empty, false
	}
	for _, pages := range m.Inputs {
		if pages == nil {
			return empty, false
		}
		for page, hash := range pages {
			local := filepath.FromSlash(page)
			if !filepath.IsLocal(local) || filepath.Clean(local) != local || filepath.Ext(page) != ".html" || !contentHash.MatchString(hash) {
				return empty, false
			}
		}
	}

	return m, true
}

// isPlainFile reports whether path is a file, not a link to one.
func isPlainFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func (o *outputs) path(page string) string {
	return filepath.Join(o.root, filepath.FromSlash(page))
}

// add lists a page this run wrote.
func (o *outputs) add(page, content string) {
	o.written[page] = hashOf([]byte(content))
}

// overwritesForeign reports whether the page exists with content that no run
// wrote. Without a manifest an older generated page looks the same, so it is false.
func (o *outputs) overwritesForeign(page, content string) bool {
	if !o.valid {
		return false
	}
	path := o.path(page)
	// Reading a pipe or a device could block, and a write to it replaces nothing.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	hash := hashOf(current)

	return hash != hashOf([]byte(content)) && hash != o.written[page] && !o.isListed(path, page, hash)
}

// isListed reports whether a run wrote this content to the page. On a file system
// that ignores case, the page can be listed under its old name.
func (o *outputs) isListed(path, page, hash string) bool {
	if slices.Contains(o.byHash[hash], page) {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return slices.ContainsFunc(o.byHash[hash], func(listed string) bool {
		other, err := os.Stat(o.path(listed))

		return err == nil && os.SameFile(info, other)
	})
}

// reload reads the manifest again, because a run of another content directory may
// have changed it since. A page that several of them write belongs to the last one.
func (o *outputs) reload() {
	o.stored, _ = readManifest(o.root)
	for key, pages := range o.stored.Inputs {
		if key != o.key {
			for page := range o.written {
				delete(pages, page)
			}
		}
	}
}

// listed returns the pages of earlier runs that this run did not write.
func (o *outputs) listed() []string {
	var pages []string
	for page := range o.stored.Inputs[o.key] {
		if _, ok := o.written[page]; !ok {
			pages = append(pages, page)
		}
	}
	slices.Sort(pages)

	return pages
}

// hasSource reports whether the page has a source now. It looks again, because an
// overlapping run can have converted a source this run did not see, and it follows
// links, which the walk does not. It is also true when the look fails.
func (o *outputs) hasSource(page string) bool {
	if _, err := os.Stat(o.input); err != nil {
		return true
	}
	stem := strings.TrimSuffix(filepath.Join(o.input, filepath.FromSlash(page)), ".html")

	return slices.ContainsFunc(carveExts, func(ext string) bool {
		return slices.ContainsFunc(spellings(ext), func(ext string) bool {
			info, err := os.Lstat(stem + ext)
			if err != nil {
				return !isAbsent(err)
			}
			return !info.IsDir()
		})
	})
}

// spellings returns the lower-case ext in every mix of cases, all of which isCarve accepts.
func spellings(ext string) []string {
	all := []string{""}
	for _, r := range ext {
		next := make([]string, 0, 2*len(all))
		for _, prefix := range all {
			next = append(next, prefix+string(r))
			if upper := unicode.ToUpper(r); upper != r {
				next = append(next, prefix+string(upper))
			}
		}
		all = next
	}

	return all
}

// isAbsent also covers a path below something that is now a file.
func isAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// removeLeftovers removes the listed pages this run did not write, except the
// ones that still have a source when keepSourced is set. A page that changed
// since, or that a link leads to, stays and is no longer listed.
func (o *outputs) removeLeftovers(keepSourced bool) (removed, kept []string, err error) {
	leftovers := o.listed()
	pages := o.stored.Inputs[o.key]
	inUse := o.inUse(len(leftovers) > 0)
	for _, page := range leftovers {
		path := o.path(page)
		info, statErr := os.Lstat(path)
		if isAbsent(statErr) {
			delete(pages, page)
			continue
		}
		if statErr != nil {
			return removed, kept, statErr
		}
		// On a file system that ignores case, a renamed page is still the same file.
		if slices.ContainsFunc(inUse[info.Size()], func(other fs.FileInfo) bool { return os.SameFile(info, other) }) {
			delete(pages, page)
			continue
		}
		own, err := o.isOwn(path, info, pages[page])
		if err != nil {
			return removed, kept, err
		}
		if !own {
			kept = append(kept, page)
			delete(pages, page)
			continue
		}
		if keepSourced && o.hasSource(page) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return removed, kept, err
		}
		removed = append(removed, page)
		delete(pages, page)
	}

	return removed, kept, nil
}

func (o *outputs) isOwn(path string, info fs.FileInfo, hash string) (bool, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || dir != filepath.Dir(path) || !info.Mode().IsRegular() {
		return false, err
	}
	content, err := os.ReadFile(path)

	return err == nil && hashOf(content) == hash, err
}

// inUse holds the pages of this run and of other content directories, by size.
func (o *outputs) inUse(needed bool) map[int64][]fs.FileInfo {
	bySize := map[int64][]fs.FileInfo{}
	if !needed {
		return bySize
	}
	note := func(pages map[string]string) {
		for page := range pages {
			if info, err := os.Stat(o.path(page)); err == nil {
				bySize[info.Size()] = append(bySize[info.Size()], info)
			}
		}
	}
	note(o.written)
	for key, pages := range o.stored.Inputs {
		if key != o.key {
			note(pages)
		}
	}

	return bySize
}

// save writes the manifest, or removes it once it lists nothing.
func (o *outputs) save() error {
	pages := o.stored.Inputs[o.key]
	if pages == nil {
		pages = map[string]string{}
		o.stored.Inputs[o.key] = pages
	}
	for page, hash := range o.written {
		pages[page] = hash
	}
	for key, pages := range o.stored.Inputs {
		if len(pages) == 0 {
			delete(o.stored.Inputs, key)
		}
	}

	path := filepath.Join(o.root, manifestFile)
	if _, err := os.Lstat(path); err == nil && !isPlainFile(path) {
		return nil
	} else if err != nil && len(o.stored.Inputs) == 0 {
		return nil
	}
	if len(o.stored.Inputs) == 0 {
		return os.Remove(path)
	}
	encoded, err := json.MarshalIndent(o.stored, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, append(encoded, '\n'), 0o644)
}

// clean removes every listed page of the content directory.
func (c *converter) cleanOutputs(sources []string) error {
	defer c.lockOutputs()()
	c.outputs.reload()
	removed, kept, err := c.outputs.removeLeftovers(false)
	for _, page := range removed {
		c.logf("  - removed %s\n", c.shownPath(page))
	}
	if err != nil {
		return fmt.Errorf("clean: %w", errors.Join(err, c.outputs.save()))
	}
	listed := map[string]bool{}
	for _, page := range slices.Concat(removed, kept) {
		listed[page] = true
	}
	for _, src := range sources {
		page, pageErr := c.pageOf(src)
		if pageErr != nil {
			return pageErr
		}
		if _, statErr := os.Lstat(c.outputs.path(page)); statErr == nil && !listed[page] {
			listed[page] = true
			fmt.Fprintf(c.warn, "hugo-carve: kept %s: %s does not list it\n", c.shownPath(page), manifestFile)
		}
	}
	c.reportKept(kept)
	if err := c.outputs.save(); err != nil {
		return fmt.Errorf("clean: %w", err)
	}
	c.logf("hugo-carve: cleaned %d page(s)\n", len(removed))

	return nil
}

func (c *converter) lockOutputs() (unlock func()) {
	unlock, busy := lockDirectory(c.outputs.root)
	if busy {
		fmt.Fprintf(c.warn, "hugo-carve: another run holds %s, so %s is updated without waiting longer and can lose entries\n", c.outputs.root, manifestFile)
	}

	return unlock
}

// finishOutputs updates the manifest after a conversion. A run that failed
// removes nothing, but still lists what it wrote.
func (c *converter) finishOutputs(failed bool) error {
	defer c.lockOutputs()()
	c.outputs.reload()
	var err error
	if !failed {
		var removed, kept []string
		removed, kept, err = c.outputs.removeLeftovers(true)
		for _, page := range removed {
			c.logf("  - removed %s: its source is gone\n", c.shownPath(page))
		}
		c.reportKept(kept)
	}
	if err := errors.Join(err, c.outputs.save()); err != nil {
		return fmt.Errorf("update %s: %w", manifestFile, err)
	}

	return nil
}

func (c *converter) reportKept(pages []string) {
	for _, page := range pages {
		fmt.Fprintf(c.warn, "hugo-carve: kept %s: it changed since hugo-carve wrote it\n", c.shownPath(page))
	}
}

func (c *converter) shownPath(page string) string {
	dir := c.outDir
	if dir == "" {
		dir = c.contentDir
	}

	return filepath.Join(dir, filepath.FromSlash(page))
}

// pageOf is the path of a source's page, relative to the output directory.
func (c *converter) pageOf(src string) (string, error) {
	rel, err := filepath.Rel(c.contentDir, src)
	if err != nil {
		return "", err
	}

	return filepath.ToSlash(strings.TrimSuffix(rel, filepath.Ext(rel)) + ".html"), nil
}

func (c *converter) logf(format string, args ...any) {
	if !c.quiet {
		fmt.Fprintf(c.log, format, args...)
	}
}
