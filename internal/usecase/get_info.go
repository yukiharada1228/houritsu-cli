package usecase

import (
	"context"
	"strings"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// InfoResult is the output DTO of GetInfo.
type InfoResult struct {
	Law     domain.LawMeta
	Version domain.Version
	// Upcoming is the origin/upcoming version when it differs from main.
	Upcoming          *domain.Version
	UpcomingAvailable bool
	// Related are laws whose title starts with this law's title
	// (施行令・施行規則 等). They are estimates, not verified relations.
	Related []domain.LawMeta
	Notes   []string
}

// MaxRelated caps InfoResult.Related.
const MaxRelated = 5

// GetInfo summarizes a law (DESIGN.md 4.2).
type GetInfo struct {
	Resolver *LawResolver
	Laws     LawRepository
}

// Run executes the command.
func (g *GetInfo) Run(ctx context.Context, law string) (InfoResult, error) {
	meta, notes, err := g.Resolver.Resolve(ctx, law)
	res := InfoResult{Law: meta, Notes: notes}
	if err != nil {
		return res, err
	}
	doc, ver, err := g.Laws.Load(ctx, meta.ID, domain.Main())
	if err != nil {
		return res, err
	}
	res.Law, res.Version = doc.Meta, ver

	if _, up, err := g.Laws.Load(ctx, meta.ID, domain.Upcoming()); err == nil {
		res.UpcomingAvailable = true
		if up.RevisionID != ver.RevisionID {
			res.Upcoming = &up
		}
	} else {
		res.Notes = append(res.Notes, "upcoming（未施行）の版を確認できない: "+err.Error())
	}

	title := strings.Join(strings.Fields(meta.Title), "")
	cands, err := g.Resolver.Index.Lookup(ctx, LookupQuery{Text: title, Limit: 50})
	if err != nil {
		return res, err
	}
	for _, c := range cands {
		if c.ID != meta.ID && strings.HasPrefix(c.Title, meta.Title) && len(res.Related) < MaxRelated {
			res.Related = append(res.Related, c)
		}
	}
	return res, nil
}
