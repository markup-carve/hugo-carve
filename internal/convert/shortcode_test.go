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
		"fence":           {"```text\n{{% w %}}\n```\n", `<code class="language-text">&#123;{% w %}}`, Options{}},
		"span":            {"`{{% w %}}`\n", "<code>&#123;{% w %}}</code>", Options{}},
		"diagram":         {"```mermaid\nA{{% x\n```\n", "A&#123;{% x</pre>", Options{Extensions: true}},
		"Hugo escape":     {"`{{%/* w */%}}`\n", "<code>{{%/* w */%}}</code>", Options{}},
		"open escape":     {"`{{%/* w`\n", "<code>&#123;{%/* w</code>", Options{}},
		"raw mode":        {"```=html\n<code>{{% p %}}</code>\n```\n", "<code>{{% p %}}</code>", Options{RawHTML: true}},
		"raw but article": {"`{{% w %}}`\n", "<code>&#123;{% w %}}</code>", Options{RawHTML: true, Profile: "article"}},
		"shown, not used": {"`{{% n %}}`\n", "<code>&#123;{% n %}}</code>", Options{Symbols: map[string]string{"n": "{{% n %}}"}}},
		"overlapping":     {"`{{%/*/%}}`\n", "<code>&#123;{%/*/%}}</code>", Options{}},
		"unused symbol":   {"`{{% w %}}`\n", "<code>&#123;{% w %}}</code>", Options{Symbols: map[string]string{"n": "{{% n %}}"}}},
		"two escapes":     {"`{{%/* a */%}} {{% b %}} {{%/* c`\n", "<code>{{%/* a */%}} &#123;{% b %}} &#123;{%/* c</code>", Options{}},
		"symbol value":    {":w:\n", "<pre>{{% w %}}</pre>", Options{Symbols: map[string]string{"w": "<pre>{{% w %}}</pre>"}}},
		"minimal fence":   {"```text\na {{% w %}}\n\nb {{%/* h */%}}\n```\n", "<p>a &#123;{% w %}}\n\nb {{%/* h */%}}</p>", Options{Profile: "minimal"}},
		"minimal list":    {"- a\n  ```\n  {{% w %}}\n  ```\n", "<p>&#123;{% w %}}</p>", Options{Profile: "minimal"}},
		"minimal raw":     {"```\n{{% w %}}\n```\n", "<p>&#123;{% w %}}</p>", Options{Profile: "minimal", RawHTML: true}},
		"minimal symbol":  {"```\n{{% n %}}\n```\n\n:n:\n", "<p>&#123;{% n %}}</p>", Options{Profile: "minimal", Symbols: map[string]string{"n": "{{% n %}}"}}},
		"minimal span":    {"`{{%/* a` `{{% w %}}`\n", "<code>&#123;{%/* a</code> <code>&#123;{% w %}}</code>", Options{Profile: "minimal"}},
		"comment diagram": {"``` mermaid\nA {{% w %}}\n```\n", "<p>A &#123;{% w %}}</p>", Options{Extensions: true, Profile: "comment"}},
		"comment raw":     {"```=html\n<b>{{% w %}}</b>\n```\n", "&#123;{% w %}}", Options{Profile: "comment", RawHTML: true}},
		"comment title":   {"[x](https://example.org \"{{% w %}}\")\n", `title="{{% w %}}"`, Options{Profile: "comment"}},
		"chart table":     {"{chart=bar}\n|= `{{< b >}}` |= B |\n| `{{% w %}}` | 1 |\n| `{{%/* h */%}}` | 2 |\n", `"labels":["\u007b{% w %}}","{{%/* h */%}}"]`, Options{Extensions: true}},
		"chart angle":     {"{chart=bar}\n|= A |= `{{< b >}}` |\n| a | 1 |\n", `"label":"\u007b{< b >}}"`, Options{Extensions: true}},
		"chart fence":     {"``` chart\n{\"a\":\"{{% w %}} {{< b >}}\"}\n```\n", `{"a":"\u007b{% w %}} \u007b{< b >}}"}`, Options{Extensions: true}},
		"chart article":   {"``` vega-lite\n{\"a\":\"{{< b >}}\"}\n```\n", `{"a":"\u007b{< b >}}"}`, Options{Extensions: true, Profile: "article"}},
		"chart data call": {"``` chart\n{\"a\":{{< b >}},\"t\":\"{{< param \"t\" >}}\"}\n```\n", `{"a":{{< b >}},"t":"{{< param "t" >}}"}`, Options{Extensions: true}},
		"chart caption":   {"{chart=bar}\n|= A |= B |\n| a | 1 |\n^ cap `{{% w %}}` `{{< b >}}`\n", `aria-label="cap &#123;{% w %}} {{&lt; b`, Options{Extensions: true}},
		"author label":    {"[a]{role=\"img\" aria-label=\"{{% w %}}\"}\n", `aria-label="{{% w %}}"`, Options{Extensions: true}},
		"chart split":     {"{chart=bar}\n|= A |= B |\n| `{{%/* a` | 1 |\n| `*/%}}` | 2 |\n", `"labels":["\u007b{%/* a","*/%}}"]`, Options{Extensions: true}},
		"chart pre label": {"{chart=bar}\n|= A |= B |\n| `<pre>` | 1 |\n\n``` chart\n{\"data\": {{% v %}}}\n```\n\n```\n{{% w %}}\n```\n", `{"data": {{% v %}}}`, Options{Extensions: true}},
		"after pre label": {"{chart=bar}\n|= A |= B |\n| `<pre>` | 1 |\n\n```\n{{% w %}}\n```\n", "<code>&#123;{% w %}}", Options{Extensions: true}},
		"chart and other": {":w:\n\n``` chart\n{\"t\":\"{{< t >}}\"}\n```\n", `{"t":"{{< t >}}"}`, Options{Extensions: true, Symbols: map[string]string{"w": "<b>{{% w %}}</b>"}}},
		"chart and angle": {":w:\n\n``` chart\n{\"t\":\"{{% t %}}\"}\n```\n", `{"t":"{{% t %}}"}`, Options{Extensions: true, Symbols: map[string]string{"w": "<b>{{< w >}}</b>"}}},
		"code and angle":  {":w: `{{% t %}}`\n", "<code>&#123;{% t %}}</code>", Options{Symbols: map[string]string{"w": "<b>{{< w >}}</b>"}}},
		"symbol script":   {":w:\n", `<script type="application/json">{{< w >}}</script>`, Options{Symbols: map[string]string{"w": `<script type="application/json">{{< w >}}</script>`}}},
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

func TestEscapeCode_OpenEscapesAreLinear(t *testing.T) {
	code := strings.Repeat("{{%/*", 200_000)
	if got := escapeCode(code); strings.Count(got, "&#123;{%/*") != 200_000 {
		t.Error("not every opener is escaped")
	}
}
