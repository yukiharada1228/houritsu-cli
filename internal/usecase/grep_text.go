package usecase

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// Grep limits.
const (
	DefaultGrepLimit = 50
	// MaxGrepLines caps the matching lines read from the searcher. Beyond
	// it the totals are lower bounds.
	MaxGrepLines = 20000
	// MaxGrepLaws caps the laws whose text is parsed to group lines into
	// articles. Beyond it only the laws needed for --limit are parsed and
	// the article total is not computed.
	MaxGrepLaws = 300
)

// GrepInput is the input DTO of GrepText.
type GrepInput struct {
	Pattern string
	Regex   bool
	Law     string // optional <LAW>
	Types   []domain.LawType
	At      domain.PointInTime
	Limit   int
}

// GrepArticle is one article (or other heading unit) with matching lines.
type GrepArticle struct {
	Law      domain.LawMeta
	Kind     domain.NodeKind // article, article_range, appendix, or a division/suppl heading
	Heading  string          // e.g. 第十六条（定義）; "" when before any heading
	Suppl    string          // 附則 heading when the article is in a 附則
	Lines    int             // number of matching lines in the unit
	Snippets []string        // 一致文と前後 1 文 (at most MaxGrepSnippets)
}

// MaxGrepSnippets is the number of snippets kept per article.
const MaxGrepSnippets = 3

// GrepResult is the output DTO of GrepText.
type GrepResult struct {
	Pattern    string
	At         domain.PointInTime
	Articles   []GrepArticle
	Total      int  // number of matching articles (-1 when not computed)
	TotalLines int  // number of matching body lines (all matching lines when Total < 0)
	TotalLaws  int  // number of laws with a match in the body (any match when Total < 0)
	Capped     bool // MaxGrepLines was reached: totals are lower bounds
	Notes      []string
}

// GrepText searches the full text and groups hits per article (DESIGN.md 4.7).
type GrepText struct {
	Resolver *LawResolver
	Searcher TextSearcher
	Laws     LawRepository
}

// Run executes the search.
func (g *GrepText) Run(ctx context.Context, in GrepInput) (GrepResult, error) {
	res := GrepResult{Pattern: in.Pattern, At: in.At}
	if in.Pattern == "" {
		return res, &domain.InvalidArgumentError{Msg: "grep pattern is empty"}
	}
	if in.Limit < 0 {
		return res, &domain.InvalidArgumentError{Msg: "--limit must be 0 or more"}
	}
	if in.Limit == 0 {
		in.Limit = DefaultGrepLimit
	}
	var re *regexp.Regexp
	if in.Regex {
		var err error
		if re, err = regexp.Compile(in.Pattern); err != nil {
			return res, &domain.InvalidArgumentError{Msg: "--regex: " + err.Error()}
		}
	}
	q := GrepQuery{Pattern: in.Pattern, Regex: in.Regex, Types: in.Types, At: in.At, Limit: MaxGrepLines + 1}
	patterns := []string{in.Pattern}
	if !in.Regex {
		// Statute text writes Latin letters and digits in full width.
		if fw := domain.FullWidthASCII(in.Pattern); fw != in.Pattern {
			q.Alternatives = []string{fw}
			patterns = append(patterns, fw)
		}
	}
	if in.Law != "" {
		meta, notes, err := g.Resolver.Resolve(ctx, in.Law)
		res.Notes = append(res.Notes, notes...)
		if err != nil {
			return res, err
		}
		q.LawIDs = []domain.LawID{meta.ID}
	}
	hits, err := g.Searcher.Grep(ctx, q)
	if err != nil {
		return res, err
	}
	if len(hits) > MaxGrepLines {
		hits, res.Capped = hits[:MaxGrepLines], true
	}
	res.TotalLines = len(hits)

	// Group lines per law, keeping the searcher's order within a law.
	type lawHits struct {
		id   domain.LawID
		ref  domain.VersionRef
		hits []GrepHit
	}
	var laws []*lawHits
	byID := map[domain.LawID]*lawHits{}
	for _, h := range hits {
		lh := byID[h.LawID]
		if lh == nil {
			lh = &lawHits{id: h.LawID, ref: h.Ref}
			byID[h.LawID] = lh
			laws = append(laws, lh)
		}
		lh.hits = append(lh.hits, h)
	}
	res.TotalLaws = len(laws)
	if len(laws) == 0 {
		return res, nil
	}

	// Parse only as many laws as needed when there are too many.
	all := len(laws) <= MaxGrepLaws
	res.Total = -1
	total, bodyLines, bodyLaws := 0, 0, 0
	for start := 0; start < len(laws); {
		end := len(laws)
		if !all {
			end = min(start+20, len(laws))
		}
		refs := make([]domain.VersionRef, 0, end-start)
		for _, lh := range laws[start:end] {
			refs = append(refs, lh.ref)
		}
		docs, err := g.Laws.LoadMany(ctx, "", refs)
		if err != nil {
			return res, err
		}
		groups := make([][]GrepArticle, len(docs))
		for i, doc := range docs {
			var n int
			groups[i], n = groupArticles(doc, laws[start+i].hits, patterns, re)
			bodyLines += n
			if n > 0 {
				bodyLaws++
			}
		}
		// Within a batch, stronger law types (憲法 > 法律 > ...) come first.
		order := make([]int, len(docs))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool {
			return docs[order[a]].Meta.Type().Rank() < docs[order[b]].Meta.Type().Rank()
		})
		for _, i := range order {
			total += len(groups[i])
			for _, a := range groups[i] {
				if len(res.Articles) < in.Limit {
					res.Articles = append(res.Articles, a)
				}
			}
		}
		start = end
		if !all && len(res.Articles) >= in.Limit {
			break
		}
	}
	if all {
		// Lines in the frontmatter (title, abbrev, ...) are not counted:
		// laws are found by name with `search`.
		res.Total, res.TotalLines, res.TotalLaws = total, bodyLines, bodyLaws
	}

	switch {
	case res.Total < 0:
		res.Notes = append(res.Notes, fmt.Sprintf(
			"一致した法令が %d 本と多いため、条単位の総件数は数えていない（一致行 %d）。--law・--type で絞り込むか、語を長くする",
			res.TotalLaws, res.TotalLines))
	case res.Total > len(res.Articles):
		res.Notes = append(res.Notes, fmt.Sprintf(
			"全 %d 件中 %d 件を表示（法令 %d 本、一致行 %d）。--limit を増やすか、--law・--type で絞り込む",
			res.Total, len(res.Articles), res.TotalLaws, res.TotalLines))
	}
	if res.Capped {
		res.Notes = append(res.Notes, fmt.Sprintf("一致行が %d を超えたため以降を読んでいない。総件数は下限値", MaxGrepLines))
	}
	return res, nil
}

// groupArticles maps the lines of one law to the articles containing them
// and returns the number of body lines. Lines outside the body (the
// frontmatter) are dropped.
func groupArticles(doc domain.LawDocument, hits []GrepHit, patterns []string, re *regexp.Regexp) ([]GrepArticle, int) {
	s := domain.ParseStructure(doc.Body)
	var out []GrepArticle
	lines := 0
	idx := map[int]int{} // node line -> index in out
	seen := map[string]int{}
	for _, h := range hits {
		nth := seen[h.Text]
		seen[h.Text]++
		line := domain.LineOfOccurrence(doc.Body, h.Text, nth)
		if line == 0 {
			continue // frontmatter
		}
		lines++
		key, a := 0, GrepArticle{Law: doc.Meta}
		if n, ok := s.NodeAtLine(line); ok {
			key = n.Line
			a.Kind, a.Heading, a.Suppl = n.Kind, n.Heading, n.Suppl
		}
		i, ok := idx[key]
		if !ok {
			i = len(out)
			idx[key] = i
			out = append(out, a)
		}
		out[i].Lines++
		if len(out[i].Snippets) < MaxGrepSnippets {
			out[i].Snippets = append(out[i].Snippets, snippet(h.Text, patterns, re))
		}
	}
	return out, lines
}

func snippet(line string, patterns []string, re *regexp.Regexp) string {
	start, end := -1, -1
	if re != nil {
		if m := re.FindStringIndex(line); m != nil {
			start, end = m[0], m[1]
		}
	} else {
		for _, p := range patterns {
			if i := strings.Index(line, p); i >= 0 {
				start, end = i, i+len(p)
				break
			}
		}
	}
	return domain.SentenceWindow(line, start, end)
}
