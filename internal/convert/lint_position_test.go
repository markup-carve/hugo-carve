package convert

import "testing"

func TestLint_Positions(t *testing.T) {
	for source, want := range map[string][2]int{
		"\uFEFF{#oops}\n":                          {1, 1},
		"\uFEFFé\n\n{#oops}\n":                     {3, 1},
		"---yaml\ntitle: T\n---\n---\n\n{#oops}\n": {6, 1},
		"a\r\n\r\n{#oops}\r\n":                     {3, 1},
	} {
		found, err := Lint(source, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 || found[0].Line != want[0] || found[0].Column != want[1] {
			t.Errorf("Lint(%q) = %+v, want one finding at %v", source, found, want)
		}
	}
}

func TestLineIndex_Position(t *testing.T) {
	index := newLineIndex("\uFEFFäb\ncd\n")
	for offset, want := range map[int][2]int{0: {1, 1}, 3: {1, 1}, 5: {1, 2}, 6: {1, 3}, 7: {2, 1}, 9: {2, 3}, 10: {3, 1}, 99: {3, 1}} {
		if line, column := index.position(offset); line != want[0] || column != want[1] {
			t.Errorf("position(%d) = %d:%d, want %v", offset, line, column, want)
		}
	}
}
