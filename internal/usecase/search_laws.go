package usecase

import (
	"context"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// DefaultSearchLimit is the default number of search results.
const DefaultSearchLimit = 10

// SearchInput is the input DTO of SearchLaws. Query is NFKC-normalized.
type SearchInput struct {
	Query           string
	Types           []domain.LawType
	Category        string
	IncludeRepealed bool
	Limit           int
}

// SearchResult is the output DTO of SearchLaws.
type SearchResult struct {
	Query string
	Laws  []domain.LawMeta
	Notes []string
}

// SearchLaws ranks laws by title, abbreviation, reading and law number (DESIGN.md 4.1).
type SearchLaws struct {
	Resolver *LawResolver
}

// Run executes the search.
func (s *SearchLaws) Run(ctx context.Context, in SearchInput) (SearchResult, error) {
	res := SearchResult{Query: in.Query}
	if in.Query == "" {
		return res, &domain.InvalidArgumentError{Msg: "search query is empty"}
	}
	note, err := s.Resolver.EnsureIndex(ctx)
	if err != nil {
		return res, err
	}
	if note != "" {
		res.Notes = append(res.Notes, note)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultSearchLimit
	}
	q := domain.CanonicalLawNum(in.Query)
	isNum := domain.IsLawNum(q)
	laws, err := s.Resolver.Index.Lookup(ctx, LookupQuery{
		Text: q, Types: in.Types, Category: in.Category,
		IncludeRepealed: in.IncludeRepealed, ExactOnly: isNum, Limit: limit + 1,
	})
	if err != nil {
		return res, err
	}
	if len(laws) > limit {
		laws = laws[:limit]
		res.Notes = append(res.Notes, "結果が多いため先頭のみ表示している。--limit を増やすか --type で絞り込む")
	}
	res.Laws = laws
	if len(laws) == 0 && isNum {
		if n := s.Resolver.lawNumNote(ctx, q); n != "" {
			res.Notes = append(res.Notes, n)
			return res, nil
		}
		res.Notes = append(res.Notes, "この法令番号（"+q+"）の法令はない。廃止法令は --include-repealed で探す")
		return res, nil
	}
	if len(laws) == 0 {
		res.Notes = append(res.Notes, "該当なし。略称・題名の一部・読み仮名でも検索できる（--include-repealed で廃止法令も対象）")
	}
	return res, nil
}
