package usecase

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// DefaultDiffContext is the number of unchanged lines around each change.
const DefaultDiffContext = 3

// DiffInput is the input DTO of DiffVersions. Strings are NFKC-normalized.
type DiffInput struct {
	Law       string
	Article   string // optional: diff only this article
	ToArticle string // optional: the article's number in the newer version (renumbering)
	Suppl     string
	From      string // YYYY-MM-DD, main, upcoming, or an amending law number / ID
	To        string // same; empty = right after From's amendment, or main
	Context   int
	MaxChars  int // 0 = unlimited
}

// DiffSide is one end of a diff.
type DiffSide struct {
	Label   string // e.g. "at:2020-01-01", "upcoming", "令和二年法律第四十四号の直前"
	Version domain.Version
}

// DiffResult is the output DTO of DiffVersions.
type DiffResult struct {
	Law       domain.LawMeta
	Article   string // label, "" for the whole law
	From, To  DiffSide
	Hunks     []domain.Hunk
	Changed   bool
	Truncated bool
	// HeadingChanged is true when the article's 見出し differs between the
	// two versions (likely renumbering: the diff may compare two articles).
	HeadingChanged bool
	Notes          []string
}

// DiffVersions compares a law or an article between two points (DESIGN.md 4.6).
type DiffVersions struct {
	Resolver *LawResolver
	Laws     LawRepository
	History  HistoryReader
}

type endpoint struct {
	point    *domain.PointInTime
	amend    string // law number or ID of an amending law
	label    string
	isBefore bool
}

func parseEndpoint(s string) (endpoint, error) {
	switch s {
	case "main":
		p := domain.Main()
		return endpoint{point: &p, label: "main"}, nil
	case "upcoming":
		p := domain.Upcoming()
		return endpoint{point: &p, label: "upcoming"}, nil
	}
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		p, err := domain.At(s)
		if err != nil {
			return endpoint{}, &domain.InvalidArgumentError{Msg: err.Error()}
		}
		return endpoint{point: &p, label: p.Ref()}, nil
	}
	if s == "" {
		return endpoint{}, &domain.InvalidArgumentError{Msg: "--from is required (YYYY-MM-DD, upcoming, or an amending law number such as 令和2年法律第44号)"}
	}
	return endpoint{amend: domain.CanonicalLawNum(s)}, nil
}

// Run executes the command.
func (d *DiffVersions) Run(ctx context.Context, in DiffInput) (DiffResult, error) {
	if in.MaxChars < 0 || in.Context < 0 {
		return DiffResult{}, &domain.InvalidArgumentError{Msg: "--max-chars and --context must be 0 or more"}
	}
	from, err := parseEndpoint(in.From)
	if err != nil {
		return DiffResult{}, err
	}
	from.isBefore = true
	var to endpoint
	switch {
	case in.To != "":
		if to, err = parseEndpoint(in.To); err != nil {
			return DiffResult{}, err
		}
	case from.amend != "":
		to = endpoint{amend: from.amend}
	default:
		p := domain.Main()
		to = endpoint{point: &p, label: "main"}
	}
	var fromRef, toRef domain.ArticleRef
	if in.Article != "" {
		if fromRef, err = domain.ParseArticleRef(in.Article); err != nil {
			return DiffResult{}, &domain.InvalidArgumentError{Msg: err.Error()}
		}
		toRef = fromRef
		if in.ToArticle != "" {
			if toRef, err = domain.ParseArticleRef(in.ToArticle); err != nil {
				return DiffResult{}, &domain.InvalidArgumentError{Msg: err.Error()}
			}
		}
	} else if in.ToArticle != "" {
		return DiffResult{}, &domain.InvalidArgumentError{Msg: "--to-article requires --article"}
	}

	meta, notes, err := d.Resolver.Resolve(ctx, in.Law)
	res := DiffResult{Law: meta, Notes: notes}
	if err != nil {
		return res, err
	}
	var history []domain.Amendment
	if from.amend != "" || to.amend != "" {
		if history, err = d.History.Amendments(ctx, meta.ID, HistoryQuery{IncludeUpcoming: true}); err != nil {
			// upcoming may be absent; main alone still answers most queries.
			if history, err = d.History.Amendments(ctx, meta.ID, HistoryQuery{}); err != nil {
				return res, err
			}
		}
	}
	oldDoc, oldSide, err := d.load(ctx, meta.ID, from, history)
	if err != nil {
		return res, err
	}
	newDoc, newSide, err := d.load(ctx, meta.ID, to, history)
	if err != nil {
		return res, err
	}
	res.From, res.To = oldSide, newSide
	if newDoc.Meta.ID != "" {
		res.Law = newDoc.Meta
	}

	oldText, newText := oldDoc.Body, newDoc.Body
	if in.Article != "" {
		res.Article = fromRef.String()
		if in.ToArticle != "" {
			res.Article += " → " + toRef.String()
		}
		oldS, newS := domain.ParseStructure(oldText), domain.ParseStructure(newText)
		oldArt, err1 := oldS.FindArticle(fromRef, in.Suppl)
		newArt, err2 := newS.FindArticle(toRef, in.Suppl)
		for _, e := range []struct {
			err  error
			side DiffSide
		}{{err1, oldSide}, {err2, newSide}} {
			if e.err == nil {
				continue
			}
			if errors.Is(e.err, domain.ErrArticleNotFound) {
				res.Notes = append(res.Notes, fmt.Sprintf(
					"%s の版に条が見つからない。条番号の繰り下げ等で番号が変わった場合は --article に旧番号、--to-article に新番号を指定する", e.side.Label))
			}
			return res, e.err
		}
		oldText, newText = oldArt.Text, newArt.Text
		if in.ToArticle == "" && oldArt.Suppl == "" {
			if n := domain.HeadingChangeNote(fromRef, oldArt.Caption, newArt.Caption, oldS, newS); n != "" {
				res.HeadingChanged = true
				res.Notes = append(res.Notes, n+"。別の条どうしの比較かもしれない。同じ条を比べるには --article <旧番号> --to-article <新番号> を指定する")
			}
		}
	}
	ops := domain.DiffLines(oldText, newText)
	res.Changed = domain.HasChanges(ops)
	res.Hunks = domain.Hunks(ops, in.Context)
	res.Hunks, res.Truncated = truncateHunks(res.Hunks, in.MaxChars)
	if res.Truncated {
		res.Notes = append(res.Notes, fmt.Sprintf("差分を %d 文字で切り詰めた。--article で条を絞るか --max-chars を増やす（0 で無制限）", in.MaxChars))
	}
	if !res.Changed {
		res.Notes = append(res.Notes, "2 つの版の間に差分はない")
	}
	return res, nil
}

// load reads one endpoint. Amendment endpoints use the law's history:
// "before" is the version preceding the oldest matching revision, "after"
// the newest matching revision (staged enforcement may have several).
func (d *DiffVersions) load(ctx context.Context, id domain.LawID, e endpoint, history []domain.Amendment) (domain.LawDocument, DiffSide, error) {
	if e.point != nil {
		doc, ver, err := d.Laws.Load(ctx, id, *e.point)
		return doc, DiffSide{Label: e.label, Version: ver}, err
	}
	newest, oldest := -1, -1
	for i, a := range history {
		if string(a.Law.LawID) == e.amend || a.Law.LawNum == e.amend {
			if newest < 0 {
				newest = i
			}
			oldest = i
		}
	}
	if newest < 0 {
		return domain.LawDocument{}, DiffSide{}, &domain.InvalidArgumentError{Msg: fmt.Sprintf(
			"%s による改正はこの法令の履歴にない（houritsu history <LAW> で改正法令番号を確認する）", e.amend)}
	}
	idx, label := newest, e.amend+" の直後"
	if e.isBefore {
		idx, label = oldest+1, e.amend+" の直前"
	}
	if idx >= len(history) || history[idx].Removed {
		return domain.LawDocument{}, DiffSide{}, &domain.NotInForceAtError{ID: id, What: label,
			Note: "改正前の版が履歴にない（その改正で収録が始まった、または履歴が途中で切れている）。" + domain.CoverageNote}
	}
	a := history[idx]
	docs, err := d.Laws.LoadMany(ctx, id, []domain.VersionRef{a.Ref})
	if err != nil {
		return domain.LawDocument{}, DiffSide{}, err
	}
	doc := docs[0]
	ver := domain.Version{Ref: a.Ref, Enforced: a.Enforced, Amendment: a.Law, RevisionID: doc.Meta.RevisionID, Upcoming: a.Upcoming}
	return doc, DiffSide{Label: label, Version: ver}, nil
}

// truncateHunks keeps lines while their text fits in max runes; at least
// one line is always kept so the output is never empty.
func truncateHunks(hs []domain.Hunk, max int) ([]domain.Hunk, bool) {
	if max <= 0 {
		return hs, false
	}
	used := 0
	for i, h := range hs {
		for j, op := range h.Ops {
			used += utf8.RuneCountInString(op.Old) + utf8.RuneCountInString(op.New)
			if used > max && (i > 0 || j > 0) {
				if j == 0 {
					return hs[:i], true
				}
				out := append([]domain.Hunk(nil), hs[:i+1]...)
				out[i].Ops = h.Ops[:j]
				out[i].OldLines, out[i].NewLines = 0, 0
				for _, o := range out[i].Ops {
					if o.Kind != domain.OpInsert {
						out[i].OldLines++
					}
					if o.Kind != domain.OpDelete {
						out[i].NewLines++
					}
				}
				return out, true
			}
		}
	}
	return hs, false
}
