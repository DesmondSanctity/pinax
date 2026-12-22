package extractor

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// React streams late content (Suspense boundaries, used heavily by the
// Next.js App Router) as hidden segments at the end of the document, plus
// inline scripts that move each one into place:
//
//	<main><!--$?--><template id="B:0"></template>Loading…<!--/$--></main>
//	<div hidden id="S:0"><h1>Real page</h1></div>
//	<script>$RC("B:0","S:0")</script>
//
// Without that move <main> looks empty even though the full text is present.
//
// streamBoundaryRe matches $RC(boundary, segment) and $RR(boundary, segment,
// styles), which replace a boundary's fallback with the segment.
// streamSegmentRe matches $RS(segment, placeholder), which fills a placeholder
// inside another segment.
var (
	streamBoundaryRe = regexp.MustCompile(`\$R[CR]\("([^"]+)","([^"]+)"`)
	streamSegmentRe  = regexp.MustCompile(`\$RS\("([^"]+)","([^"]+)"`)
)

// stitchStreamed applies React's streaming instructions to doc in place, so
// the tree matches what a browser would show. It must run before stripNoise,
// which removes the <template> and <script> elements it relies on.
func stitchStreamed(doc *html.Node) {
	byID := map[string]*html.Node{}
	var scripts strings.Builder
	var index func(*html.Node)
	index = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "script" {
				scripts.WriteString(textOf(n))
				scripts.WriteByte('\n')
			}
			if id := attrValue(n, "id"); id != "" {
				if _, dup := byID[id]; !dup {
					byID[id] = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			index(c)
		}
	}
	index(doc)

	js := scripts.String()
	for _, m := range streamSegmentRe.FindAllStringSubmatch(js, -1) {
		moveSegment(byID[m[2]], byID[m[1]], false)
	}
	for _, m := range streamBoundaryRe.FindAllStringSubmatch(js, -1) {
		moveSegment(byID[m[1]], byID[m[2]], true)
	}
}

// moveSegment replaces the slot <template> with segment's children. When
// boundary is true, the fallback following the slot is dropped as well. Malformed input, such as
// a segment containing its own slot, is left untouched.
func moveSegment(slot, segment *html.Node, boundary bool) {
	if slot == nil || segment == nil || slot.Data != "template" || slot.Parent == nil {
		return
	}
	for p := slot; p != nil; p = p.Parent {
		if p == segment {
			return
		}
	}
	if boundary {
		removeFallback(slot)
	}
	parent := slot.Parent
	for c := segment.FirstChild; c != nil; c = segment.FirstChild {
		segment.RemoveChild(c)
		parent.InsertBefore(c, slot)
	}
	parent.RemoveChild(slot)
	if segment.Parent != nil {
		segment.Parent.RemoveChild(segment)
	}
}

// removeFallback deletes the siblings between slot and the <!--/$--> comment
// closing its boundary, honouring nested boundaries. Nothing is removed when
// the closing marker is missing.
func removeFallback(slot *html.Node) {
	var fallback []*html.Node
	depth := 0
	for n := slot.NextSibling; n != nil; n = n.NextSibling {
		if n.Type == html.CommentNode {
			switch n.Data {
			case "$", "$?", "$!", "$~":
				depth++
			case "/$":
				if depth == 0 {
					for _, f := range fallback {
						f.Parent.RemoveChild(f)
					}
					return
				}
				depth--
			}
		}
		fallback = append(fallback, n)
	}
}

func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
