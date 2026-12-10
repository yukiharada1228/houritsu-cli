package usecase

import (
	"context"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// AmendmentInput is the input DTO of FindAmendment. Query is NFKC-normalized.
type AmendmentInput struct {
	Query    string // amending law ID or law number
	Upcoming bool
}

// AmendedLaw is one law changed by an amendment revision. Meta is zero
// (only ID set) when the law is not on main any more (e.g. repealed).
type AmendedLaw struct {
	Meta domain.LawMeta
}

// AmendmentEntry is one enforcement (commit) of the amending law.
type AmendmentEntry struct {
	domain.Amendment
	Laws []AmendedLaw
}

// AmendmentResult is the output DTO of FindAmendment.
type AmendmentResult struct {
	LawID   domain.LawID
	LawNum  string
	Title   string
	Entries []AmendmentEntry // newest first; several for staged enforcement
	Notes   []string
}

// FindAmendment lists the laws changed by one amending law (DESIGN.md 4.9).
type FindAmendment struct {
	Resolver *LawResolver
	History  HistoryReader
}

// Run executes the command.
func (f *FindAmendment) Run(ctx context.Context, in AmendmentInput) (AmendmentResult, error) {
	if in.Query == "" {
		return AmendmentResult{}, &domain.InvalidArgumentError{Msg: "<改正法令ID|改正法令番号> is required"}
	}
	note, err := f.Resolver.EnsureIndex(ctx)
	if err != nil {
		return AmendmentResult{}, err
	}
	var res AmendmentResult
	if note != "" {
		res.Notes = append(res.Notes, note)
	}
	id := domain.LawID(in.Query)
	if !domain.LooksLikeLawID(in.Query) {
		num := domain.CanonicalLawNum(in.Query)
		if id, err = f.History.AmendmentLawID(ctx, num, in.Upcoming); err != nil {
			return res, err
		}
		if id == "" {
			return res, f.notFound(ctx, in, "", num)
		}
	}
	res.LawID = id
	as, err := f.History.ByAmendmentLaw(ctx, id, in.Upcoming)
	if err != nil {
		return res, err
	}
	if len(as) == 0 {
		return res, f.notFound(ctx, in, id, "")
	}
	cutoff := false
	for _, a := range as {
		e := AmendmentEntry{Amendment: a}
		ids := a.ChangedLawIDs
		if a.Cutoff {
			// The boundary commit of a shallow clone "adds" every file; only
			// the 変更された法令 list of the commit message is meaningful.
			ids, cutoff = nil, true
		}
		for _, lid := range ids {
			ms, err := f.Resolver.Index.Lookup(ctx, LookupQuery{Text: string(lid), ExactOnly: true, IncludeRepealed: true, Limit: 1})
			if err != nil {
				return res, err
			}
			m := domain.LawMeta{ID: lid}
			if len(ms) == 1 {
				m = ms[0]
			}
			e.Laws = append(e.Laws, AmendedLaw{Meta: m})
		}
		res.Entries = append(res.Entries, e)
		if res.LawNum == "" {
			res.LawNum, res.Title = a.Law.LawNum, a.Law.Title
		}
	}
	if cutoff {
		res.Notes = append(res.Notes, domain.CutoffNote+"。境界の項目は変更された法令をコミット本文の一覧だけで示す")
	}
	return res, nil
}

// notFound returns LAW_NOT_FOUND, hinting at --upcoming when the amending
// law is only on origin/upcoming. Either id or num identifies it.
func (f *FindAmendment) notFound(ctx context.Context, in AmendmentInput, id domain.LawID, num string) error {
	if !in.Upcoming {
		if id == "" {
			id, _ = f.History.AmendmentLawID(ctx, num, true)
		}
		if id != "" {
			if as, err := f.History.ByAmendmentLaw(ctx, id, true); err == nil && len(as) > 0 {
				return &domain.LawNotFoundError{Query: in.Query + "（未施行の改正。--upcoming を付けて再実行する）"}
			}
		}
	}
	return &domain.LawNotFoundError{Query: in.Query + "（この改正法令による改正コミットが履歴にない。浅いクローンなら houritsu sync で完全な履歴を取得する）"}
}
