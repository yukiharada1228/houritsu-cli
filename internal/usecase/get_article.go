package usecase

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// DefaultMaxChars is the default body limit of text-returning commands.
const DefaultMaxChars = 8000

// ArticleInput is the input DTO of GetArticle. Strings are NFKC-normalized.
type ArticleInput struct {
	Law      string
	Articles []string // <ARTICLE> arguments; "16..20" is a range
	Suppl    string   // --suppl: selects 附則 headings
	At       domain.PointInTime
	MaxChars int // 0 = unlimited
}

// ArticleResult is the output DTO of GetArticle.
type ArticleResult struct {
	Law       domain.LawMeta
	Version   domain.Version
	Articles  []domain.Article
	Truncated bool
	Notes     []string
}

// GetArticle extracts articles from a law (DESIGN.md 4.4).
type GetArticle struct {
	Resolver *LawResolver
	Laws     LawRepository
}

// Run executes the command.
func (g *GetArticle) Run(ctx context.Context, in ArticleInput) (ArticleResult, error) {
	if len(in.Articles) == 0 {
		return ArticleResult{}, &domain.InvalidArgumentError{Msg: "<ARTICLE> is required; use `houritsu toc <LAW>` to see the articles (the full text is not printed implicitly)"}
	}
	if in.MaxChars < 0 {
		return ArticleResult{}, &domain.InvalidArgumentError{Msg: "--max-chars must be 0 or more"}
	}
	type spec struct {
		from, to domain.ArticleRef
		isRange  bool
	}
	specs := make([]spec, 0, len(in.Articles))
	for _, a := range in.Articles {
		from, to, isRange, err := domain.ParseArticleRange(a)
		if err != nil {
			return ArticleResult{}, &domain.InvalidArgumentError{Msg: err.Error()}
		}
		specs = append(specs, spec{from, to, isRange})
	}

	meta, notes, err := g.Resolver.Resolve(ctx, in.Law)
	res := ArticleResult{Law: meta, Notes: notes}
	if err != nil {
		return res, err
	}
	doc, ver, err := g.Laws.Load(ctx, meta.ID, in.At)
	if err != nil {
		return res, err
	}
	res.Law, res.Version = doc.Meta, ver
	s := domain.ParseStructure(doc.Body)

	for _, sp := range specs {
		refs := []domain.ArticleRef{sp.from}
		if sp.isRange {
			if in.Suppl != "" {
				return res, &domain.InvalidArgumentError{Msg: "ranges cannot be combined with --suppl"}
			}
			refs = s.ArticlesBetween(sp.from, sp.to)
			if len(refs) == 0 {
				return res, &domain.ArticleNotFoundError{Ref: sp.from}
			}
		}
		for _, ref := range refs {
			a, err := s.FindArticle(ref, in.Suppl)
			if err != nil {
				var amb *domain.AmbiguousArticleError
				if errors.As(err, &amb) {
					res.Notes = append(res.Notes, "--suppl に附則見出しの一部（例: 令和2年法律第44号）を指定して選ぶ")
				}
				return res, err
			}
			res.Articles = append(res.Articles, a)
		}
	}
	res.Articles, res.Truncated = truncate(res.Articles, in.MaxChars)
	if res.Truncated {
		res.Notes = append(res.Notes, fmt.Sprintf(
			"本文を %d 文字で切り詰めた。続きは項を指定して取得する（例: 16:3）か、--max-chars を増やす（0 で無制限）", in.MaxChars))
	}
	return res, nil
}

// truncate cuts the article texts so that their total rune count is at
// most max, dropping articles that no longer fit. It reports whether
// anything was cut.
func truncate(arts []domain.Article, max int) ([]domain.Article, bool) {
	if max <= 0 {
		return arts, false
	}
	left := max
	for i := range arts {
		n := utf8.RuneCountInString(arts[i].Text)
		if n <= left {
			left -= n
			continue
		}
		if left == 0 && i > 0 {
			return arts[:i], true
		}
		arts[i].Text = string([]rune(arts[i].Text)[:left])
		return arts[:i+1], true
	}
	return arts, false
}
