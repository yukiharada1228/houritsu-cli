package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ErrInvalidArticleRef is returned when an <ARTICLE> argument cannot be parsed.
var ErrInvalidArticleRef = errors.New("invalid article reference")

// ArticleScope tells which part of a law an ArticleRef points into.
type ArticleScope int

const (
	ScopeMain     ArticleScope = iota // 本則
	ScopeSuppl                        // 附則
	ScopeAppendix                     // 別表
)

func (s ArticleScope) String() string {
	switch s {
	case ScopeSuppl:
		return "suppl"
	case ScopeAppendix:
		return "appendix"
	default:
		return "main"
	}
}

// ArticleRef identifies an article (条), optionally narrowed to a paragraph (項)
// and item (号), or an appended table (別表).
//
// Number is the article number (or the table number; 0 means an unnumbered 別表).
// Branches holds the の-suffixes: 第十六条の二の三 → Number 16, Branches [2 3].
// Paragraph and Item are 0 when not specified.
type ArticleRef struct {
	Scope     ArticleScope
	Number    int
	Branches  []int
	Paragraph int
	Item      int
}

// Label renders the heading label used in the statute text, e.g. 第十六条の二, 別表第一.
func (r ArticleRef) Label() string {
	if r.Scope == ScopeAppendix {
		if r.Number == 0 {
			return "別表"
		}
		return "別表第" + mustKanji(r.Number)
	}
	var b strings.Builder
	b.WriteString("第")
	b.WriteString(mustKanji(r.Number))
	b.WriteString("条")
	for _, br := range r.Branches {
		b.WriteString("の")
		b.WriteString(mustKanji(br))
	}
	return b.String()
}

// String renders a human-readable description including scope, paragraph and item.
func (r ArticleRef) String() string {
	s := r.Label()
	if r.Scope == ScopeSuppl {
		s = "附則" + s
	}
	if r.Paragraph > 0 {
		s += "第" + mustKanji(r.Paragraph) + "項"
	}
	if r.Item > 0 {
		s += "第" + mustKanji(r.Item) + "号"
	}
	return s
}

// SameArticle reports whether a and b point to the same article/table,
// ignoring paragraph and item.
func (r ArticleRef) SameArticle(o ArticleRef) bool {
	if r.Scope != o.Scope || r.Number != o.Number || len(r.Branches) != len(o.Branches) {
		return false
	}
	for i := range r.Branches {
		if r.Branches[i] != o.Branches[i] {
			return false
		}
	}
	return true
}

func mustKanji(n int) string {
	k, err := IntToKanji(n)
	if err != nil {
		return strconv.Itoa(n)
	}
	return k
}

const numClass = `(?:[0-9]+|[〇一二三四五六七八九十百千]+)`

var (
	reColon    = regexp.MustCompile(`^(` + numClass + `(?:(?:の|-)` + numClass + `)*)(?::(` + numClass + `))?(?::(` + numClass + `))?$`)
	reJapanese = regexp.MustCompile(`^第?(` + numClass + `)条((?:の` + numClass + `)*)(?:第?(` + numClass + `)項)?(?:第?(` + numClass + `)号)?$`)
	reAppendix = regexp.MustCompile(`^別表(?:第?(` + numClass + `))?$`)
	reBranch   = regexp.MustCompile(numClass)
)

// ParseArticleRef parses an <ARTICLE> argument (DESIGN.md 3.2).
//
// The input must already be NFKC-normalized by the caller (so full-width
// digits arrive as ASCII). Accepted forms include:
// 16, 第16条, 第十六条, 16の2, 16-2, 第十六条の二, 16:2, 16条2項, 16:2:3,
// 附則3, suppl:3, 別表1, 別表第一.
func ParseArticleRef(s string) (ArticleRef, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return ArticleRef{}, fmt.Errorf("%w: empty", ErrInvalidArticleRef)
	}
	if m := reAppendix.FindStringSubmatch(s); m != nil {
		r := ArticleRef{Scope: ScopeAppendix}
		if m[1] != "" {
			n, err := parseNum(m[1])
			if err != nil {
				return ArticleRef{}, err
			}
			r.Number = n
		}
		return r, nil
	}
	scope := ScopeMain
	switch {
	case strings.HasPrefix(s, "附則"):
		scope, s = ScopeSuppl, strings.TrimPrefix(s, "附則")
	case strings.HasPrefix(strings.ToLower(s), "suppl:"):
		scope, s = ScopeSuppl, s[len("suppl:"):]
	}
	r, err := parseMainRef(s)
	if err != nil {
		return ArticleRef{}, err
	}
	r.Scope = scope
	return r, nil
}

func parseMainRef(s string) (ArticleRef, error) {
	if m := reColon.FindStringSubmatch(s); m != nil {
		parts := reBranch.FindAllString(m[1], -1)
		return build(parts, m[2], m[3])
	}
	if m := reJapanese.FindStringSubmatch(s); m != nil {
		parts := append([]string{m[1]}, reBranch.FindAllString(m[2], -1)...)
		return build(parts, m[3], m[4])
	}
	return ArticleRef{}, fmt.Errorf("%w: %q", ErrInvalidArticleRef, s)
}

func build(parts []string, para, item string) (ArticleRef, error) {
	var r ArticleRef
	for i, p := range parts {
		n, err := parseNum(p)
		if err != nil {
			return ArticleRef{}, err
		}
		if n == 0 {
			return ArticleRef{}, fmt.Errorf("%w: zero article number", ErrInvalidArticleRef)
		}
		if i == 0 {
			r.Number = n
		} else {
			r.Branches = append(r.Branches, n)
		}
	}
	var err error
	if para != "" {
		if r.Paragraph, err = parsePositive(para); err != nil {
			return ArticleRef{}, err
		}
	}
	if item != "" {
		if r.Item, err = parsePositive(item); err != nil {
			return ArticleRef{}, err
		}
	}
	return r, nil
}

func parsePositive(s string) (int, error) {
	n, err := parseNum(s)
	if err == nil && n == 0 {
		err = fmt.Errorf("%w: zero", ErrInvalidArticleRef)
	}
	return n, err
}

func parseNum(s string) (int, error) {
	if s[0] >= '0' && s[0] <= '9' {
		if len(s) > 4 {
			return 0, fmt.Errorf("%w: number too large", ErrInvalidArticleRef)
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrInvalidArticleRef, err)
		}
		return n, nil
	}
	n, err := KanjiToInt(s)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidArticleRef, err)
	}
	return n, nil
}

// ParseArticleRange parses an <ARTICLE> argument that may be a range
// "16..20" (DESIGN.md 4.4; "16-2" is 第十六条の二, not a range). For a single
// article, to equals from and isRange is false. Ranges are 本則 only and
// cannot narrow to paragraphs.
func ParseArticleRange(s string) (from, to ArticleRef, isRange bool, err error) {
	a, b, ok := strings.Cut(s, "..")
	if !ok {
		from, err = ParseArticleRef(s)
		return from, from, false, err
	}
	isRange = true
	if from, err = ParseArticleRef(a); err != nil {
		return
	}
	if to, err = ParseArticleRef(b); err != nil {
		return
	}
	if from.Scope != ScopeMain || to.Scope != ScopeMain || from.Paragraph+from.Item+to.Paragraph+to.Item > 0 {
		return from, to, true, fmt.Errorf("%w: ranges are limited to 本則 articles without 項/号: %q", ErrInvalidArticleRef, s)
	}
	if CompareRefs(from, to) > 0 {
		return from, to, true, fmt.Errorf("%w: range start is after end: %q", ErrInvalidArticleRef, s)
	}
	return from, to, true, nil
}
