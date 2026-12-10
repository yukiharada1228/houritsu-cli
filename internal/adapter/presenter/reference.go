package presenter

import (
	"fmt"
	"io"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
	"github.com/yukiharada1228/houritsu-cli/internal/usecase"
)

// Attribution is the source notice required by the data licence.
const Attribution = "出典：e-Gov法令検索（PDL1.0）、houritsu（Kohei-Wada）を加工"

type lawJSON struct {
	LawID   string   `json:"law_id"`
	Title   string   `json:"title"`
	LawNum  string   `json:"law_num"`
	Type    string   `json:"law_type,omitempty"`
	Abbrevs []string `json:"abbrev,omitempty"`
	Source  string   `json:"source,omitempty"`
}

type verJSON struct {
	Ref             string `json:"ref"`
	Enforced        string `json:"enforced"`
	AmendmentLawID  string `json:"amendment_law_id"`
	AmendmentLawNum string `json:"amendment_law_num"`
	AmendmentTitle  string `json:"amendment_title,omitempty"`
	RevisionID      string `json:"revision_id"`
	Upcoming        bool   `json:"upcoming"`
}

func toLaw(m domain.LawMeta) *lawJSON {
	return &lawJSON{LawID: string(m.ID), Title: m.Title, LawNum: m.LawNum, Type: string(m.Type()), Abbrevs: m.Abbrevs, Source: m.Source}
}

func toVer(v domain.Version) *verJSON {
	return &verJSON{Ref: v.Point.Ref(), Enforced: v.Enforced.String(), AmendmentLawID: string(v.Amendment.LawID),
		AmendmentLawNum: v.Amendment.LawNum, AmendmentTitle: v.Amendment.Title, RevisionID: v.RevisionID, Upcoming: v.Upcoming}
}

func withAttribution(notes []string) []string {
	return append(append([]string{}, notes...), Attribution)
}

// versionLine renders "施行版: 2026-11-02（令和八年法律第六十二号による改正）".
func versionLine(v domain.Version) string {
	s := "施行版: " + v.Enforced.String()
	if v.Amendment.LawNum != "" {
		s += "（" + v.Amendment.LawNum + "による改正）"
	}
	if v.Point.Kind != domain.PointMain {
		s += "  時点: " + v.Point.Ref()
	}
	return s
}

// citation writes the block that heads every body-returning output (DESIGN.md 3.4).
func citation(b *strings.Builder, m domain.LawMeta, v domain.Version, what string) {
	fmt.Fprintf(b, "[%s（%s）", m.Title, m.LawNum)
	if what != "" {
		b.WriteString(" " + what)
	}
	b.WriteString("]\n")
	fmt.Fprintf(b, "law_id: %s  %s\n", m.ID, versionLine(v))
	if m.Source != "" {
		fmt.Fprintf(b, "source: %s\n", m.Source)
	}
	b.WriteString("---\n")
}

func writeNotes(b *strings.Builder, notes []string) {
	for _, n := range notes {
		fmt.Fprintf(b, "note: %s\n", n)
	}
}

func lawLine(m domain.LawMeta) string {
	title := m.Title
	if len(m.Abbrevs) > 0 {
		title += "（" + strings.Join(m.Abbrevs, "、") + "）"
	}
	line := fmt.Sprintf("%s  %s  %s  %s", m.ID, m.Type().Label(), title, m.LawNum)
	if m.Repealed != nil {
		line += "  [廃止 " + m.Repealed.Date + "]"
	}
	return line
}

// Search renders search results, one law per line.
func (p Presenter) Search(w io.Writer, r usecase.SearchResult) error {
	if p.JSON {
		laws := make([]map[string]any, 0, len(r.Laws))
		for _, m := range r.Laws {
			e := map[string]any{"law_id": m.ID, "title": m.Title, "law_num": m.LawNum, "law_type": m.Type(),
				"abbrev": nonNil(m.Abbrevs), "category": m.Category, "source": m.Source}
			if m.Repealed != nil {
				e["repealed"] = map[string]string{"date": m.Repealed.Date, "status": m.Repealed.Status}
			}
			laws = append(laws, e)
		}
		return writeJSON(w, envelope{OK: true, Command: "search", Data: map[string]any{"query": r.Query, "laws": laws}, Notes: nonNil(r.Notes)})
	}
	var b strings.Builder
	for _, m := range r.Laws {
		b.WriteString(lawLine(m) + "\n")
	}
	writeNotes(&b, r.Notes)
	_, err := io.WriteString(w, b.String())
	return err
}

// Info renders a law summary.
func (p Presenter) Info(w io.Writer, r usecase.InfoResult) error {
	m := r.Law
	if p.JSON {
		data := map[string]any{
			"title_kana": m.TitleKana, "category": m.Category, "extract": m.Extract,
			"upcoming_available": r.UpcomingAvailable,
		}
		if m.Repealed != nil {
			data["repealed"] = map[string]string{"date": m.Repealed.Date, "status": m.Repealed.Status}
		}
		if m.Enforcement != "" {
			data["enforcement_comment"] = m.Enforcement
		}
		if r.Upcoming != nil {
			data["upcoming"] = toVer(*r.Upcoming)
		}
		rel := make([]map[string]any, 0, len(r.Related))
		for _, c := range r.Related {
			rel = append(rel, map[string]any{"law_id": c.ID, "title": c.Title, "law_num": c.LawNum, "estimated": true})
		}
		data["related"] = rel
		return writeJSON(w, envelope{OK: true, Command: "info", Law: toLaw(m), Version: toVer(r.Version), Data: data, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s（%s）\n", m.Title, m.LawNum)
	fmt.Fprintf(&b, "law_id:   %s\n", m.ID)
	fmt.Fprintf(&b, "種別:     %s  e-Gov分野: %s\n", m.Type().Label(), m.Category)
	if len(m.Abbrevs) > 0 {
		fmt.Fprintf(&b, "略称:     %s\n", strings.Join(m.Abbrevs, "、"))
	}
	fmt.Fprintf(&b, "読み:     %s\n", m.TitleKana)
	fmt.Fprintf(&b, "%s\n", versionLine(r.Version))
	if r.Version.Amendment.Title != "" {
		fmt.Fprintf(&b, "改正法令: %s（%s）\n", r.Version.Amendment.Title, r.Version.Amendment.LawID)
	}
	if m.Extract {
		b.WriteString("抄録:     yes（e-Gov の本文は一部のみ）\n")
	}
	if m.Repealed != nil {
		fmt.Fprintf(&b, "廃止:     %s（%s）\n", m.Repealed.Date, m.Repealed.Status)
	}
	if m.Enforcement != "" {
		fmt.Fprintf(&b, "施行注記: %s\n", m.Enforcement)
	}
	switch {
	case !r.UpcomingAvailable:
		b.WriteString("未施行の改正: 不明（upcoming を参照できない）\n")
	case r.Upcoming != nil:
		fmt.Fprintf(&b, "未施行の改正: あり（upcoming 版 %s、%s）\n", r.Upcoming.Enforced, r.Upcoming.Amendment.LawNum)
	default:
		b.WriteString("未施行の改正: なし\n")
	}
	fmt.Fprintf(&b, "source:   %s\n", m.Source)
	if len(r.Related) > 0 {
		b.WriteString("関連法令（題名からの推定）:\n")
		for _, c := range r.Related {
			fmt.Fprintf(&b, "  %s  %s  %s\n", c.ID, c.Title, c.LawNum)
		}
	}
	writeNotes(&b, r.Notes)
	_, err := io.WriteString(w, b.String())
	return err
}

// TOC renders the table of contents.
func (p Presenter) TOC(w io.Writer, r usecase.TOCResult) error {
	if p.JSON {
		entries := make([]map[string]any, 0, len(r.Entries))
		for _, e := range r.Entries {
			entries = append(entries, map[string]any{"kind": e.Kind, "level": e.Level, "heading": e.Heading})
		}
		return writeJSON(w, envelope{OK: true, Command: "toc", Law: toLaw(r.Law), Version: toVer(r.Version),
			Data: map[string]any{"entries": entries}, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	citation(&b, r.Law, r.Version, "目次")
	for _, e := range r.Entries {
		indent := e.Level - 2
		if indent < 0 {
			indent = 0
		}
		b.WriteString(strings.Repeat("  ", indent) + e.Heading + "\n")
	}
	writeNotes(&b, r.Notes)
	_, err := io.WriteString(w, b.String())
	return err
}

func articleLabel(a domain.Article) string {
	s := a.Ref.String()
	if a.Suppl != "" {
		s = compactSpace(a.Suppl) + " " + strings.TrimPrefix(s, "附則")
	}
	return s
}

func compactSpace(s string) string { return strings.ReplaceAll(s, "　", "") }

// Article renders extracted articles with the citation block.
func (p Presenter) Article(w io.Writer, r usecase.ArticleResult) error {
	if p.JSON {
		arts := make([]map[string]any, 0, len(r.Articles))
		for _, a := range r.Articles {
			arts = append(arts, map[string]any{"label": articleLabel(a), "heading": a.Heading, "caption": a.Caption,
				"suppl": a.Suppl, "text": a.Text})
		}
		return writeJSON(w, envelope{OK: true, Command: "article", Law: toLaw(r.Law), Version: toVer(r.Version),
			Data: map[string]any{"articles": arts}, Truncated: r.Truncated, Notes: withAttribution(r.Notes)})
	}
	labels := make([]string, 0, len(r.Articles))
	for _, a := range r.Articles {
		labels = append(labels, articleLabel(a))
	}
	var b strings.Builder
	citation(&b, r.Law, r.Version, strings.Join(labels, "、"))
	for i, a := range r.Articles {
		if i > 0 {
			b.WriteString("\n")
		}
		if a.Suppl != "" {
			b.WriteString("（" + a.Suppl + "）\n")
		}
		b.WriteString(a.Text + "\n")
	}
	if r.Truncated {
		b.WriteString("…（切り詰め）\n")
	}
	writeNotes(&b, r.Notes)
	_, err := io.WriteString(w, b.String())
	return err
}

// FullText renders a law's body (houritsu at) with the citation block.
func (p Presenter) FullText(w io.Writer, r usecase.FullTextResult) error {
	if p.JSON {
		data := map[string]any{"text": r.Text, "offset": r.Offset, "total_chars": r.TotalChars}
		if r.Truncated {
			data["next_offset"] = r.NextOffset
		}
		return writeJSON(w, envelope{OK: true, Command: "at", Law: toLaw(r.Law), Version: toVer(r.Version),
			Data: data, Truncated: r.Truncated, Notes: withAttribution(r.Notes)})
	}
	var b strings.Builder
	what := "全文"
	if r.Truncated || r.Offset > 0 {
		what = fmt.Sprintf("全文（%d〜%d／%d 文字）", r.Offset, r.Offset+len([]rune(r.Text)), r.TotalChars)
	}
	citation(&b, r.Law, r.Version, what)
	b.WriteString(strings.TrimRight(r.Text, "\n") + "\n")
	if r.Truncated {
		fmt.Fprintf(&b, "…（省略: 残り %d 文字。続きは --offset %d）\n", r.TotalChars-r.NextOffset, r.NextOffset)
	}
	writeNotes(&b, withAttribution(r.Notes))
	_, err := io.WriteString(w, b.String())
	return err
}
