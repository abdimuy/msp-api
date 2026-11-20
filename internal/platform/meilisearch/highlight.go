package meilisearch

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// HighlightPreTag opens a highlighted match (U+E000, private use area so
	// it cannot collide with indexed text once StripHighlightTags is applied).
	HighlightPreTag = "\ue000"
	// HighlightPostTag closes a highlighted match (U+E001).
	HighlightPostTag = "\ue001"
	// DefaultCropMarker is the ellipsis Meilisearch puts at cropped edges.
	DefaultCropMarker = "…"
)

// Segment is a run of text from a formatted Meilisearch value. Match is true
// when the run was highlighted by the engine.
type Segment struct {
	Text  string
	Match bool
}

// ParseHighlighted splits a _formatted value on the highlight markers.
// cropped is true when cropMarker appears at the start or end of the value
// (the marker stays inside its non-matching segment). Empty segments are never
// produced, unbalanced markers are ignored without panicking, and everything
// else (HTML, entities, quotes) is returned literally.
func ParseHighlighted(formatted, cropMarker string) ([]Segment, bool) {
	var segs []Segment
	cropped := false
	if cropMarker != "" {
		cropped = strings.HasPrefix(formatted, cropMarker) || strings.HasSuffix(formatted, cropMarker)
	}

	add := func(text string, match bool) {
		if text == "" {
			return
		}
		if n := len(segs); n > 0 && segs[n-1].Match == match {
			segs[n-1].Text += text
			return
		}
		segs = append(segs, Segment{Text: text, Match: match})
	}

	rest := formatted
	for rest != "" {
		start := strings.Index(rest, HighlightPreTag)
		if start < 0 {
			add(strings.ReplaceAll(rest, HighlightPostTag, ""), false)
			break
		}
		add(strings.ReplaceAll(rest[:start], HighlightPostTag, ""), false)
		rest = rest[start+len(HighlightPreTag):]
		end := strings.Index(rest, HighlightPostTag)
		if end < 0 {
			// Unclosed opener: ignore the marker, keep the text.
			add(rest, false)
			break
		}
		add(strings.ReplaceAll(rest[:end], HighlightPreTag, ""), true)
		rest = rest[end+len(HighlightPostTag):]
	}
	return segs, cropped
}

// StripHighlightTags removes the highlight markers from s. Apply it to every
// text before indexing so user data can never forge a highlight.
func StripHighlightTags(s string) string {
	if !strings.ContainsAny(s, HighlightPreTag+HighlightPostTag) {
		return s
	}
	s = strings.ReplaceAll(s, HighlightPreTag, "")
	return strings.ReplaceAll(s, HighlightPostTag, "")
}

// ApproxMatch describes the first approximate hit: what the user typed and
// what the engine found instead.
type ApproxMatch struct {
	Typed string
	Found string
}

// ClassifyApprox decides whether the highlighted words are exact (equal to a
// typed word or starting with it, after NFD/accent/case folding) or
// approximate (typo match). first is the first approximate word, with Typed as
// typed and Found as it appears in the text.
func ClassifyApprox(query string, segs []Segment) (bool, ApproxMatch) {
	typedRaw := strings.Fields(query)
	if len(typedRaw) == 0 {
		return false, ApproxMatch{}
	}
	typedNorm := make([]string, len(typedRaw))
	for i, w := range typedRaw {
		typedNorm[i] = normalizeWord(w)
	}

	for _, s := range segs {
		if !s.Match {
			continue
		}
		for _, found := range strings.Fields(s.Text) {
			fn := normalizeWord(found)
			if isExact(fn, typedNorm) {
				continue
			}
			return true, ApproxMatch{Typed: typedRaw[closest(fn, typedNorm)], Found: found}
		}
	}
	return false, ApproxMatch{}
}

func isExact(found string, typed []string) bool {
	for _, t := range typed {
		if found == t || strings.HasPrefix(found, t) {
			return true
		}
	}
	return false
}

func closest(found string, typed []string) int {
	best, bestDist := 0, -1
	for i, t := range typed {
		d := levenshtein(found, t)
		if bestDist < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

func normalizeWord(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		_, _ = b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
