package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type tree struct {
	t   *testing.T
	dir string
}

func newTree(t *testing.T, sources ...string) tree {
	tr := tree{t, t.TempDir()}
	for _, name := range sources {
		tr.write(name, "# "+name+"\n")
	}
	return tr
}

func (tr tree) path(name string) string { return filepath.Join(tr.dir, name) }

func (tr tree) write(name, content string) {
	tr.t.Helper()
	if err := os.MkdirAll(filepath.Dir(tr.path(name)), 0o755); err != nil {
		tr.t.Fatal(err)
	}
	writeFile(tr.t, tr.path(name), content)
}

func (tr tree) remove(name string) {
	tr.t.Helper()
	if err := os.Remove(tr.path(name)); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr tree) rename(from, to string) {
	tr.t.Helper()
	if err := os.Rename(tr.path(from), tr.path(to)); err != nil {
		tr.t.Fatal(err)
	}
}

// run converts content into out, or in place when out is empty.
func (tr tree) run(content, out string, flags ...string) string {
	tr.t.Helper()
	args := append([]string{"--quiet", "--content", tr.path(content)}, flags...)
	if out != "" {
		args = append(args, "--out", tr.path(out))
	}
	logged, err := runCapture(tr.t, args...)
	if err != nil {
		tr.t.Fatalf("run %v: %v", args, err)
	}
	return logged
}

func (tr tree) want(present bool, names ...string) {
	tr.t.Helper()
	for _, name := range names {
		if _, err := os.Lstat(tr.path(name)); (err == nil) != present {
			tr.t.Errorf("%s: present = %v, want %v", name, err == nil, present)
		}
	}
}

func TestLeftovers_DeletedAndRenamedSources(t *testing.T) {
	for _, out := range []string{"", "out"} {
		tr := newTree(t, "content/keep.crv", "content/gone.crv", "content/sub/old.crv")
		dir := "content/"
		if out != "" {
			dir = "out/"
		}
		tr.write(dir+"own.html", "mine")
		tr.run("content", out)
		tr.want(true, dir+"gone.html", dir+"sub/old.html")
		tr.remove("content/gone.crv")
		tr.rename("content/sub/old.crv", "content/sub/new.crv")
		tr.run("content", out)
		tr.want(false, dir+"gone.html", dir+"sub/old.html")
		tr.want(true, dir+"keep.html", dir+"sub/new.html", dir+"own.html")
	}
}

func TestLeftovers_EditedPageStays(t *testing.T) {
	tr := newTree(t, "content/a.crv", "content/b.crv")
	tr.run("content", "")
	tr.write("content/a.html", "edited")
	tr.remove("content/a.crv")
	if logged := tr.run("content", ""); !strings.Contains(logged, "a.html: it changed") {
		t.Errorf("no notice about the kept page: %q", logged)
	}
	tr.want(true, "content/a.html")
	tr.run("content", "", "--clean")
	tr.want(true, "content/a.html")
	tr.want(false, "content/b.html", "content/"+manifestFile)
}

func TestLeftovers_UnusableManifestRemovesNothing(t *testing.T) {
	hash := strings.Repeat("0", 64)
	for _, stored := range []string{
		"", "{", "null", `{"version":0,"inputs":{".":{"gone.html":"` + hash + `"}}}`,
		`{"version":1,"inputs":{".":{"../out.html":"` + hash + `"}}}`,
		`{"version":1,"inputs":{".":{"gone.html":"x"}}}`,
		`{"version":1,"inputs":{".":{},"../other":null}}`,
	} {
		tr := newTree(t, "content/keep.crv", "content/gone.crv")
		tr.run("content", "")
		tr.remove("content/gone.crv")
		tr.remove("content/" + manifestFile)
		if stored != "" {
			tr.write("content/"+manifestFile, stored)
		}
		tr.run("content", "")
		tr.want(true, "content/gone.html", "content/keep.html")
		// The list is usable again for what this run wrote.
		tr.remove("content/keep.crv")
		tr.run("content", "")
		tr.want(false, "content/keep.html")
		tr.want(true, "content/gone.html")
	}
}

func TestLeftovers_ContentDirectoriesShareAnOutput(t *testing.T) {
	tr := newTree(t, "a/one.crv", "a/both.crv", "b/two.crv", "b/both.crv")
	tr.run("a", "out")
	tr.run("b", "out")
	tr.want(true, "out/one.html", "out/two.html", "out/both.html")
	// The last writer owns the shared page.
	tr.remove("a/one.crv")
	tr.remove("a/both.crv")
	tr.run("a", "out")
	tr.want(false, "out/one.html")
	tr.want(true, "out/two.html", "out/both.html")
	tr.remove("b/both.crv")
	tr.run("b", "out")
	tr.want(false, "out/both.html")
	tr.run("a", "out", "--clean")
	tr.want(true, "out/two.html", "out/"+manifestFile)
	tr.run("b", "out", "--clean")
	tr.want(false, "out/two.html", "out/"+manifestFile)
}

func TestLeftovers_LinksStay(t *testing.T) {
	tr := newTree(t, "content/a.crv", "content/sub/b.crv")
	tr.run("content", "out")
	tr.rename("out/a.html", "a.html")
	tr.rename("out/sub", "elsewhere")
	for from, to := range map[string]string{"out/a.html": "a.html", "out/sub": "elsewhere"} {
		if err := os.Symlink(tr.path(to), tr.path(from)); err != nil {
			t.Skip(err)
		}
	}
	tr.remove("content/a.crv")
	tr.remove("content/sub/b.crv")
	tr.run("content", "out")
	tr.want(true, "out/a.html", "a.html", "elsewhere/b.html")
}

func TestLeftovers_FailedRunRemovesNothing(t *testing.T) {
	tr := newTree(t, "content/a.crv", "content/gone.crv")
	tr.run("content", "")
	tr.remove("content/gone.crv")
	tr.write("content/a.crv", "# Changed\n")
	tr.write("content/z.crv", "---yaml\nunclosed\n")
	if _, err := runCapture(t, "--quiet", "--content", tr.path("content")); err == nil {
		t.Fatal("the run did not fail")
	}
	tr.want(true, "content/gone.html")
	tr.remove("content/z.crv")
	tr.remove("content/a.crv")
	tr.run("content", "")
	tr.want(false, "content/gone.html", "content/a.html")
}

// On a file system that ignores case, the new page is the file the old name leads to.
func TestLeftovers_SameFileUnderANewNameStays(t *testing.T) {
	tr := newTree(t, "content/old.crv")
	tr.run("content", "")
	tr.rename("content/old.crv", "content/new.crv")
	if err := os.Link(tr.path("content/old.html"), tr.path("content/new.html")); err != nil {
		t.Skip(err)
	}
	tr.run("content", "")
	tr.want(true, "content/new.html", "content/old.html")
}

func TestClean_KeepsWhatItDidNotWrite(t *testing.T) {
	tr := newTree(t, "content/about.crv")
	tr.write("content/about.html", "mine")
	if logged := tr.run("content", "", "--clean"); !strings.Contains(logged, "about.html") {
		t.Errorf("no notice about the kept page: %q", logged)
	}
	tr.want(true, "content/about.html")
	tr.run("content", "missing", "--clean")
	tr.want(false, "missing")
}

func TestLeftovers_LinkedContentDirectory(t *testing.T) {
	tr := newTree(t, "content/a.crv", "content/sub/b.crv")
	tr.run("content", "")
	if err := os.Symlink(tr.path("content"), tr.path("link")); err != nil {
		t.Skip(err)
	}
	tr.remove("content/a.crv")
	tr.run("link", "")
	tr.want(true, "content/sub/b.html")
	tr.want(false, "content/a.html")
}

func TestLeftovers_FailedChecksRemoveNothing(t *testing.T) {
	for _, flags := range [][]string{{"--deps", "missing/deps.json"}, {"--lint-strict"}} {
		tr := newTree(t, "content/gone.crv")
		tr.write("content/lint.crv", "{#oops}\n")
		tr.run("content", "")
		tr.remove("content/gone.crv")
		if _, err := runCapture(t, append(flags, "--quiet", "--content", tr.path("content"))...); err == nil {
			t.Fatalf("%v did not fail", flags)
		}
		tr.want(true, "content/gone.html")
	}
}

func TestLeftovers_DirectoryBecameAFile(t *testing.T) {
	tr := newTree(t, "content/sub/a.crv", "content/b.crv")
	tr.run("content", "")
	tr.rename("content/sub", "moved")
	tr.write("content/sub", "a file")
	tr.run("content", "")
	tr.want(true, "content/sub", "content/b.html")
}

func TestLeftovers_ManifestChangedDuringTheRun(t *testing.T) {
	tr := newTree(t, "a/one.crv", "b/two.crv")
	open := func(content string) *outputs {
		o, err := openOutputs(tr.path(content), tr.path("out"), true)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	a, b := open("a"), open("b")
	for page, o := range map[string]*outputs{"one.html": a, "two.html": b} {
		o.add(page, page)
		o.reload()
		if err := o.save(); err != nil {
			t.Fatal(err)
		}
	}
	if stored, _ := readManifest(a.root); len(stored.Inputs) != 2 {
		t.Errorf("listed inputs = %v", stored.Inputs)
	}
}

func TestConvert_NamesAForeignFileItOverwrites(t *testing.T) {
	const notice = "overwriting "
	tr := newTree(t, "content/about.crv", "content/other.crv")
	tr.write("content/about.html", "mine")
	if logged := tr.run("content", ""); strings.Contains(logged, notice) {
		t.Errorf("a run without a list reported %q", logged)
	}
	tr.write("content/about.crv", "# Changed\n")
	tr.write("content/new.crv", "# New\n")
	tr.write("content/new.html", "mine")
	tr.write("content/other.html", "edited")
	logged := tr.run("content", "")
	if strings.Count(logged, notice) != 2 || !strings.Contains(logged, "new.html") || !strings.Contains(logged, "other.html") {
		t.Errorf("expected new.html and other.html, got %q", logged)
	}
	if logged := tr.run("content", ""); logged != "" {
		t.Errorf("an unchanged run reported %q", logged)
	}
}

func TestConvert_PageOfAnotherContentDirectoryIsNotForeign(t *testing.T) {
	tr := newTree(t, "a/both.crv")
	tr.write("b/both.crv", "# Other\n")
	tr.run("a", "out")
	if logged := tr.run("b", "out"); logged != "" {
		t.Errorf("reported %q", logged)
	}
}

func TestLeftovers_PageAddedByAnOverlappingRunStays(t *testing.T) {
	tr := newTree(t, "content/old.crv", "content/gone.crv")
	tr.run("content", "")
	tr.remove("content/gone.crv")
	tr.rename("content/old.crv", "old.crv")
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	slow := &converter{contentDir: tr.path("content"), quiet: true, log: devNull, warn: devNull}
	if err := slow.walk(); err != nil {
		t.Fatal(err)
	}
	// Its page is the same as before, so a hash would not tell that it is new.
	tr.rename("old.crv", "content/old.crv")
	tr.write("content/new.crv", "# New\n")
	tr.run("content", "")
	if err := slow.finishOutputs(false); err != nil {
		t.Fatal(err)
	}
	tr.want(true, "content/old.html", "content/new.html")
	tr.want(false, "content/gone.html")
	tr.remove("content/new.crv")
	tr.run("content", "")
	tr.want(false, "content/new.html")
}

func TestConvert_NamesAPageReplacedByAnother(t *testing.T) {
	tr := newTree(t, "content/a.crv", "content/b.crv")
	tr.run("content", "")
	page, err := os.ReadFile(tr.path("content/b.html"))
	if err != nil {
		t.Fatal(err)
	}
	tr.write("content/a.html", string(page))
	if logged := tr.run("content", ""); !strings.Contains(logged, "a.html") {
		t.Errorf("got %q", logged)
	}
}

func TestConvert_NamesAnUnreadableFileItOverwrites(t *testing.T) {
	tr := newTree(t, "content/a.crv")
	tr.run("content", "")
	tr.write("content/b.crv", "# B\n")
	tr.write("content/b.html", "mine")
	if err := os.Chmod(tr.path("content/b.html"), 0o200); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(tr.path("content/b.html")); err == nil {
		t.Skip("the file system ignores the permission")
	}
	if logged := tr.run("content", ""); !strings.Contains(logged, "b.html") {
		t.Errorf("got %q", logged)
	}
}

// As on a file system that ignores case, both names lead to the same page.
func TestConvert_RenamedPageIsNotForeign(t *testing.T) {
	tr := newTree(t, "content/old.crv")
	tr.run("content", "")
	tr.remove("content/old.crv")
	tr.write("content/new.crv", "# Changed\n")
	if err := os.Link(tr.path("content/old.html"), tr.path("content/new.html")); err != nil {
		t.Skip(err)
	}
	if logged := tr.run("content", ""); logged != "" {
		t.Errorf("reported %q", logged)
	}
}

func TestLeftovers_SourceBehindALinkKeepsItsPage(t *testing.T) {
	tr := newTree(t, "content/sub/a.crv", "content/b.crv")
	tr.run("content", "out")
	tr.rename("content/sub", "elsewhere")
	if err := os.Symlink(tr.path("elsewhere"), tr.path("content/sub")); err != nil {
		t.Skip(err)
	}
	tr.run("content", "out")
	tr.want(true, "out/sub/a.html")
	tr.remove("elsewhere/a.crv")
	tr.run("content", "out")
	tr.want(false, "out/sub/a.html")
}

func TestLeftovers_ContentLinkRetargetedDuringTheRun(t *testing.T) {
	tr := newTree(t, "first/a.crv", "second/b.crv")
	link := func(to string) {
		if err := os.Symlink(tr.path(to), tr.path("content")); err != nil {
			t.Skip(err)
		}
	}
	link("first")
	tr.run("content", "")
	o, err := openOutputs(tr.path("content"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	tr.remove("content")
	link("second")
	if removed, _, err := o.removeLeftovers(true); err != nil || len(removed) != 0 {
		t.Errorf("removed %v, %v", removed, err)
	}
	tr.want(true, "first/a.html")
}

func TestLeftovers_UnreadableSourceDirectoryKeepsPages(t *testing.T) {
	tr := newTree(t, "content/sub/a.crv")
	tr.run("content", "out")
	o, err := openOutputs(tr.path("content"), tr.path("out"), true)
	if err != nil {
		t.Fatal(err)
	}
	tr.remove("content/sub/a.crv")
	if err := os.Chmod(tr.path("content/sub"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(tr.path("content/sub"), 0o755)
	if _, err := os.ReadDir(tr.path("content/sub")); err == nil {
		t.Skip("the file system ignores the permission")
	}
	if removed, _, _ := o.removeLeftovers(true); len(removed) != 0 {
		t.Errorf("removed %v", removed)
	}
}

func TestHasSource(t *testing.T) {
	tr := newTree(t, "content/a.CrV", "content/b.crv.txt", "content/d.crv/x.crv")
	o, err := openOutputs(tr.path("content"), tr.path("out"), true)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]bool{"a.html": true, "b.html": false, "d.html": false, "none/c.html": false} {
		if got := o.hasSource(page); got != want {
			t.Errorf("hasSource(%q) = %v", page, got)
		}
	}
	tr.rename("content", "away")
	if !o.hasSource("b.html") {
		t.Error("a missing content directory must keep every page")
	}
}

func TestLeftovers_RunsThatFinishTogetherKeepEveryEntry(t *testing.T) {
	if !locksDirectories {
		t.Skip("no directory lock on this system")
	}
	tr := newTree(t)
	const runs = 40
	// A large list keeps each update busy long enough to overlap with the others.
	var filler []string
	for i := range 2000 {
		filler = append(filler, fmt.Sprintf("page%d.html", i))
	}
	var converters []*converter
	for i := range runs {
		content := fmt.Sprintf("c%d", i)
		tr.write(content+"/a.crv", "# A\n")
		o, err := openOutputs(tr.path(content), tr.path("out"), true)
		if err != nil {
			t.Fatal(err)
		}
		o.add(content+".html", content)
		if i == 0 {
			for _, page := range filler {
				o.add(page, page)
			}
		}
		converters = append(converters, &converter{quiet: true, warn: os.Stderr, outputs: o})
	}
	if err := converters[0].finishOutputs(false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, c := range converters[1:] {
		wg.Go(func() {
			if err := c.finishOutputs(false); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if stored, _ := readManifest(converters[0].outputs.root); len(stored.Inputs) != runs {
		t.Errorf("%d of %d content directories are listed", len(stored.Inputs), runs)
	}
}

func TestClean_KeepsEntriesAddedSinceItStarted(t *testing.T) {
	tr := newTree(t, "a/one.crv", "b/two.crv")
	tr.run("a", "out")
	o, err := openOutputs(tr.path("a"), tr.path("out"), false)
	if err != nil {
		t.Fatal(err)
	}
	tr.run("b", "out")
	c := &converter{contentDir: tr.path("a"), outDir: tr.path("out"), clean: true, quiet: true, warn: os.Stderr, outputs: o}
	if err := c.cleanOutputs(nil); err != nil {
		t.Fatal(err)
	}
	tr.want(false, "out/one.html")
	tr.remove("b/two.crv")
	tr.run("b", "out")
	tr.want(false, "out/two.html")
}
