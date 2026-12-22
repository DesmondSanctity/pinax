package extractor

import "testing"

func TestPlainText(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"card":       {"> [card] [Send API](https://x.dev/send.md)\n>\n> Send email.", "Send API\n\nSend email."},
		"callout":    {"> [!NOTE]\n> See the [guide](/g).", "See the guide."},
		"image":      {"![Diagram](/a.png) below", "Diagram below"},
		"zero width": {"Error handling\u200b", "Error handling"},
		"code": {
			"Run:\n\n```sh\n> a[0](b)\n```\n\ndone",
			"Run:\n\n> a[0](b)\n\ndone",
		},
		"plain brackets": {"Use arr[card] and a > b", "Use arr[card] and a > b"},
	} {
		if got := PlainText(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
