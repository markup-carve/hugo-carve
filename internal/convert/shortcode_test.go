package convert

import (
	"strings"
	"testing"
)

// Hugo runs `{{%` anywhere in an HTML page, code included.
func TestConvert_ShortcodesInCodeAreEscaped(t *testing.T) {
	raw := Options{RawHTML: true}
	for name, tc := range map[string]struct {
		source, want string
		opts         Options
	}{
		"fence":          {"```text\n{{% w %}}\n```\n", `<code class="language-text">&#123;{% w %}}`, Options{}},
		"span":           {"`{{% w %}}`\n", "<code>&#123;{% w %}}</code>", Options{}},
		"diagram":        {"```mermaid\nA{{% x\n```\n", "A&#123;{% x</pre>", Options{Extensions: true}},
		"Hugo escape":    {"`{{%/* w */%}}`\n", "<code>{{%/* w */%}}</code>", Options{}},
		"raw mode fence": {"```text\n{{% w %}}\n```\n", "&#123;{% w %}}", raw},
		"raw block":      {"```=html\n{{% w %}}<code>{{% p %}}</code>\n```\n", "{{% w %}}<code>{{% p %}}</code>", raw},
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
