package usecase

import (
	"context"

	"github.com/yukiharada1228/houritsu-cli/internal/domain"
)

// TOCInput is the input DTO of GetTOC.
type TOCInput struct {
	Law   string
	At    domain.PointInTime
	Depth int // 0 = all headings; N = headings with at most N '#'
}

// TOCResult is the output DTO of GetTOC.
type TOCResult struct {
	Law     domain.LawMeta
	Version domain.Version
	Entries []domain.TOCEntry
	Notes   []string
}

// GetTOC returns the heading tree without body text (DESIGN.md 4.3).
type GetTOC struct {
	Resolver *LawResolver
	Laws     LawRepository
}

// Run executes the command.
func (g *GetTOC) Run(ctx context.Context, in TOCInput) (TOCResult, error) {
	if in.Depth < 0 {
		return TOCResult{}, &domain.InvalidArgumentError{Msg: "--depth must be 0 or more"}
	}
	meta, notes, err := g.Resolver.Resolve(ctx, in.Law)
	if err != nil {
		return TOCResult{Notes: notes}, err
	}
	doc, ver, err := g.Laws.Load(ctx, meta.ID, in.At)
	if err != nil {
		return TOCResult{Law: meta, Notes: notes}, err
	}
	s := domain.ParseStructure(doc.Body)
	return TOCResult{Law: doc.Meta, Version: ver, Entries: s.TOC(in.Depth), Notes: notes}, nil
}
