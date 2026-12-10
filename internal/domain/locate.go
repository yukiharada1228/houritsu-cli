package domain

import (
	"strings"
	"unicode/utf8"
)

// NodeAtLine returns the node that contains the 1-based body line: the
// innermost article, deleted-range or appended-table node when the line is
// inside one, otherwise the closest enclosing heading (章, 附則, ...). ok is
// false for lines before the first heading or outside the body.
func (s *Structure) NodeAtLine(line int) (Node, bool) {
	off, ok := lineOffset(s.body, line)
	if !ok {
		return Node{}, false
	}
	var best *Node
	for i := range s.Nodes {
		n := &s.Nodes[i]
		if n.start > off {
			break
		}
		if off >= n.end {
			continue
		}
		if best == nil || isLeaf(n.Kind) || !isLeaf(best.Kind) {
			best = n
		}
	}
	if best == nil {
		return Node{}, false
	}
	return *best, true
}

func lineOffset(body string, line int) (int, bool) {
	if line < 1 {
		return 0, false
	}
	off := 0
	for l := 1; l < line; l++ {
		i := strings.IndexByte(body[off:], '\n')
		if i < 0 {
			return 0, false
		}
		off += i + 1
	}
	if off >= len(body) && line > 1 {
		return 0, false
	}
	return off, true
}

// LineOfOccurrence returns the 1-based body line of the nth (0-based) line
// equal to text, or 0 when there are fewer occurrences. Full-text search
// reports lines of the whole file (frontmatter included); matching on the
// text keeps the mapping independent of how the frontmatter is stripped.
func LineOfOccurrence(body, text string, nth int) int {
	line := 0
	for len(body) > 0 {
		line++
		l := body
		if i := strings.IndexByte(body, '\n'); i >= 0 {
			l, body = body[:i], body[i+1:]
		} else {
			body = ""
		}
		if l == text {
			if nth == 0 {
				return line
			}
			nth--
		}
	}
	return 0
}

// MaxSnippetRunes bounds one snippet of SentenceWindow.
const MaxSnippetRunes = 200

// SentenceWindow returns the sentence (delimited by a 。 outside brackets) of line that
// contains the byte range [start, end) together with one sentence before
// and after it (DESIGN.md 4.7: 一致行の前後 1 文). A start outside the
// line selects its beginning. The result is at most MaxSnippetRunes runes;
// cut ends are marked with "…".
func SentenceWindow(line string, start, end int) string {
	if start < 0 || start > len(line) {
		start, end = 0, 0
	}
	if end < start || end > len(line) {
		end = start
	}
	// Sentence boundaries: byte offsets just after each 。 that is not
	// inside brackets (「…という。」 or （…に限る。以下…。） do not end
	// the sentence).
	bounds := []int{0}
	depth := 0
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		i += n
		switch r {
		case '（', '「', '『', '(':
			depth++
		case '）', '」', '』', ')':
			depth = max(depth-1, 0)
		case '。':
			if depth == 0 && i < len(line) {
				bounds = append(bounds, i)
			}
		}
	}
	bounds = append(bounds, len(line))
	nsent := len(bounds) - 1
	k := 0 // sentence containing start
	for k+1 < nsent && bounds[k+1] <= start {
		k++
	}
	e := k // sentence containing end-1
	for e+1 < nsent && bounds[e+1] < end {
		e++
	}
	from := bounds[max(k-1, 0)]
	to := bounds[min(e+2, nsent)]
	out := strings.TrimSpace(line[from:to])
	if utf8.RuneCountInString(out) <= MaxSnippetRunes {
		return out
	}
	// Too long: keep a window around the match.
	rs := []rune(out)
	pos := utf8.RuneCountInString(strings.TrimSpace(line[from:start]))
	lo := max(pos-MaxSnippetRunes/2, 0)
	hi := min(lo+MaxSnippetRunes, len(rs))
	lo = max(hi-MaxSnippetRunes, 0)
	s := string(rs[lo:hi])
	if lo > 0 {
		s = "…" + s
	}
	if hi < len(rs) {
		s += "…"
	}
	return s
}

// FullWidthASCII converts printable ASCII to its full-width form (and the
// space to the ideographic space), the way statute text writes Latin
// letters and digits (ＰＦＩ, ２). Other runes are kept.
func FullWidthASCII(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '\u3000'
		case r > ' ' && r <= '~':
			return r + 0xFEE0
		}
		return r
	}, s)
}
