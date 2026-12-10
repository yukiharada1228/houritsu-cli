package presenter

import (
	"fmt"
	"io"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// Diff formats.
const (
	FormatUnified = "unified"
	FormatSide    = "side"
)

func amendJSON(a domain.Amendment) map[string]any {
	m := map[string]any{
		"enforced": a.Enforced.String(), "amendment_law_id": a.Law.LawID, "amendment_law_num": a.Law.LawNum,
		"amendment_title": a.Law.Title, "promulgated": a.Law.Promulgated, "bill": a.Bill,
		"bill_submitter": a.BillSubmitter, "bill_url": a.BillURL, "skipped_revision": nonNil(a.SkippedRevision),
		"upcoming": a.Upcoming, "lines_changed": a.LinesChanged,
	}
	if a.Removed {
		m["removed"] = true
	}
	if a.Cutoff {
		m["cutoff"] = true
	}
	return m
}

// lawHeader writes the citation-style header of commands that are not
// tied to a single version.
func lawHeader(b *strings.Builder, m domain.LawMeta, what string) {
	fmt.Fprintf(b, "[%s（%s） %s]\n", m.Title, m.LawNum, what)
	fmt.Fprintf(b, "law_id: %s\n", m.ID)
	if m.Source != "" {
		fmt.Fprintf(b, "source: %s\n", m.Source)
	}
	b.WriteString("---\n")
}

func amendLine(a domain.Amendment) string {
	s := a.Enforced.String() + "  " + a.Law.LawNum
	if a.Law.Title != "" {
		s += "  " + a.Law.Title
	}
	if a.Law.LawID != "" {
		s += "（" + string(a.Law.LawID) + "）"
	}
	if a.Law.Promulgated != "" {
		s += "  公布 " + a.Law.Promulgated
	}
	if a.Upcoming {
		s += "  [未施行]"
	}
	if a.Removed {
		s += "  [ファイル削除（廃止・失効）]"
	}
	if a.Cutoff {
		s += "  [cutoff: 浅いクローンの境界]"
	}
	return s
}

func billLines(b *strings.Builder, a domain.Amendment, indent string) {
	if a.Bill != "" {
		fmt.Fprintf(b, "%sbill: %s", indent, a.Bill)
		if a.BillSubmitter != "" {
			fmt.Fprintf(b, "（提出: %s）", a.BillSubmitter)
		}
		if a.BillURL != "" {
			fmt.Fprintf(b, " %s", a.BillURL)
		}
		b.WriteString("\n")
	}
	for _, s := range a.SkippedRevision {
		fmt.Fprintf(b, "%sskipped_revision: %s（%s）\n", indent, s, domain.SkippedRevisionNote)
	}
}

var changeLabel = map[usecase.ArticleChange]string{
	usecase.ArticleChanged: "改正", usecase.ArticleAdded: "追加", usecase.ArticleRemoved: "削除", usecase.ArticleFirst: "収録開始",
}

// History renders an amendment history, newest first.
func (p Presenter) History(w io.Writer, r usecase.HistoryResult) error {
	if p.JSON {
		es := make([]map[string]any, 0, len(r.Entries))
		for _, e := range r.Entries {
			m := amendJSON(e.Amendment)
			if e.Change != "" {
				m["article_change"] = e.Change
			}
			if e.Note != "" {
				m["note"] = e.Note
			}
			es = append(es, m)
		}
		return writeJSON(w, envelope{OK: true, Command: "history", Law: toLaw(r.Law),
			Data: map[string]any{"article": r.Article, "entries": es}, Truncated: r.Truncated, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	what := "改正履歴"
	if r.Article != "" {
		what += " " + r.Article
	}
	lawHeader(&b, r.Law, what)
	if len(r.Entries) == 0 {
		b.WriteString("（該当する改正はない）\n")
	}
	for _, e := range r.Entries {
		line := amendLine(e.Amendment) + fmt.Sprintf("  変更 %d 行", e.LinesChanged)
		if e.Change != "" {
			label := changeLabel[e.Change]
			if e.Cutoff && e.Change == usecase.ArticleFirst {
				label = "境界時点で存在（初出日は不明）"
			}
			line += "  [" + r.Article + ": " + label + "]"
		}
		b.WriteString(line + "\n")
		if e.Note != "" {
			b.WriteString("    note: " + e.Note + "\n")
		}
		billLines(&b, e.Amendment, "    ")
	}
	writeNotes(&b, withAttribution(r.Notes))
	_, err := io.WriteString(w, b.String())
	return err
}

func sideJSON(s usecase.DiffSide) map[string]any {
	v := toVer(s.Version)
	v.Ref = s.Label
	return map[string]any{"label": s.Label, "version": v}
}

func sideLine(s usecase.DiffSide) string {
	v := s.Version
	line := s.Label + "  施行版: " + v.Enforced.String()
	if v.Amendment.LawNum != "" {
		line += "（" + v.Amendment.LawNum + "による改正）"
	}
	if v.Upcoming {
		line += "  [未施行]"
	}
	return line
}

func opText(op domain.LineOp) string {
	switch op.Kind {
	case domain.OpChange:
		return domain.InlineDiff(op.Segments)
	case domain.OpDelete:
		return "[-" + op.Old + "-]"
	case domain.OpInsert:
		return "{+" + op.New + "+}"
	}
	return op.Old
}

// Diff renders a diff. format is FormatUnified (character changes inline as
// [-旧-]{+新+}) or FormatSide (old and new line one after another).
func (p Presenter) Diff(w io.Writer, r usecase.DiffResult, format string) error {
	if p.JSON {
		hs := make([]map[string]any, 0, len(r.Hunks))
		for _, h := range r.Hunks {
			ops := make([]map[string]any, 0, len(h.Ops))
			for _, op := range h.Ops {
				kind := map[domain.OpKind]string{domain.OpEqual: "equal", domain.OpDelete: "delete", domain.OpInsert: "insert", domain.OpChange: "change"}[op.Kind]
				o := map[string]any{"kind": kind, "old": op.Old, "new": op.New}
				if op.Kind == domain.OpChange {
					o["inline"] = domain.InlineDiff(op.Segments)
				}
				ops = append(ops, o)
			}
			hs = append(hs, map[string]any{"old_start": h.OldStart, "old_lines": h.OldLines, "new_start": h.NewStart, "new_lines": h.NewLines, "ops": ops})
		}
		return writeJSON(w, envelope{OK: true, Command: "diff", Law: toLaw(r.Law), Data: map[string]any{
			"article": r.Article, "from": sideJSON(r.From), "to": sideJSON(r.To), "changed": r.Changed, "heading_changed": r.HeadingChanged, "hunks": hs,
		}, Truncated: r.Truncated, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	what := "差分"
	if r.Article != "" {
		what = r.Article + " 差分"
	}
	fmt.Fprintf(&b, "[%s（%s） %s]\n", r.Law.Title, r.Law.LawNum, what)
	fmt.Fprintf(&b, "law_id: %s\n", r.Law.ID)
	fmt.Fprintf(&b, "旧: %s\n", sideLine(r.From))
	fmt.Fprintf(&b, "新: %s\n", sideLine(r.To))
	if r.Law.Source != "" {
		fmt.Fprintf(&b, "source: %s\n", r.Law.Source)
	}
	b.WriteString("---\n")
	for _, h := range r.Hunks {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
		for _, op := range h.Ops {
			if format == FormatSide {
				switch op.Kind {
				case domain.OpEqual:
					b.WriteString("  " + op.Old + "\n")
				case domain.OpDelete:
					b.WriteString("旧 " + op.Old + "\n")
				case domain.OpInsert:
					b.WriteString("新 " + op.New + "\n")
				default:
					b.WriteString("旧 " + op.Old + "\n新 " + op.New + "\n")
				}
				continue
			}
			b.WriteString(opText(op) + "\n")
		}
	}
	if r.Truncated {
		b.WriteString("…（切り詰め）\n")
	}
	writeNotes(&b, withAttribution(r.Notes))
	_, err := io.WriteString(w, b.String())
	return err
}

// Amendment renders the revisions of one amending law.
func (p Presenter) Amendment(w io.Writer, r usecase.AmendmentResult) error {
	if p.JSON {
		es := make([]map[string]any, 0, len(r.Entries))
		for _, e := range r.Entries {
			m := amendJSON(e.Amendment)
			laws := make([]map[string]any, 0, len(e.Laws))
			for _, l := range e.Laws {
				laws = append(laws, map[string]any{"law_id": l.Meta.ID, "title": l.Meta.Title, "law_num": l.Meta.LawNum})
			}
			m["laws"] = laws
			m["changed_laws_text"] = nonNil(e.ChangedLaws)
			es = append(es, m)
		}
		return writeJSON(w, envelope{OK: true, Command: "amendment", Data: map[string]any{
			"amendment_law_id": r.LawID, "amendment_law_num": r.LawNum, "amendment_title": r.Title, "entries": es,
		}, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[改正法令 %s %s（%s）]\n---\n", r.LawNum, r.Title, r.LawID)
	for i, e := range r.Entries {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "施行 %s", e.Enforced)
		if e.Law.Promulgated != "" {
			fmt.Fprintf(&b, "  公布 %s", e.Law.Promulgated)
		}
		n := len(e.Laws)
		if e.Cutoff {
			n = len(e.ChangedLaws)
		}
		fmt.Fprintf(&b, "  変更された法令 %d 件", n)
		if e.Upcoming {
			b.WriteString("  [未施行]")
		}
		b.WriteString("\n")
		for _, l := range e.Laws {
			if l.Meta.Title == "" {
				fmt.Fprintf(&b, "  %s  （main にない法令。廃止等）\n", l.Meta.ID)
				continue
			}
			fmt.Fprintf(&b, "  %s  %s  %s\n", l.Meta.ID, l.Meta.Title, l.Meta.LawNum)
		}
		if e.Cutoff {
			for _, c := range e.ChangedLaws {
				fmt.Fprintf(&b, "  %s\n", c)
			}
		}
		billLines(&b, e.Amendment, "  ")
	}
	writeNotes(&b, withAttribution(r.Notes))
	_, err := io.WriteString(w, b.String())
	return err
}
