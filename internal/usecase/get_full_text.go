package usecase

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// FullTextInput is the input DTO of GetFullText. Law is NFKC-normalized.
type FullTextInput struct {
	Law      string
	At       domain.PointInTime
	MaxChars int // 0 = unlimited
	Offset   int // runes of the body to skip
}

// FullTextResult is the output DTO of GetFullText.
type FullTextResult struct {
	Law        domain.LawMeta
	Version    domain.Version
	Text       string
	Offset     int // rune offset of Text in the body
	TotalChars int // rune count of the whole body
	NextOffset int // offset to continue from; 0 when nothing is left
	Truncated  bool
	Notes      []string
}

// GetFullText returns the whole body of a law without frontmatter,
// limited to MaxChars runes from Offset (DESIGN.md 4.8). It is the last
// resort: toc + article are cheaper.
type GetFullText struct {
	Resolver *LawResolver
	Laws     LawRepository
}

// Run executes the command.
func (g *GetFullText) Run(ctx context.Context, in FullTextInput) (FullTextResult, error) {
	if in.MaxChars < 0 || in.Offset < 0 {
		return FullTextResult{}, &domain.InvalidArgumentError{Msg: "--max-chars and --offset must be 0 or more"}
	}
	meta, notes, err := g.Resolver.Resolve(ctx, in.Law)
	res := FullTextResult{Law: meta, Notes: notes}
	if err != nil {
		return res, err
	}
	doc, ver, err := g.Laws.Load(ctx, meta.ID, in.At)
	if err != nil {
		return res, err
	}
	res.Law, res.Version = doc.Meta, ver
	text, total, next, cut := window(doc.Body, in.Offset, in.MaxChars)
	res.Text, res.TotalChars, res.Offset = text, total, in.Offset
	if in.Offset > total {
		res.Offset = total
	}
	if cut {
		res.Truncated, res.NextOffset = true, next
		res.Notes = append(res.Notes, fmt.Sprintf(
			"全文 %d 文字のうち %d〜%d 文字目を表示した。続きは --offset %d。全文を読む前に toc と article で必要な条だけ取ることを検討する（--max-chars 0 で無制限）",
			total, res.Offset, next, next))
	}
	return res, nil
}

// window returns runes [offset, offset+max) of s, cut back to the last
// line break inside the window when there is one so lines stay whole.
// next is the offset to continue from when cut is true.
func window(s string, offset, max int) (text string, total, next int, cut bool) {
	r := []rune(s)
	total = len(r)
	if offset > total {
		offset = total
	}
	r = r[offset:]
	if max <= 0 || len(r) <= max {
		return string(r), total, 0, false
	}
	end := max
	for i := max - 1; i > max/2; i-- {
		if r[i] == '\n' {
			end = i + 1
			break
		}
	}
	text = string(r[:end])
	return text, total, offset + utf8.RuneCountInString(text), true
}
