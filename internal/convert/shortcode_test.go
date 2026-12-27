package convert

import (
	"strings"
	"testing"
)

// Hugo runs `{{%` anywhere in an HTML page, code included.
func TestConvert_ShortcodesInCodeAreEscaped(t *testing.T) {
	for name, tc := range map[string]struct {
		source, want string
		opts         Options
	}{
		"fence":        {"```text\n{{% w %}}\n```\n", `<code class="language-text">&#123;{% w %}}`, Options{}},
		"span":         {"`{{% w %}}`\n", "<code>&#123;{% w %}}</code>", Options{}},
		"diagram":      {"```mermaid\nA{{% x\n```\n", "A&#123;{% x</pre>", Options{Extensions: true}},
		"Hugo escape":  {"`{{%/* w */%}}`\n", "<code>{{%/* w */%}}</code>", Options{}},
		"open escape":  {"`{{%/* w`\n", "<code>&#123;{%/* w</code>", Options{}},
		"raw mode":     {"```=html\n<code>{{% p %}}</code>\n```\n", "<code>{{% p %}}</code>", Options{RawHTML: true}},
		"symbol value": {":w:\n", "<pre>{{% w %}}</pre>", Options{Symbols: map[string]string{"w": "<pre>{{% w %}}</pre>"}}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := ConvertWithOptions(tc.source, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(res.Output, tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, res.Output)
			}
		})
	}
}
