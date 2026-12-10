package usecase

import (
	"context"
	"fmt"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// LawResolver turns a <LAW> argument into one law (DESIGN.md 3.1). It never
// guesses: when several laws match it returns *domain.AmbiguousLawError
// with candidates. It keeps the index fresh by rebuilding it when the
// catalog stamp changes.
type LawResolver struct {
	Index   LawIndex
	Catalog LawCatalog
	// Amendments is optional. When a law number matches no law file it
	// tells whether the number is an amending law (DESIGN.md 4.9).
	Amendments HistoryReader
}

// lawNumNote explains a law number that names no law file: amending laws
// (改正法令) usually have no file of their own in the data repository.
func (r *LawResolver) lawNumNote(ctx context.Context, lawNum string) string {
	if r.Amendments == nil {
		return ""
	}
	id, err := r.Amendments.AmendmentLawID(ctx, lawNum, true)
	if err != nil || id == "" {
		if id, err = r.Amendments.AmendmentLawID(ctx, lawNum, false); err != nil || id == "" {
			return ""
		}
	}
	return fmt.Sprintf("%s（%s）は改正法令で、単独の法令ファイルはない。改正された法令は `houritsu amendment %s` で見る", lawNum, id, lawNum)
}

// EnsureIndex rebuilds the index when it is missing or stale. It returns a
// note for the user when a rebuild happened.
func (r *LawResolver) EnsureIndex(ctx context.Context) (string, error) {
	want, err := r.Catalog.Stamp(ctx)
	if err != nil {
		return "", err
	}
	have, err := r.Index.Stamp(ctx)
	if err == nil && have == want {
		return "", nil
	}
	metas, err := r.Catalog.ListMeta(ctx)
	if err != nil {
		return "", fmt.Errorf("reading laws for the index: %w", err)
	}
	if err := r.Index.Rebuild(ctx, metas, want); err != nil {
		return "", fmt.Errorf("rebuilding the index: %w", err)
	}
	return fmt.Sprintf("法令インデックスを再構築した（%d 件）", len(metas)), nil
}

// Resolve finds the single law named by query. query must already be
// NFKC-normalized with whitespace removed (done by the CLI adapter).
func (r *LawResolver) Resolve(ctx context.Context, query string) (domain.LawMeta, []string, error) {
	var notes []string
	note, err := r.EnsureIndex(ctx)
	if err != nil {
		return domain.LawMeta{}, nil, err
	}
	if note != "" {
		notes = append(notes, note)
	}
	if query == "" {
		return domain.LawMeta{}, notes, &domain.InvalidArgumentError{Msg: "<LAW> is empty"}
	}
	q := domain.CanonicalLawNum(query)

	// 1-3: law ID, law number, exact title / abbreviation / reading.
	// Repealed laws are considered only when nothing in force matches.
	for _, repealed := range []bool{false, true} {
		exact, err := r.Index.Lookup(ctx, LookupQuery{Text: q, ExactOnly: true, IncludeRepealed: repealed})
		if err != nil {
			return domain.LawMeta{}, notes, err
		}
		switch {
		case len(exact) == 1:
			return exact[0], notes, nil
		case len(exact) > 1:
			return domain.LawMeta{}, notes, domain.NewAmbiguousLawError(query, exact)
		}
	}
	// A law number matches exactly or not at all: a fuzzy hit on a
	// different number would be a different law.
	if domain.IsLawNum(q) {
		if n := r.lawNumNote(ctx, q); n != "" {
			notes = append(notes, n)
		}
		return domain.LawMeta{}, notes, &domain.LawNotFoundError{Query: query}
	}
	// 4: prefix / substring / trigram — accepted only when unique.
	cands, err := r.Index.Lookup(ctx, LookupQuery{Text: q})
	if err != nil {
		return domain.LawMeta{}, notes, err
	}
	switch len(cands) {
	case 0:
		return domain.LawMeta{}, notes, &domain.LawNotFoundError{Query: query}
	case 1:
		return cands[0], notes, nil
	}
	return domain.LawMeta{}, notes, domain.NewAmbiguousLawError(query, cands)
}
