package presenter

import (
	"fmt"
	"io"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// grepUnit names the unit of a grep hit: "附　則（…） 第七条" for 附則 articles.
func grepUnit(a usecase.GrepArticle) string {
	h := a.Heading
	if h == "" {
		h = "（見出しなし）"
	}
	if a.Suppl != "" && a.Kind != domain.KindSuppl {
		h = a.Suppl + " " + h
	}
	return h
}

// Grep renders full-text search results grouped per article.
func (p Presenter) Grep(w io.Writer, r usecase.GrepResult) error {
	if p.JSON {
		arts := make([]map[string]any, 0, len(r.Articles))
		for _, a := range r.Articles {
			arts = append(arts, map[string]any{
				"law_id": a.Law.ID, "title": a.Law.Title, "law_num": a.Law.LawNum, "law_type": a.Law.Type(),
				"kind": a.Kind, "article": a.Heading, "suppl": a.Suppl, "lines": a.Lines, "snippets": nonNil(a.Snippets),
			})
		}
		total := any(r.Total)
		if r.Total < 0 {
			total = nil
		}
		return writeJSON(w, envelope{OK: true, Command: "grep", Data: map[string]any{
			"pattern": r.Pattern, "ref": r.At.Ref(), "articles": arts, "total": total,
			"total_lines": r.TotalLines, "total_laws": r.TotalLaws, "capped": r.Capped,
		}, Truncated: r.Total < 0 || r.Total > len(r.Articles) || r.Capped, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	total := "不明"
	if r.Total >= 0 {
		total = fmt.Sprintf("%d", r.Total)
	}
	fmt.Fprintf(&b, "[grep %s  時点: %s  %d 件表示 / 全 %s 件（法令 %d 本、一致行 %d）]\n---\n",
		r.Pattern, r.At.Ref(), len(r.Articles), total, r.TotalLaws, r.TotalLines)
	for _, a := range r.Articles {
		fmt.Fprintf(&b, "%s  %s（%s）  %s", a.Law.ID, a.Law.Title, a.Law.LawNum, grepUnit(a))
		if a.Lines > len(a.Snippets) {
			fmt.Fprintf(&b, "  [一致 %d 行]", a.Lines)
		}
		b.WriteString("\n")
		for _, s := range a.Snippets {
			b.WriteString("  " + s + "\n")
		}
	}
	writeNotes(&b, withAttribution(r.Notes))
	_, err := io.WriteString(w, b.String())
	return err
}
