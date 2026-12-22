package extractor_test

import (
	"strings"
	"testing"

	"pinax/internal/extractor"
)

func extract(t *testing.T, body string) string {
	t.Helper()
	out, err := extractor.FromHTML("https://e.com/p", "<html><body>"+body+"</body></html>")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Real-world bug from docs.mono.co: the page text is in the HTML, but in a
// hidden segment after an empty <main>, so extraction returned only the title.
func TestFromHTML_StreamedSuspenseContent(t *testing.T) {
	out := extract(t, `<main><!--$?--><template id="B:0"></template><p>Loading skeleton</p><!--/$--><p>After</p></main>
		<div hidden id="S:0"><h1>Webhooks</h1><p>Webhooks communicate updates.</p></div>
		<script>$RC=function(b,c){};$RC("B:0","S:0")</script>`)
	if strings.Count(out, "Webhooks communicate updates.") != 1 {
		t.Errorf("streamed content should appear exactly once: %s", out)
	}
	if strings.Contains(out, "Loading skeleton") {
		t.Errorf("fallback should be replaced: %s", out)
	}
	if strings.Index(out, "communicate") > strings.Index(out, "After") {
		t.Errorf("streamed content should land at its slot: %s", out)
	}
}

// Boundary and segment numbers are independent, so ids must be paired using
// the script rather than by matching suffixes.
func TestFromHTML_StreamedMismatchedAndNestedIDs(t *testing.T) {
	out := extract(t, `<main>
		<section><!--$?--><template id="B:0"></template>wait<!--/$--></section>
		<section><!--$?--><template id="B:1"></template>wait<!--/$--></section></main>
		<div hidden id="S:1"><p>first</p><template id="P:3"></template></div>
		<div hidden id="S:0"><p>second</p></div>
		<div hidden id="S:3"><p>nested</p></div>
		<script>$RS("S:3","P:3");$RC("B:0","S:1")</script><script>$RR("B:1","S:0",[])</script>`)
	a, b, c := strings.Index(out, "first"), strings.Index(out, "nested"), strings.Index(out, "second")
	if a < 0 || a >= b || b >= c {
		t.Errorf("want first < nested < second, got %d %d %d: %s", a, b, c, out)
	}
	if strings.Contains(out, "wait") {
		t.Errorf("fallbacks should be removed: %s", out)
	}
}

func TestFromHTML_StreamedMalformedIsSafe(t *testing.T) {
	for name, body := range map[string]string{
		"missing segment": `<main><template id="B:0"></template><p>keep</p></main><script>$RC("B:0","S:0")</script>`,
		"slot in segment": `<main><p>keep</p></main><div hidden id="S:0"><template id="B:0"></template></div><script>$RC("B:0","S:0")</script>`,
		"no end marker":   `<main><template id="B:0"></template><p>keep</p></main><div hidden id="S:0"><p>x</p></div><script>$RC("B:0","S:0")</script>`,
		"repeated call":   `<main><template id="B:0"></template><p>keep</p></main><div hidden id="S:0"><p>x</p></div><script>$RC("B:0","S:0");$RC("B:0","S:0")</script>`,
	} {
		if out := extract(t, body); !strings.Contains(out, "keep") {
			t.Errorf("%s: lost existing content: %s", name, out)
		}
	}
}
