package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// NodeKind classifies a heading of a law body (DESIGN.md 4.4).
type NodeKind string

const (
	KindTitle        NodeKind = "title"
	KindHen          NodeKind = "hen"   // 編
	KindSho          NodeKind = "sho"   // 章
	KindSetsu        NodeKind = "setsu" // 節
	KindKan          NodeKind = "kan"   // 款
	KindMoku         NodeKind = "moku"  // 目
	KindArticle      NodeKind = "article"
	KindArticleRange NodeKind = "article_range" // 第七条から第二十条まで / 第二条及び第三条
	KindSuppl        NodeKind = "suppl"         // 附則
	KindAppendix     NodeKind = "appendix"      // 別表, 附則別表
	KindOther        NodeKind = "other"
)

// Node is one heading of a law body and the text range it covers.
type Node struct {
	Kind    NodeKind
	Level   int    // number of '#'
	Heading string // heading text without the '#' marks
	Caption string // 見出し語 of an article, without parentheses
	Ref     ArticleRef
	// Covered lists the articles of a range-deletion heading as [from, to]
	// pairs; a 及び list yields one pair per article.
	Covered [][2]ArticleRef
	// Suppl is the heading of the enclosing 附則 ("" in 本則). For a
	// KindSuppl node it is its own heading.
	Suppl string
	Line  int // 1-based line number in the body
	start int
	end   int
}

// InSuppl reports whether the node belongs to a 附則.
func (n Node) InSuppl() bool { return n.Suppl != "" }

// Structure is the heading tree of one law body. It is built by
// ParseStructure and never touches I/O.
type Structure struct {
	body  string
	Nodes []Node
}

const kanjiNum = `[〇一二三四五六七八九十百千]+`

var (
	reHeading      = regexp.MustCompile(`^(#+)[ 　]+(.*?)[ 　]*$`)
	reArtLabel     = regexp.MustCompile(`^第(` + kanjiNum + `)条((?:の` + kanjiNum + `)*)`)
	reCaption      = regexp.MustCompile(`^[ 　]*（(.*)）$`)
	reDivision     = regexp.MustCompile(`^第` + kanjiNum + `([編章節款目])`)
	reAppendixHead = regexp.MustCompile(`^(?:附則)?別表(?:第(` + kanjiNum + `))?`)
	reRangeSep     = regexp.MustCompile(`^(から|及び|、)`)
)

// ParseStructure classifies every heading line (^#+ ) of body.
func ParseStructure(body string) *Structure {
	s := &Structure{body: body}
	offset := 0
	suppl, supplLevel := "", 0
	line := 0
	for offset < len(body) {
		line++
		nl := strings.IndexByte(body[offset:], '\n')
		var l string
		next := len(body)
		if nl >= 0 {
			l = body[offset : offset+nl]
			next = offset + nl + 1
		} else {
			l = body[offset:]
		}
		if m := reHeading.FindStringSubmatch(l); m != nil {
			n := classify(len(m[1]), m[2], len(s.Nodes) == 0)
			n.Line, n.start = line, offset
			if n.Kind == KindSuppl {
				suppl, supplLevel = n.Heading, n.Level
			} else if suppl != "" && n.Level <= supplLevel {
				suppl = ""
			}
			n.Suppl = suppl
			s.Nodes = append(s.Nodes, n)
		}
		offset = next
	}
	for i := range s.Nodes {
		n := &s.Nodes[i]
		n.end = len(body)
		for j := i + 1; j < len(s.Nodes); j++ {
			o := s.Nodes[j]
			if o.Level <= n.Level || (isLeaf(n.Kind) && o.Kind != KindOther) {
				n.end = o.start
				break
			}
		}
	}
	return s
}

func isLeaf(k NodeKind) bool { return k == KindArticle || k == KindArticleRange || k == KindAppendix }

func compact(s string) string {
	return strings.NewReplacer(" ", "", "　", "").Replace(s)
}

func classify(level int, heading string, first bool) Node {
	n := Node{Kind: KindOther, Level: level, Heading: heading}
	c := compact(heading)
	switch {
	case first && level == 1:
		n.Kind = KindTitle
	case strings.HasPrefix(c, "附則") && !strings.HasPrefix(c, "附則別表") && !strings.HasPrefix(c, "附則様式") && !strings.HasPrefix(c, "附則別記"):
		n.Kind = KindSuppl
	case reAppendixHead.MatchString(c):
		n.Kind = KindAppendix
		n.Ref = ArticleRef{Scope: ScopeAppendix}
		if m := reAppendixHead.FindStringSubmatch(c); m[1] != "" {
			n.Ref.Number, _ = KanjiToInt(m[1])
		}
	case reArtLabel.MatchString(heading):
		classifyArticle(&n, heading)
	case reDivision.MatchString(c):
		switch reDivision.FindStringSubmatch(c)[1] {
		case "編":
			n.Kind = KindHen
		case "章":
			n.Kind = KindSho
		case "節":
			n.Kind = KindSetsu
		case "款":
			n.Kind = KindKan
		case "目":
			n.Kind = KindMoku
		}
	}
	return n
}

// labelRef converts a matched 第N条の… label to an ArticleRef.
func labelRef(m []string) (ArticleRef, bool) {
	num, err := KanjiToInt(m[1])
	if err != nil || num == 0 {
		return ArticleRef{}, false
	}
	r := ArticleRef{Number: num}
	for _, b := range strings.Split(m[2], "の")[1:] {
		v, err := KanjiToInt(b)
		if err != nil {
			return ArticleRef{}, false
		}
		r.Branches = append(r.Branches, v)
	}
	return r, true
}

func classifyArticle(n *Node, heading string) {
	m := reArtLabel.FindStringSubmatch(heading)
	first, ok := labelRef(m)
	if !ok {
		return
	}
	rest := heading[len(m[0]):]
	if rest == "" {
		n.Kind, n.Ref = KindArticle, first
		return
	}
	if cm := reCaption.FindStringSubmatch(rest); cm != nil {
		n.Kind, n.Ref, n.Caption = KindArticle, first, cm[1]
		return
	}
	// range or list: 第七条から第二十条まで, 第二条及び第三条, 第二条、第三条及び第四条
	refs := []ArticleRef{first}
	seps := []string{}
	for {
		sm := reRangeSep.FindString(rest)
		if sm == "" {
			break
		}
		rest = rest[len(sm):]
		am := reArtLabel.FindStringSubmatch(rest)
		if am == nil {
			return
		}
		r, ok := labelRef(am)
		if !ok {
			return
		}
		refs = append(refs, r)
		seps = append(seps, sm)
		rest = rest[len(am[0]):]
	}
	rest = strings.TrimPrefix(rest, "まで")
	if len(seps) == 0 || (rest != "" && reCaption.FindStringSubmatch(rest) == nil) {
		return
	}
	n.Kind, n.Ref = KindArticleRange, first
	for i, sep := range seps {
		if sep == "から" {
			n.Covered = append(n.Covered, [2]ArticleRef{refs[i], refs[i+1]})
		} else {
			n.Covered = append(n.Covered, [2]ArticleRef{refs[i], refs[i]}, [2]ArticleRef{refs[i+1], refs[i+1]})
		}
	}
}

// CompareRefs orders article numbers: 16 < 16の2 < 16の2の1 < 16の3 < 17.
func CompareRefs(a, b ArticleRef) int {
	if a.Number != b.Number {
		return cmpInt(a.Number, b.Number)
	}
	for i := 0; i < len(a.Branches) && i < len(b.Branches); i++ {
		if a.Branches[i] != b.Branches[i] {
			return cmpInt(a.Branches[i], b.Branches[i])
		}
	}
	return cmpInt(len(a.Branches), len(b.Branches))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Covers reports whether a range-deletion node includes ref.
func (n Node) Covers(ref ArticleRef) bool {
	for _, c := range n.Covered {
		if CompareRefs(c[0], ref) <= 0 && CompareRefs(ref, c[1]) <= 0 {
			return true
		}
	}
	return false
}

// Text returns the body text covered by the node, heading line included.
func (s *Structure) Text(n Node) string {
	return strings.TrimRight(s.body[n.start:n.end], "\n")
}

// Article is the result of extracting one article or appended table.
type Article struct {
	Ref     ArticleRef // as requested (paragraph/item kept)
	Suppl   string     // 附則 heading, "" for 本則
	Heading string
	Caption string
	Text    string
}

// IsOriginalSuppl reports whether a 附則 heading is the original 附則
// (no amending-law parenthetical).
func IsOriginalSuppl(heading string) bool {
	c := compact(heading)
	return c == "附則" || c == "附則抄"
}

// FindArticle extracts ref (DESIGN.md 3.2, 4.4). supplQuery, when not
// empty, selects 附則 headings by MatchSuppl and implies 附則 scope.
// Paragraph and item narrowing is applied when ref has them.
func (s *Structure) FindArticle(ref ArticleRef, supplQuery string) (Article, error) {
	if supplQuery != "" && ref.Scope == ScopeMain {
		ref.Scope = ScopeSuppl
	}
	var hit *Node
	switch ref.Scope {
	case ScopeAppendix:
		for i := range s.Nodes {
			n := &s.Nodes[i]
			if n.Kind == KindAppendix && !n.InSuppl() && !strings.HasPrefix(compact(n.Heading), "附則") && n.Ref.Number == ref.Number {
				hit = n
				break
			}
		}
	case ScopeMain:
		for i := range s.Nodes {
			n := &s.Nodes[i]
			if n.Kind == KindArticle && !n.InSuppl() && n.Ref.SameArticle(withScope(ref, ScopeMain)) {
				hit = n
				break
			}
		}
	case ScopeSuppl:
		var err error
		if hit, err = s.findSuppl(ref, supplQuery); err != nil {
			return Article{}, err
		}
	}
	if hit == nil {
		return Article{}, s.notFound(ref, supplQuery)
	}
	text := s.Text(*hit)
	if ref.Paragraph > 0 || ref.Item > 0 {
		t, ok := SelectParagraph(text, ref.Paragraph, ref.Item)
		if !ok {
			return Article{}, &ArticleNotFoundError{Ref: ref}
		}
		text = t
	}
	return Article{Ref: ref, Suppl: hit.Suppl, Heading: hit.Heading, Caption: hit.Caption, Text: text}, nil
}

func withScope(r ArticleRef, sc ArticleScope) ArticleRef {
	r.Scope = sc
	return r
}

func (s *Structure) findSuppl(ref ArticleRef, supplQuery string) (*Node, error) {
	main := withScope(ref, ScopeMain)
	var hits []*Node
	var original *Node
	for i := range s.Nodes {
		n := &s.Nodes[i]
		if n.Kind != KindArticle || !n.InSuppl() || !n.Ref.SameArticle(main) {
			continue
		}
		if supplQuery != "" && !MatchSuppl(n.Suppl, supplQuery) {
			continue
		}
		if len(hits) > 0 && hits[len(hits)-1].Suppl == n.Suppl {
			continue // same 附則, keep the first
		}
		hits = append(hits, n)
		if original == nil && IsOriginalSuppl(n.Suppl) {
			original = n
		}
	}
	switch {
	case len(hits) == 0:
		return nil, nil
	case len(hits) == 1:
		return hits[0], nil
	case supplQuery == "" && original != nil:
		return original, nil
	}
	cands := make([]string, 0, len(hits))
	for _, h := range hits {
		cands = append(cands, h.Suppl)
	}
	return nil, &AmbiguousArticleError{Ref: ref, Candidates: cands}
}

func (s *Structure) notFound(ref ArticleRef, supplQuery string) error {
	e := &ArticleNotFoundError{Ref: ref}
	if ref.Scope == ScopeAppendix {
		for _, n := range s.Nodes {
			if n.Kind == KindAppendix && !n.InSuppl() && !strings.HasPrefix(compact(n.Heading), "附則") {
				e.Nearby = append(e.Nearby, compact(n.Heading))
			}
		}
		e.Nearby = limitStrings(e.Nearby, 5)
		return e
	}
	main := withScope(ref, ScopeMain)
	inScope := func(n Node) bool {
		if ref.Scope == ScopeMain {
			return !n.InSuppl()
		}
		return n.InSuppl() && (supplQuery == "" || MatchSuppl(n.Suppl, supplQuery))
	}
	var prev, next string
	for _, n := range s.Nodes {
		if !inScope(n) {
			continue
		}
		if n.Kind == KindArticleRange && n.Covers(main) && e.DeletedRange == "" {
			e.DeletedRange = n.Heading
		}
		if n.Kind != KindArticle {
			continue
		}
		switch c := CompareRefs(n.Ref, main); {
		case c < 0:
			prev = n.Ref.Label()
		case c > 0 && next == "":
			next = n.Ref.Label()
		}
	}
	for _, x := range []string{prev, next} {
		if x != "" {
			e.Nearby = append(e.Nearby, x)
		}
	}
	return e
}

func limitStrings(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ArticlesBetween lists the 本則 articles from..to (inclusive) in document order.
func (s *Structure) ArticlesBetween(from, to ArticleRef) []ArticleRef {
	var out []ArticleRef
	for _, n := range s.Nodes {
		if n.Kind == KindArticle && !n.InSuppl() &&
			CompareRefs(from, n.Ref) <= 0 && CompareRefs(n.Ref, to) <= 0 {
			out = append(out, n.Ref)
		}
	}
	return out
}

// TOCEntry is one line of a table of contents.
type TOCEntry struct {
	Kind    NodeKind
	Level   int
	Heading string
}

// TOC lists the headings of the body (DESIGN.md 4.3). Articles inside a
// 附則 are omitted: the 附則 headings themselves are listed as they are.
// maxLevel > 0 keeps only headings with at most that many '#'. The title
// line is omitted.
func (s *Structure) TOC(maxLevel int) []TOCEntry {
	var out []TOCEntry
	for _, n := range s.Nodes {
		if n.Kind == KindTitle || (n.InSuppl() && n.Kind != KindSuppl) {
			continue
		}
		if maxLevel > 0 && n.Level > maxLevel {
			continue
		}
		out = append(out, TOCEntry{Kind: n.Kind, Level: n.Level, Heading: n.Heading})
	}
	return out
}

var (
	reParagraph = regexp.MustCompile(`^([０-９]+)[ 　]`)
	reItem      = regexp.MustCompile(`^- (` + kanjiNum + `)[ 　]`)
)

func fullWidthInt(s string) int {
	var b strings.Builder
	for _, r := range s {
		if r >= '０' && r <= '９' {
			b.WriteRune('0' + (r - '０'))
		}
	}
	n, _ := strconv.Atoi(b.String())
	return n
}

// SelectParagraph narrows an article text (heading line first) to a
// paragraph (項) and optionally an item (号). Paragraph 1 has no number;
// later paragraphs start with a full-width number. Items are "- 一 " lines.
// para == 0 with item > 0 means the first paragraph.
func SelectParagraph(text string, para, item int) (string, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return "", false
	}
	head, body := lines[0], lines[1:]
	if para == 0 {
		para = 1
	}
	start, end := -1, len(body)
	if para == 1 {
		start = 0
	}
	for i, l := range body {
		m := reParagraph.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		v := fullWidthInt(m[1])
		if start < 0 && v == para {
			start = i
			continue
		}
		if start >= 0 && v > para {
			end = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	sel := body[start:end]
	if item > 0 {
		is, ie := -1, len(sel)
		for i, l := range sel {
			m := reItem.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			v, err := KanjiToInt(m[1])
			if err != nil {
				continue
			}
			if is < 0 && v == item {
				is = i
				continue
			}
			if is >= 0 {
				ie = i
				break
			}
		}
		if is < 0 {
			return "", false
		}
		sel = sel[is:ie]
	}
	return head + "\n\n" + strings.Trim(strings.Join(sel, "\n"), "\n"), true
}

// ArticlesWithCaption returns the 本則 articles whose 見出し (caption) is
// caption, in document order. Used to suggest where a renumbered article
// went; it is a hint, not a tracking of the move.
func (s *Structure) ArticlesWithCaption(caption string) []ArticleRef {
	if caption == "" {
		return nil
	}
	var out []ArticleRef
	for _, n := range s.Nodes {
		if n.Kind == KindArticle && !n.InSuppl() && n.Caption == caption {
			out = append(out, n.Ref)
		}
	}
	return out
}

// HeadingChangeNote describes an article whose caption differs between two
// versions, which usually means the number now names a different article
// (繰り下げ). older/newer are the two versions' structures; either may be
// nil. It returns "" when the captions are equal or one is missing.
func HeadingChangeNote(ref ArticleRef, oldCaption, newCaption string, older, newer *Structure) string {
	if oldCaption == "" || newCaption == "" || oldCaption == newCaption {
		return ""
	}
	label := ref.String()
	note := fmt.Sprintf("見出しが変わっている（旧 %s（%s）→ 新 %s（%s））。条番号の移動の可能性がある", label, oldCaption, label, newCaption)
	var hints []string
	if newer != nil {
		for _, r := range newer.ArticlesWithCaption(oldCaption) {
			if !r.SameArticle(ref) {
				hints = append(hints, fmt.Sprintf("旧%s（%s）は新しい版では%s", label, oldCaption, r.String()))
			}
		}
	}
	if older != nil {
		for _, r := range older.ArticlesWithCaption(newCaption) {
			if !r.SameArticle(ref) {
				hints = append(hints, fmt.Sprintf("新%s（%s）は古い版では%s", label, newCaption, r.String()))
			}
		}
	}
	if len(hints) > 0 {
		note += "。候補（見出しの一致による推定）: " + strings.Join(hints, "、")
	}
	return note
}
