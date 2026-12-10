package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// DefaultHistoryLimit is the default number of history entries.
const DefaultHistoryLimit = 20

// ArticleChange says how an article changed in one amendment.
type ArticleChange string

const (
	ArticleChanged ArticleChange = "changed"
	ArticleAdded   ArticleChange = "added"   // absent before, present after
	ArticleRemoved ArticleChange = "removed" // present before, absent after
	ArticleFirst   ArticleChange = "first"   // oldest recorded version (収録開始)
)

// HistoryInput is the input DTO of GetHistory. Strings are NFKC-normalized.
type HistoryInput struct {
	Law      string
	Article  string // optional; keeps only amendments that changed it
	Suppl    string
	Since    string // YYYY-MM-DD
	Until    string // YYYY-MM-DD
	Upcoming bool
	Limit    int // 0 = no limit
}

// HistoryEntry is one amendment of the history.
type HistoryEntry struct {
	domain.Amendment
	Change ArticleChange // set only with --article
	// Note is set when the article's 見出し changed in this amendment
	// (likely renumbering; see domain.HeadingChangeNote).
	Note string
}

// HistoryResult is the output DTO of GetHistory.
type HistoryResult struct {
	Law       domain.LawMeta
	Article   string // label of the article, "" for the whole law
	Entries   []HistoryEntry
	Truncated bool // more entries matched than Limit
	Notes     []string
}

// GetHistory lists the amendments of a law, newest first (DESIGN.md 4.5).
type GetHistory struct {
	Resolver *LawResolver
	Laws     LawRepository
	History  HistoryReader
}

func validDate(flag, s string) error {
	if s == "" {
		return nil
	}
	if _, err := domain.At(s); err != nil {
		return &domain.InvalidArgumentError{Msg: flag + ": " + err.Error()}
	}
	return nil
}

// Run executes the command.
func (g *GetHistory) Run(ctx context.Context, in HistoryInput) (HistoryResult, error) {
	if err := validDate("--since", in.Since); err != nil {
		return HistoryResult{}, err
	}
	if err := validDate("--until", in.Until); err != nil {
		return HistoryResult{}, err
	}
	if in.Limit < 0 {
		return HistoryResult{}, &domain.InvalidArgumentError{Msg: "--limit must be 0 or more"}
	}
	var ref domain.ArticleRef
	if in.Article != "" {
		r, err := domain.ParseArticleRef(in.Article)
		if err != nil {
			return HistoryResult{}, &domain.InvalidArgumentError{Msg: err.Error()}
		}
		ref = r
	}
	meta, notes, err := g.Resolver.Resolve(ctx, in.Law)
	if errors.Is(err, domain.ErrLawNotFound) && domain.LooksLikeLawID(in.Law) {
		// A law deleted from main (廃止) is not in the index but still has a history.
		meta, err = domain.LawMeta{ID: domain.LawID(in.Law)}, nil
		notes = append(notes, "main にない法令（廃止等）。法令IDで履歴を引いた")
	}
	res := HistoryResult{Law: meta, Notes: notes}
	if err != nil {
		return res, err
	}

	var entries []HistoryEntry
	if in.Article == "" {
		// Ask for one more than the limit to know whether it was cut.
		q := HistoryQuery{Since: in.Since, Until: in.Until, IncludeUpcoming: in.Upcoming}
		if in.Limit > 0 {
			q.Limit = in.Limit + 1
		}
		as, err := g.History.Amendments(ctx, meta.ID, q)
		if err != nil {
			return res, err
		}
		for _, a := range as {
			entries = append(entries, HistoryEntry{Amendment: a})
		}
	} else {
		res.Article = ref.String()
		entries, err = g.articleHistory(ctx, meta.ID, ref, in)
		if err != nil {
			return res, err
		}
		res.Notes = append(res.Notes, "条番号の繰り下げ・移動は追跡しない（同じ番号の条の文言を前後の版で比較している）")
	}
	if in.Limit > 0 && len(entries) > in.Limit {
		entries, res.Truncated = entries[:in.Limit], true
		res.Notes = append(res.Notes, fmt.Sprintf("%d 件までを表示した。--limit を増やすか --since/--until で絞る", in.Limit))
	}
	if meta.Title == "" && len(entries) == 0 {
		return res, &domain.LawNotFoundError{Query: in.Law}
	}
	res.Entries = entries
	for _, e := range entries {
		if e.HasSkippedRevision() {
			res.Notes = append(res.Notes, "skipped_revision のある項目: "+domain.SkippedRevisionNote)
			break
		}
	}
	for _, e := range entries {
		if e.Cutoff {
			res.Notes = append(res.Notes, domain.CutoffNote)
			break
		}
	}
	res.Notes = append(res.Notes, domain.CoverageHistoryNote)
	return res, nil
}

// articleHistory compares the article in consecutive versions and keeps
// the amendments that changed it. All versions are read in one batch.
func (g *GetHistory) articleHistory(ctx context.Context, id domain.LawID, ref domain.ArticleRef, in HistoryInput) ([]HistoryEntry, error) {
	all, err := g.History.Amendments(ctx, id, HistoryQuery{IncludeUpcoming: in.Upcoming})
	if err != nil {
		return nil, err
	}
	var refs []domain.VersionRef
	for _, a := range all {
		if !a.Removed {
			refs = append(refs, a.Ref)
		}
	}
	docs, err := g.Laws.LoadMany(ctx, id, refs)
	if err != nil {
		return nil, err
	}
	// text[i] is the article in the version after all[i]; ok[i] whether it exists.
	text := make([]string, len(all))
	caption := make([]string, len(all))
	structs := make([]*domain.Structure, len(all))
	ok := make([]bool, len(all))
	d := 0
	for i, a := range all {
		if a.Removed {
			continue
		}
		structs[i] = domain.ParseStructure(docs[d].Body)
		art, err := structs[i].FindArticle(ref, in.Suppl)
		d++
		switch {
		case err == nil:
			text[i], ok[i] = art.Text, true
			if art.Suppl == "" {
				caption[i] = art.Caption
			}
		case errors.Is(err, domain.ErrArticleNotFound):
		default:
			return nil, err
		}
	}
	var out []HistoryEntry
	for i, a := range all {
		var ch ArticleChange
		older := i + 1
		switch {
		case older == len(all) || a.Cutoff:
			if ok[i] {
				ch = ArticleFirst
			}
		case ok[i] && ok[older] && text[i] != text[older]:
			ch = ArticleChanged
		case ok[i] && !ok[older]:
			ch = ArticleAdded
		case !ok[i] && ok[older]:
			ch = ArticleRemoved
		}
		if ch == "" || !inDateRange(a.Enforced, in.Since, in.Until) {
			continue
		}
		e := HistoryEntry{Amendment: a, Change: ch}
		if ch == ArticleChanged {
			e.Note = domain.HeadingChangeNote(ref, caption[older], caption[i], structs[older], structs[i])
		}
		out = append(out, e)
	}
	return out, nil
}

func inDateRange(e domain.Enforced, since, until string) bool {
	if since == "" && until == "" {
		return true
	}
	if e.Status != domain.EnforcedDate {
		return false
	}
	return (since == "" || e.Date >= since) && (until == "" || e.Date <= until)
}
